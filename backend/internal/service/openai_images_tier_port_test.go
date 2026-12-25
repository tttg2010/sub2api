package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Exercise the public service path with an in-memory upstream: no external
// image generation, network calls, credentials, or image fixtures are needed.
func TestImageTierPortRequestNormalization(t *testing.T) {
	for _, tc := range []struct {
		size, quality, upstreamSize, upstreamQuality, tier string
	}{
		{"1k", "standard", "", "low", ImageBillingSize1K},
		{"2k", "hd", "", "high", ImageBillingSize2K},
		{"4k", "invalid", "", "", ImageBillingSize4K},
		{"4k:16:9", " MAX ", "16:9", "max", ImageBillingSize4K},
		{"2k:1:1", "medium", "1:1", "medium", ImageBillingSize2K},
		{"1k:9:16", "XHIGH", "9:16", "xhigh", ImageBillingSize1K},
		{"16:9", "low", "16:9", "low", ImageBillingSize2K},
		{"385x217", "high", "384x216", "high", ImageBillingSize1K},
		{"auto", "", "auto", "", ImageBillingSize2K},
		{"", "", "", "", ImageBillingSize2K},
		{"unknown-size", "auto", "unknown-size", "", ImageBillingSize2K},
	} {
		t.Run(tc.size+"_"+tc.quality, func(t *testing.T) {
			body, err := json.Marshal(map[string]any{"model": "gpt-image-2", "prompt": "test", "size": tc.size, "quality": tc.quality})
			require.NoError(t, err)
			c, _ := newOpenAIImagesTestContext(t, body)
			// Invalid image data intentionally prevents resampling in this request-only test.
			upstream := &httpUpstreamRecorder{resp: openAIImagesJSONResponse()}
			svc := newOpenAIImagesTestService(upstream)
			parsed, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			require.Equal(t, tc.tier, parsed.SizeTier)
			_, err = svc.ForwardImages(context.Background(), c, directImagesTestAccount(), body, parsed, "")
			require.NoError(t, err)
			require.Equal(t, tc.upstreamSize, gjson.GetBytes(upstream.lastBody, "size").String())
			require.Equal(t, tc.upstreamQuality, gjson.GetBytes(upstream.lastBody, "quality").String())
			if tc.upstreamSize == "" {
				require.False(t, gjson.GetBytes(upstream.lastBody, "size").Exists())
			}
			if tc.upstreamQuality == "" {
				require.False(t, gjson.GetBytes(upstream.lastBody, "quality").Exists())
			}
		})
	}
}

