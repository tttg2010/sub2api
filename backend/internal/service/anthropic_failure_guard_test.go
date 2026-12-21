//go:build unit

package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const longContext429 = `{"type":"error","error":{"type":"rate_limit_error","details":{"error_code":"credits_required","disabled_reason":"org_level_disabled","exhausted_included_allowance":false},"message":"Usage credits are required for long context requests."}}`

func creditTestContext(path string, uid int64) (*gin.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+path, nil)
	group := int64(12)
	c.Set("api_key", &APIKey{ID: 26, UserID: uid, GroupID: &group})
	return c, rec
}

func creditTestHeaders() http.Header {
	h := make(http.Header)
	h.Set("anthropic-ratelimit-unified-reset", strconv.FormatInt(time.Now().Add(11*24*time.Hour).Unix(), 10))
	h.Set("anthropic-ratelimit-unified-status", "rejected")
	return h
}

func TestAnthropicLongContextPolicy(t *testing.T) {
	a := &Account{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeOAuth}
	for _, tc := range []struct {
		body string
		want bool
	}{
		{longContext429, true},
		{`{"error":{"message":"Usage credits are required for long-context requests"}}`, true},
		{strings.Replace(longContext429, "false", "true", 1), false},
		{strings.Replace(longContext429, "credits_required", "quota_exceeded", 1), false},
		{strings.Replace(longContext429, "long context requests", "this model", 1), false},
		{`{"error":{"message":"Too many requests","request":"Usage credits are required for long context requests."}}`, false},
	} {
		require.Equal(t, tc.want, isAnthropicLongContextError(a, 429, []byte(tc.body)))
	}
	require.False(t, isAnthropicLongContextError(a, 403, []byte(longContext429)))
	require.False(t, isAnthropicLongContextError(&Account{Platform: PlatformOpenAI}, 429, []byte(longContext429)))
	for _, window := range []string{"", "5h", "7d"} {
		repo := &anthropicWindowLimitRepo{}
		svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
		h := creditTestHeaders()
		reset := time.Now().Add(2 * time.Hour).Truncate(time.Second)
		if window != "" {
			h.Set("anthropic-ratelimit-unified-"+window+"-utilization", "1")
			h.Set("anthropic-ratelimit-unified-"+window+"-reset", strconv.FormatInt(reset.Unix(), 10))
		}
		require.False(t, svc.HandleUpstreamError(context.Background(), a, 429, h, []byte(longContext429), "claude-fable-5"))
		if window == "" {
			require.Zero(t, repo.rateLimitCalls)
		} else {
			require.Equal(t, 1, repo.rateLimitCalls)
			require.Equal(t, reset, repo.lastRateLimitReset)
		}
		require.Zero(t, repo.modelRateLimitCalls+repo.sessionWindowCalls+repo.tempUnschedCalls)
	}
}

func TestAnthropicLongContextForward(t *testing.T) {
	for _, path := range []string{"messages", "chat/completions", "responses", "messages/count_tokens", "passthrough"} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", path, stream), func(t *testing.T) {
				repo := &anthropicWindowLimitRepo{}
				calls := 0
				upstream := &systemOneHTTPUpstream{do: func(req *http.Request) (*http.Response, error) {
					calls++
					return &http.Response{StatusCode: 429, Header: creditTestHeaders(), Body: io.NopCloser(strings.NewReader(longContext429))}, nil
				}}
				cfg := &config.Config{}
				svc := &GatewayService{cfg: cfg, httpUpstream: upstream, rateLimitService: NewRateLimitService(repo, nil, cfg, nil, nil)}
				a := &Account{ID: 1, Type: AccountTypeSetupToken, Platform: PlatformAnthropic, Credentials: map[string]any{"access_token": "test-only"}}
				c, rec := creditTestContext(path, 13)
				body := []byte(fmt.Sprintf(`{"model":"claude-opus-4-6","stream":%t,"max_tokens":32,"messages":[{"role":"user","content":"hello"}]}`, stream))
				ctx := context.Background()
				var err error
				switch path {
				case "chat/completions":
					_, err = svc.ForwardAsChatCompletions(ctx, c, a, body, nil)
				case "responses":
					body = []byte(fmt.Sprintf(`{"model":"claude-sonnet-4-6","input":"hello","stream":%t}`, stream))
					_, err = svc.ForwardAsResponses(ctx, c, a, body, nil)
				default:
					parsed, parseErr := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
					require.NoError(t, parseErr)
					if path == "passthrough" {
						a = newAnthropicAPIKeyAccountForTest()
						a.Credentials["custom_error_codes_enabled"] = true
						a.Credentials["custom_error_codes"] = []any{float64(403)}
					}
					if path == "messages/count_tokens" {
						err = svc.ForwardCountTokens(ctx, c, a, parsed)
					} else {
						_, err = svc.Forward(ctx, c, a, parsed)
					}
				}
				require.ErrorIs(t, err, errLongContextCredits)
				var failover *UpstreamFailoverError
				require.NotErrorAs(t, err, &failover)
				require.Equal(t, 1, calls)
				require.Equal(t, 400, rec.Code)
				require.True(t, IsResponseCommitted(c))
				require.Contains(t, rec.Body.String(), "Shorten")
				require.NotContains(t, rec.Body.String(), "org_level_disabled")
				require.Equal(t, 429, c.GetInt(OpsUpstreamStatusCodeKey))
				require.Zero(t, repo.rateLimitCalls+repo.sessionWindowCalls+repo.tempUnschedCalls+repo.modelRateLimitCalls)
			})
		}
	}
}

