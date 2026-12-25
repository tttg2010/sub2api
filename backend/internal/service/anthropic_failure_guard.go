package service

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// V2 serves a single instance. Keep failures shared across endpoints and
// requests, but never store prompts, tokens, or upstream response text.
const (
	anthropicFailureBudget = 3
	anthropicQuietPeriod   = 5 * time.Minute
	anthropicProbeInterval = time.Minute
	anthropicMaxCircuits   = 4096
	anthropicAttemptKey    = "gateway.anthropic_attempts"
	anthropicCallerKey     = "gateway.anthropic_caller"
	anthropicPayloadKey    = "gateway.anthropic_payload"
)

var errAnthropicCircuit = errors.New("Repeated upstream failures. Please wait before retrying.")

type anthropicFaultKey struct {
	group, user int64
	model       string
	large       bool
	payload     string
	status      int // non-zero only for the group-wide write budget
}

type anthropicFailureWindow struct {
	accounts [anthropicFailureBudget]int64
	n        int
	last     time.Time
	probeAt  time.Time
}

type anthropicFailureGuard struct {
	mu      sync.Mutex
	windows map[anthropicFaultKey]anthropicFailureWindow
	sweepAt time.Time
}

// admit pauses only the failing caller/model/size class. A short request
// must still work after repeated large failures. Permit one probe per minute
// while the fault persists, not a fresh batch of three every minute.
func (g *anthropicFailureGuard) admit(key anthropicFaultKey, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	w, ok := g.windows[key]
	if !ok || now.Sub(w.last) >= anthropicQuietPeriod {
		return true
	}
	if key.payload != "" {
		return false
	}
	if w.n < anthropicFailureBudget {
		return true
	}
	if now.Before(w.probeAt) {
		return false
	}
	w.probeAt = now.Add(anthropicProbeInterval)
	g.windows[key] = w
	return true
}

// record is atomic even for a burst already in flight. Once the same class
// fails on three distinct accounts no fourth account gets a speculative
// cooldown. Repeated failures extend the quiet period, never the budget.
func (g *anthropicFailureGuard) record(key anthropicFaultKey, id int64, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.windows == nil {
		g.windows = make(map[anthropicFaultKey]anthropicFailureWindow)
	}
	if !now.Before(g.sweepAt) {
		for k, w := range g.windows {
			if now.Sub(w.last) >= anthropicQuietPeriod {
				delete(g.windows, k)
			}
		}
		g.sweepAt = now.Add(time.Minute)
	}
	w, ok := g.windows[key]
	if !ok && len(g.windows) >= anthropicMaxCircuits {
		return false
	}
	if now.Sub(w.last) >= anthropicQuietPeriod {
		w = anthropicFailureWindow{}
	}
	w.last = now
	// Repeated failures on an already-counted account do not consume another
	// distinct-account slot. Keep its normal credential/cooldown handling
	// available even after the budget is full; never admit a fourth account.
	for _, existing := range w.accounts[:w.n] {
		if existing == id {
			g.windows[key] = w
			return true
		}
	}
	allowed := w.n < anthropicFailureBudget
	if allowed {
		w.accounts[w.n] = id
		w.n++
		if w.n == anthropicFailureBudget {
			slog.Warn("anthropic_failure_guard_open", "group_id", key.group, "user_id", key.user, "status", key.status, "large", key.large)
		}
	}
	if w.n == anthropicFailureBudget {
		w.probeAt = now.Add(anthropicProbeInterval)
	}
	g.windows[key] = w
	return allowed
}

func (format anthropicClientFormat) circuitError(c *gin.Context) error {
	c.Header("Retry-After", strconv.Itoa(int(anthropicProbeInterval/time.Second)))
	return format.reject(c, http.StatusServiceUnavailable, "api_error", errAnthropicCircuit)
}

func (s *GatewayService) admitAnthropic(c *gin.Context, a *Account, model string, body []byte, format anthropicClientFormat) error {
	if c == nil || a == nil || a.Platform != PlatformAnthropic {
		return nil
	}
	// The same Gin context survives same-account retries, re-selection and
	// fallback groups, even if a handler recreates its FailoverState.
	n := c.GetInt(anthropicAttemptKey)
	if n >= anthropicFailureBudget {
		return format.circuitError(c)
	}
	c.Set(anthropicAttemptKey, n+1)
	apiKey := getAPIKeyFromContext(c)
	if apiKey == nil || apiKey.UserID <= 0 {
		return nil
	}
	key := anthropicFaultKey{user: apiKey.UserID, model: strings.ToLower(strings.TrimSpace(model)), large: len(body) >= 256<<10}
	if apiKey.GroupID != nil {
		key.group = *apiKey.GroupID
	}
	now := time.Now()
	// Rejected long inputs are often replayed by a client after a fresh HTTP
	// request. Cache only their digest, scoped to this user and group.
	if n == 0 {
		payload := key
		payload.payload = HashUsageRequestPayload(body)
		if payload.payload != "" && !s.anthropicGuard.admit(payload, now) {
			return format.reject(c, http.StatusBadRequest, "invalid_request_error", errLongContextCredits)
		}
		c.Set(anthropicPayloadKey, payload)
	}
	if !s.anthropicGuard.admit(key, now) {
		return format.circuitError(c)
	}
	c.Set(anthropicCallerKey, key)
	return nil
}

// Only successful traffic from this caller closes its admission circuit.
// Never reset the shared write budget on unrelated successes.
func (s *GatewayService) anthropicSucceeded(c *gin.Context) {
	if c == nil {
		return
	}
	value, _ := c.Get(anthropicCallerKey)
	if key, ok := value.(anthropicFaultKey); ok {
		s.anthropicGuard.mu.Lock()
		delete(s.anthropicGuard.windows, key)
		s.anthropicGuard.mu.Unlock()
	}
}

// Bracket a provider incident at the point of failure, not on admission:
// unrelated customers can still succeed, but changing key, model or endpoint
// cannot multiply the number of accounts written off by the same fault.
func (s *GatewayService) allowAnthropicFailure(c *gin.Context, a *Account, status int, headers http.Header) bool {
	if c == nil || a == nil || a.Platform != PlatformAnthropic {
		return true
	}
	value, _ := c.Get(anthropicCallerKey)
	caller, ok := value.(anthropicFaultKey)
	if !ok {
		return true
	}
	now := time.Now()
	// Independent, verified quota windows still belong to the account.
	if status == http.StatusTooManyRequests && (selectAnthropicExhaustedWindow(headers, now) != nil || selectAnthropicFableWindowLimit(headers, now) != nil) {
		s.anthropicGuard.record(caller, a.ID, now)
		return true
	}
	if status >= 500 && status != 529 {
		status = 500
	}
	pool := anthropicFaultKey{group: caller.group, status: status}
	allowed := s.anthropicGuard.record(pool, a.ID, now)
	s.anthropicGuard.record(caller, a.ID, now)
	return allowed
}