func TestImageTierPortForwardResizeAndBilling(t *testing.T) {
	for _, tc := range []struct {
		name, size, background, outputFormat, tier string
		width, height                              int
		sparseAlpha                                bool
	}{
		{"bare_1k", "1k", "", "jpeg", ImageBillingSize1K, 1024, 576, false},
		{"bare_2k", "2k", "", "jpeg", ImageBillingSize2K, 2048, 1152, false},
		{"bare_4k", "4k", "", "jpeg", ImageBillingSize4K, 3840, 2160, false},
		{"tier_portrait", "1k:9:16", "", "jpeg", ImageBillingSize1K, 576, 1024, false},
		{"ratio_default_2k", "16:9", "", "jpeg", ImageBillingSize2K, 2048, 1152, false},
		{"explicit_even_pixels", "385x217", "", "jpeg", ImageBillingSize1K, 384, 216, false},
		{"transparent_requested", "1k:1:1", "transparent", "png", ImageBillingSize1K, 1024, 1024, false},
		{"sparse_source_alpha", "1k", "", "png", ImageBillingSize1K, 1024, 576, true},
	} {
		for _, mode := range []string{"json", "sse", "stream_json_fallback"} {
			for _, responseFormat := range []string{"b64_json", "url"} {
				t.Run(tc.name+"/"+mode+"/"+responseFormat, func(t *testing.T) {
					source := imageTierPortPNG(t, tc.sparseAlpha)
					upstreamBody := fmt.Sprintf(`{"created":1710000000,"size":"96x54","output_format":"png","data":[{"b64_json":%q,"size":"96x54","output_format":"png"}],"usage":{"input_tokens":10,"output_tokens":20}}`, source)
					contentType := "application/json"
					if mode == "sse" {
						contentType = "text/event-stream"
						upstreamBody = fmt.Sprintf("data: {\"type\":\"image_generation.completed\",\"b64_json\":%q,\"size\":\"96x54\",\"output_format\":\"png\",\"usage\":{\"input_tokens\":10,\"output_tokens\":20}}\n\ndata: [DONE]\n\n", source)
					}
					body, err := json.Marshal(map[string]any{
						"model": "gpt-image-2", "prompt": "test", "size": tc.size,
						"stream": mode != "json", "response_format": responseFormat,
						"background": tc.background, "output_format": "png",
					})
					require.NoError(t, err)
					c, rec := newOpenAIImagesTestContext(t, body)
					upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(upstreamBody))}}
					svc := newOpenAIImagesTestService(upstream)
					parsed, err := svc.ParseOpenAIImagesRequest(c, body)
					require.NoError(t, err)
					require.Equal(t, tc.tier, parsed.SizeTier)
					result, err := svc.ForwardImages(context.Background(), c, directImagesTestAccount(), body, parsed, "")
					require.NoError(t, err)
					require.Equal(t, http.StatusOK, rec.Code)
					require.Equal(t, 1, result.ImageCount)
					require.Equal(t, 20, result.Usage.ImageOutputTokens)
					wantSize := fmt.Sprintf("%dx%d", tc.width, tc.height)
					require.Equal(t, []string{wantSize}, result.ImageOutputSizes, "billing must see the resized output")
					ApplyOpenAIImageBillingResolution(result)
					require.Equal(t, tc.tier, result.ImageSize)
					require.Equal(t, tc.size, result.ImageInputSize)
					require.Equal(t, wantSize, result.ImageOutputSize)
					require.Equal(t, ImageSizeSourceOutput, result.ImageSizeSource)
					require.Equal(t, map[string]int{tc.tier: 1}, result.ImageSizeBreakdown)

					payload := rec.Body.String()
					item := gjson.Get(payload, "data.0")
					if mode != "json" {
						require.Equal(t, "text/event-stream", rec.Header().Get("Content-Type"))
						completed, ok := findOpenAIImageTestSSEEvent(parseOpenAIImageTestSSEEvents(payload), "image_generation.completed")
						require.True(t, ok)
						payload = completed.Data
						item = gjson.Parse(payload)
					}
					require.Equal(t, wantSize, gjson.Get(payload, "size").String())
					require.Equal(t, tc.outputFormat, gjson.Get(payload, "output_format").String())
					require.Equal(t, wantSize, item.Get("size").String())
					require.Equal(t, tc.outputFormat, item.Get("output_format").String())
					encoded := item.Get("b64_json").String()
					if responseFormat == "url" {
						prefix := "data:image/" + tc.outputFormat + ";base64,"
						require.True(t, strings.HasPrefix(item.Get("url").String(), prefix), "URL MIME must match resized encoding")
						urlEncoded := strings.TrimPrefix(item.Get("url").String(), prefix)
						if mode == "json" {
							require.False(t, item.Get("b64_json").Exists())
						} else {
							require.Equal(t, urlEncoded, encoded, "stream URL and b64_json must be the same resized image")
						}
						encoded = urlEncoded
					}
					imageTierPortAssertImage(t, encoded, tc.width, tc.height, tc.outputFormat)
				})
			}
		}
	}
}