func TestAnthropicFailureGuardAcrossRequests(t *testing.T) {
	svc := &GatewayService{}
	large := make([]byte, 400000)
	for i := int64(1); i <= 84; i++ {
		c, _ := creditTestContext("messages", 13)
		a := &Account{ID: i, Platform: PlatformAnthropic}
		err := svc.admitAnthropic(c, a, "opus", large, clientMessages)
		if i <= 3 {
			require.NoError(t, err)
			require.True(t, svc.allowAnthropicFailure(c, a, 429, creditTestHeaders()))
		} else {
			require.ErrorIs(t, err, errAnthropicCircuit)
		}
	}
	a := &Account{ID: 100, Platform: PlatformAnthropic}
	c, _ := creditTestContext("chat/completions", 13)
	require.NoError(t, svc.admitAnthropic(c, a, "opus", []byte("short"), clientChat), "a short request must still be allowed")
	c, _ = creditTestContext("responses", 14)
	require.NoError(t, svc.admitAnthropic(c, a, "sonnet", large, clientResponses))
	require.False(t, svc.allowAnthropicFailure(c, a, 429, creditTestHeaders()), "do not spread cooldowns across models or users")
	h := creditTestHeaders()
	h.Set("anthropic-ratelimit-unified-5h-status", "rejected")
	h.Set("anthropic-ratelimit-unified-5h-reset", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10))
	require.True(t, svc.allowAnthropicFailure(c, a, 429, h), "real windows are independent")
}

func TestAnthropicFailureGuardConcurrentAndExpiry(t *testing.T) {
	var g anthropicFailureGuard
	key := anthropicFaultKey{group: 12, user: 13, model: "opus"}
	now := time.Now()
	var allowed atomic.Int64
	var wg sync.WaitGroup
	for id := int64(1); id <= 84; id++ {
		wg.Go(func() {
			if g.record(key, id, now) {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	require.Equal(t, int64(3), allowed.Load())
	require.False(t, g.admit(key, now))
	require.True(t, g.admit(key, now.Add(time.Minute)))
	require.False(t, g.admit(key, now.Add(time.Minute)))
	require.False(t, g.record(key, 85, now.Add(time.Minute)))
	require.True(t, g.record(key, 86, now.Add(7*time.Minute)))
	require.True(t, g.admit(key, now.Add(7*time.Minute)))
}

func TestAnthropicFailureGuardReplayAndProbe(t *testing.T) {
	for _, known := range []bool{true, false} {
		repo := &anthropicWindowLimitRepo{}
		calls := 0
		upstream := &systemOneHTTPUpstream{do: func(req *http.Request) (*http.Response, error) {
			calls++
			msg := longContext429
			if !known {
				msg = `{"error":{"message":"unrecognized throttling response"}}`
			}
			return &http.Response{StatusCode: 429, Header: creditTestHeaders(), Body: io.NopCloser(strings.NewReader(msg))}, nil
		}}
		cfg := &config.Config{}
		svc := &GatewayService{cfg: cfg, httpUpstream: upstream, rateLimitService: NewRateLimitService(repo, nil, cfg, nil, nil)}
		body := []byte(`{"model":"claude-opus-4-6","messages":[{"role":"user","content":"hello"}]}`)
		for i := int64(1); i <= 84; i++ {
			a := &Account{ID: i, Type: AccountTypeOAuth, Platform: PlatformAnthropic, Credentials: map[string]any{"access_token": "fixture"}}
			c, rec := creditTestContext("chat/completions", 13)
			_, err := svc.ForwardAsChatCompletions(context.Background(), c, a, body, nil)
			if known {
				require.ErrorIs(t, err, errLongContextCredits)
				require.Equal(t, 400, rec.Code)
			} else if i > 3 {
				require.ErrorIs(t, err, errAnthropicCircuit)
				require.Equal(t, 503, rec.Code)
			}
		}
		if known {
			require.Equal(t, 1, calls)
			require.Zero(t, repo.rateLimitCalls)
		} else {
			require.Equal(t, 3, calls)
			require.Equal(t, 3, repo.rateLimitCalls)
			require.True(t, repo.lastRateLimitReset.Before(time.Now().Add(time.Minute)))
		}
		require.Zero(t, repo.sessionWindowCalls)
	}
}

func TestAnthropicFailureGuardCallerReset(t *testing.T) {
	svc := &GatewayService{}
	c, _ := creditTestContext("messages", 13)
	a := &Account{ID: 1, Platform: PlatformAnthropic}
	require.NoError(t, svc.admitAnthropic(c, a, "opus", []byte("x"), clientMessages))
	for i := int64(1); i <= 3; i++ {
		a.ID = i
		require.True(t, svc.allowAnthropicFailure(c, a, 503, nil))
	}
	svc.anthropicSucceeded(c)
	c, _ = creditTestContext("chat/completions", 13)
	require.NoError(t, svc.admitAnthropic(c, a, "opus", []byte("x"), clientChat))
	a.ID = 4
	require.False(t, svc.allowAnthropicFailure(c, a, 503, nil))
}
