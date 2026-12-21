package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const anthropicLongContextMessage = "Usage credits are required for long context requests."

var errLongContextCredits = errors.New("Long context is unavailable for this request. Shorten the conversation or start a new chat.")

// Only match the provider's message field, never arbitrary echoed input, a
// generic credits_required (e.g. Fable), or an exhausted included allowance.
func isAnthropicLongContextError(account *Account, status int, body []byte) bool {
	if account == nil || account.Platform != PlatformAnthropic || status != http.StatusTooManyRequests {
		return false
	}
	return isLongContextCreditPayload(body)
}

func isLongContextCreditPayload(body []byte) bool {
	e := gjson.GetBytes(body, "error")
	code := strings.TrimSpace(e.Get("details.error_code").String())
	if (code != "" && !strings.EqualFold(code, "credits_required")) || e.Get("details.exhausted_included_allowance").Bool() {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(e.Get("message").String()))
	msg = strings.ReplaceAll(msg, "long-context", "long context")
	return strings.EqualFold(strings.TrimSuffix(msg, "."), strings.TrimSuffix(anthropicLongContextMessage, "."))
}

type anthropicClientFormat uint8

const (
	clientMessages anthropicClientFormat = iota
	clientChat
	clientResponses
)

// A queue keepalive may already have committed HTTP 200. Finish that stream
// in the client's protocol rather than appending a second JSON response.
func (format anthropicClientFormat) reject(c *gin.Context, status int, kind string, err error) error {
	MarkResponseCommitted(c)
	if format == clientMessages {
		writeGatewayErrorResponse(c, status, kind, err.Error())
	} else if gatewaySSEStarted(c) {
		MarkOpsStreamError(c, kind, err.Error(), status)
		if format == clientChat {
			c.SSEvent("", gin.H{"error": gin.H{"type": kind, "message": err.Error()}})
		} else {
			c.SSEvent("response.failed", gin.H{"type": "response.failed", "response": gin.H{
				"status": "failed", "error": gin.H{"code": kind, "message": err.Error()},
			}})
		}
		c.Writer.Flush()
	} else if format == clientChat {
		writeGatewayCCError(c, status, kind, err.Error())
	} else {
		writeResponsesError(c, status, kind, err.Error())
	}
	return err
}

// Returning a committed request error, not UpstreamFailoverError, prevents
// both gateway account rotation and client SDK retries of the unchanged input.
func (s *GatewayService) checkAnthropicFailure(ctx context.Context, c *gin.Context, account *Account, resp *http.Response, body []byte, format anthropicClientFormat) error {
	if !isAnthropicLongContextError(account, resp.StatusCode, body) {
		if (s.shouldFailoverUpstreamError(resp.StatusCode) || resp.StatusCode == http.StatusPaymentRequired) && !s.allowAnthropicFailure(c, account, resp.StatusCode, resp.Header) {
			setOpsUpstreamError(c, resp.StatusCode, "Repeated upstream failure across accounts", "")
			appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
				ProxyID: opsUpstreamProxyID(account), ProxyName: opsUpstreamProxyName(account),
				Platform: account.Platform, AccountID: account.ID, UpstreamStatusCode: resp.StatusCode,
				UpstreamRequestID: resp.Header.Get("x-request-id"), Kind: "http_error", Scope: "provider",
				Reason: "account_spread_guard", Message: "Repeated upstream failure across accounts",
			})
			return format.circuitError(c)
		}
		return nil
	}
	if v, ok := c.Get(anthropicPayloadKey); ok {
		if k, valid := v.(anthropicFaultKey); valid && k.payload != "" {
			s.anthropicGuard.record(k, account.ID, time.Now())
		}
	}
	if s.rateLimitService != nil {
		s.rateLimitService.HandleUpstreamError(ctx, account, resp.StatusCode, resp.Header, body)
	}
	setOpsUpstreamError(c, resp.StatusCode, anthropicLongContextMessage, "")
	appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
		ProxyID: opsUpstreamProxyID(account), ProxyName: opsUpstreamProxyName(account),
		Platform: account.Platform, AccountID: account.ID, UpstreamStatusCode: resp.StatusCode,
		UpstreamRequestID: resp.Header.Get("x-request-id"), Kind: "http_error", Scope: "request",
		Reason: "long_context_credits_required", Message: anthropicLongContextMessage,
	})
	return format.reject(c, http.StatusBadRequest, "invalid_request_error", errLongContextCredits)
}