func TestImageTierPortAPIKeyPassthrough(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprint(stream), func(t *testing.T) {
			source := imageTierPortPNG(t, false)
			upstreamBody := fmt.Sprintf(`{"data":[{"b64_json":%q,"size":"96x54","output_format":"png"}]}`, source)
			contentType := "application/json"
			if stream {
				contentType = "text/event-stream"
				upstreamBody = fmt.Sprintf("data: {\"type\":\"image_generation.completed\",\"b64_json\":%q,\"size\":\"96x54\",\"output_format\":\"png\"}\n\n", source)
			}
			body := []byte(fmt.Sprintf(`{"model":"gpt-image-2","prompt":"test","size":"4k:16:9","quality":"standard","stream":%t}`, stream))
			c, rec := newOpenAIImagesTestContext(t, body)
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(upstreamBody))}}
			svc := newOpenAIImagesTestService(upstream)
			parsed, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			result, err := svc.ForwardImages(context.Background(), c, newOpenAIImagesAPIKeyAccount(), body, parsed, "")
			require.NoError(t, err)
			require.Equal(t, "4k:16:9", gjson.GetBytes(upstream.lastBody, "size").String())
			require.Equal(t, "standard", gjson.GetBytes(upstream.lastBody, "quality").String())
			require.Equal(t, upstreamBody, rec.Body.String(), "API-key payload must remain byte-for-byte unchanged")
			require.Equal(t, []string{"96x54"}, result.ImageOutputSizes)
			ApplyOpenAIImageBillingResolution(result)
			require.Equal(t, ImageBillingSize1K, result.ImageSize, "actual output still wins over request tier")
		})
	}
}

func TestImageTierPortSkippedResizeKeepsActualBilling(t *testing.T) {
	for _, size := range []string{"", "auto", "unknown", "96x54", "4097x4096", "1x4096", "8192x8192"} {
		t.Run(size, func(t *testing.T) {
			source := imageTierPortPNG(t, false)
			body := []byte(fmt.Sprintf(`{"model":"gpt-image-2","prompt":"test","size":%q}`, size))
			c, rec := newOpenAIImagesTestContext(t, body)
			upstreamBody := fmt.Sprintf(`{"data":[{"b64_json":%q,"size":"96x54","output_format":"png"}]}`, source)
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(upstreamBody))}}
			svc := newOpenAIImagesTestService(upstream)
			parsed, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			result, err := svc.ForwardImages(context.Background(), c, directImagesTestAccount(), body, parsed, "")
			require.NoError(t, err)
			require.Equal(t, source, gjson.GetBytes(rec.Body.Bytes(), "data.0.b64_json").String())
			require.Equal(t, "png", gjson.GetBytes(rec.Body.Bytes(), "data.0.output_format").String())
			require.Equal(t, []string{"96x54"}, result.ImageOutputSizes)
			ApplyOpenAIImageBillingResolution(result)
			require.Equal(t, ImageBillingSize1K, result.ImageSize)
			require.Equal(t, ImageSizeSourceOutput, result.ImageSizeSource)
		})
	}
}

func TestImageTierPortXHighKeepsLegacyEncoding(t *testing.T) {
	opts := codexImageEncodeOptionsFor(&OpenAIImagesRequest{Quality: "xhigh"})
	require.Equal(t, 94, opts.jpegQuality)
	require.Equal(t, float32(0.55), opts.sharpness)
}

