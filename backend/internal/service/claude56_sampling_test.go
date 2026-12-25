//go:build unit

package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestClaude56SamplingCompatibility(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6", "anthropic/claude-opus-5.6"} {
		for _, controls := range []string{
			`"temperature":0,"top_p":0.9,"top_k":40`,
			`"temperature":null,"top_p":null,"top_k":null`,
			`"temperature":1,"temperature":0,"top_k":3`,
		} {
			body := []byte(`{"model":"client-alias",` + controls + `,"thinking":{"type":"enabled","budget_tokens":1024},"stream":true,"max_tokens":8192,"metadata":{"temperature":0.2},"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"kept","signature":"signed"},{"type":"tool_use","id":"t1","name":"weather","input":{"temperature":27,"top_k":2}}]}]}`)
			original := string(body)
			out, err := prepareClaudeRequest(body, model)
			require.NoError(t, err, model)
			require.Equal(t, original, string(body), "borrowed input must remain immutable")
			for _, field := range []string{"temperature", "top_p", "top_k", "thinking.budget_tokens"} {
				require.False(t, gjson.GetBytes(out, field).Exists(), field)
			}
			require.Equal(t, "adaptive", gjson.GetBytes(out, "thinking.type").String())
			for _, field := range []string{"model", "messages", "metadata", "stream", "max_tokens"} {
				require.Equal(t, gjson.GetBytes(body, field).Raw, gjson.GetBytes(out, field).Raw, field)
			}
			again, err := prepareClaudeRequest(out, model)
			require.NoError(t, err)
			require.Equal(t, string(out), string(again))
		}
	}
}

func TestClaude56SamplingScopeAndValidation(t *testing.T) {
	body := []byte(`{"temperature":0.7,"top_p":0.8,"top_k":3,"messages":[{"role":"user","content":"hi"}]}`)
	for _, model := range []string{"claude-sonnet-4-6", "gpt-5", "not-claude-opus-5-6", "client-alias"} {
		out, err := adaptClaude56Sampling(body, model)
		require.NoError(t, err)
		require.Same(t, &body[0], &out[0], model)
	}
	out, err := prepareClaudeRequest(body, "claude-opus-5-5")
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(out, "top_k").Exists())
	require.False(t, gjson.GetBytes(out, "temperature").Exists())
	require.Equal(t, "0.8", gjson.GetBytes(out, "top_p").Raw)
	for _, invalid := range []string{`{"thinking":{"type":"disabled"}}`, `{"tool_choice":{"type":"any"}}`} {
		_, err := prepareClaudeRequest([]byte(invalid), "claude-opus-5-6")
		require.Error(t, err, "do not silently alter other unsupported semantics")
	}
}

func TestClaude56SamplingLargeBodyAndParsedOffsets(t *testing.T) {
	body := []byte(`{"model":"claude-opus-5-6","temperature":0,"top_p":1,"top_k":2,"system":"keep","messages":[{"role":"user","content":"` + strings.Repeat("x", 6<<20) + `"}]}`)
	parsed, err := ParseGatewayRequest(NewRequestBodyRef(body), "")
	require.NoError(t, err)
	require.NoError(t, prepareClaudeParsedRequest(parsed, "claude-opus-5-6"))
	reparsed, err := ParseGatewayRequest(NewRequestBodyRef(parsed.Body.Bytes()), "")
	require.NoError(t, err)
	require.Equal(t, reparsed.messagesRange, parsed.messagesRange)
	require.Equal(t, reparsed.systemRange, parsed.systemRange)
	require.Equal(t, gjson.GetBytes(body, "messages").Raw, gjson.GetBytes(parsed.Body.Bytes(), "messages").Raw)
	require.True(t, gjson.GetBytes(body, "temperature").Exists())
}

func TestClaude56SamplingForwardPaths(t *testing.T) {
	for _, path := range []string{"messages", "count_tokens", "chat", "responses"} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", path, stream), func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				body := fmt.Sprintf(`{"model":"public-claude","temperature":0.7,"top_p":0.9,"top_k":20,"max_tokens":32,"stream":%t,"messages":[{"role":"user","content":"hi"}]}`, stream)
				if path == "responses" {
					body = fmt.Sprintf(`{"model":"public-claude","temperature":0.7,"top_p":0.9,"top_k":20,"max_output_tokens":32,"stream":%t,"input":"hi"}`, stream)
				}
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
				responseBody := namespaceToolAnthropicStream()
				if path == "count_tokens" {
					responseBody = `{"input_tokens":7}`
				} else if path == "messages" && !stream {
					responseBody = `{"id":"msg_test","type":"message","role":"assistant","model":"claude-opus-5-6","content":[{"type":"text","text":"OK"}],"stop_reason":"end_turn","usage":{"input_tokens":7,"output_tokens":1}}`
				}
				upstream := &anthropicHTTPUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(responseBody))}}
				svc := &GatewayService{cfg: &config.Config{}, httpUpstream: upstream}
				account := newAnthropicAPIKeyAccountForTest()
				account.Credentials["model_mapping"] = map[string]any{"public-claude": "claude-opus-5-6"}
				var err error
				switch path {
				case "chat":
					_, err = svc.ForwardAsChatCompletions(context.Background(), c, account, []byte(body), nil)
				case "responses":
					_, err = svc.ForwardAsResponses(context.Background(), c, account, []byte(body), nil)
				default:
					var parsed *ParsedRequest
					parsed, err = ParseGatewayRequest(NewRequestBodyRef([]byte(body)), "")
					require.NoError(t, err)
					if path == "count_tokens" {
						err = svc.ForwardCountTokens(context.Background(), c, account, parsed)
					} else {
						_, err = svc.Forward(context.Background(), c, account, parsed)
					}
				}
				require.NoError(t, err)
				require.NotNil(t, upstream.lastReq)
				require.Equal(t, "claude-opus-5-6", gjson.GetBytes(upstream.lastBody, "model").String())
				for _, field := range []string{"temperature", "top_p", "top_k"} {
					require.False(t, gjson.GetBytes(upstream.lastBody, field).Exists(), field)
				}
				require.Contains(t, string(upstream.lastBody), "hi")
			})
		}
	}
}