func TestImageTierPortStreamingDataArray(t *testing.T) {
	for _, responseFormat := range []string{"b64_json", "url"} {
		t.Run(responseFormat, func(t *testing.T) {
			source := imageTierPortPNG(t, false)
			body := []byte(fmt.Sprintf(`{"model":"gpt-image-2","prompt":"test","size":"1k:16:9","stream":true,"response_format":%q}`, responseFormat))
			c, rec := newOpenAIImagesTestContext(t, body)
			upstreamBody := fmt.Sprintf("data: {\"type\":\"image_generation.completed\",\"data\":[{\"b64_json\":%q,\"output_format\":\"png\",\"size\":\"96x54\"}]}\n\n", source)
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(upstreamBody))}}
			svc := newOpenAIImagesTestService(upstream)
			parsed, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			result, err := svc.ForwardImages(context.Background(), c, directImagesTestAccount(), body, parsed, "")
			require.NoError(t, err)
			require.Equal(t, 1, result.ImageCount)
			require.Equal(t, []string{"1024x576"}, result.ImageOutputSizes)
			completed, ok := findOpenAIImageTestSSEEvent(parseOpenAIImageTestSSEEvents(rec.Body.String()), "image_generation.completed")
			require.True(t, ok)
			item := gjson.Get(completed.Data, "data.0")
			require.Equal(t, "1024x576", item.Get("size").String())
			require.Equal(t, "jpeg", item.Get("output_format").String())
			imageTierPortAssertImage(t, item.Get("b64_json").String(), 1024, 576, "jpeg")
			if responseFormat == "url" {
				require.Equal(t, "data:image/jpeg;base64,"+item.Get("b64_json").String(), item.Get("url").String())
			}
		})
	}
}

func TestImageTierPortMixedArrayMetadata(t *testing.T) {
	for _, stream := range []bool{false, true} {
		for _, originalFormat := range []string{"", "png"} {
			t.Run(fmt.Sprintf("stream=%t/format=%s", stream, originalFormat), func(t *testing.T) {
				body := []byte(fmt.Sprintf(`{"model":"gpt-image-2","prompt":"test","size":"1k:16:9","stream":%t,"response_format":"url"}`, stream))
				c, rec := newOpenAIImagesTestContext(t, body)
				first := imageTierPortPNG(t, false)
				second := encodeTestPNG(t, 1024, 576, false)
				payload := fmt.Sprintf(`{"output_format":%q,"data":[{"b64_json":%q,"size":"96x54"},{"b64_json":%q,"size":"2048x1152"}]}`, originalFormat, first, second)
				contentType := "application/json"
				if stream {
					payload = "data: " + strings.Replace(payload, "{", `{"type":"image_generation.completed",`, 1) + "\n\n"
					contentType = "text/event-stream"
				}
				upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(payload))}}
				svc := newOpenAIImagesTestService(upstream)
				parsed, err := svc.ParseOpenAIImagesRequest(c, body)
				require.NoError(t, err)
				result, err := svc.ForwardImages(context.Background(), c, directImagesTestAccount(), body, parsed, "")
				require.NoError(t, err)
				require.Equal(t, []string{"1024x576", "1024x576"}, result.ImageOutputSizes)
				ApplyOpenAIImageBillingResolution(result)
				require.Equal(t, map[string]int{ImageBillingSize1K: 2}, result.ImageSizeBreakdown)
				response := rec.Body.String()
				if stream {
					completed, ok := findOpenAIImageTestSSEEvent(parseOpenAIImageTestSSEEvents(response), "image_generation.completed")
					require.True(t, ok)
					response = completed.Data
				}
				require.Equal(t, "jpeg", gjson.Get(response, "data.0.output_format").String())
				require.Equal(t, "png", gjson.Get(response, "data.1.output_format").String())
				require.Equal(t, "data:image/png;base64,"+second, gjson.Get(response, "data.1.url").String())
			})
		}
	}
}

func imageTierPortPNG(t *testing.T, sparseAlpha bool) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 96, 54))
	for y := 0; y < 54; y++ {
		for x := 0; x < 96; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 2), G: uint8(y * 3), B: 90, A: 255})
		}
	}
	if sparseAlpha {
		// Deliberately off the historic sampling grid: a single transparent pixel
		// must still preserve PNG instead of silently flattening transparency.
		img.SetNRGBA(1, 1, color.NRGBA{R: 255, A: 0})
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func imageTierPortAssertImage(t *testing.T, encoded string, width, height int, format string) {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(encoded)
	require.NoError(t, err)
	decoded, actualFormat, err := image.DecodeConfig(bytes.NewReader(raw))
	require.NoError(t, err)
	require.Equal(t, width, decoded.Width)
	require.Equal(t, height, decoded.Height)
	require.Equal(t, format, actualFormat)
}
