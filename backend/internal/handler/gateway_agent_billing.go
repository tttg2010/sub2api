package handler

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type agentBillingContextPreparer interface {
	PrepareAgentBillingContext(context.Context, int64) (context.Context, error)
}

// Freeze pricing before selection or reservation, even when reservations are
// disabled. The same context must be handed to the asynchronous usage recorder.
func prepareAgentBillingRequest(c *gin.Context, key *service.APIKey, preparer agentBillingContextPreparer, writeError func(*gin.Context, int, string, string)) bool {
	if c == nil || c.Request == nil || key == nil || preparer == nil {
		return true
	}
	if key.Group != nil && (key.Group.IsSubscriptionType() || key.Group.FreeOpenAIFast) {
		c.Request = c.Request.WithContext(service.WithAgentTokenBillingExcluded(c.Request.Context()))
		return true
	}
	ctx, err := preparer.PrepareAgentBillingContext(c.Request.Context(), key.UserID)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "agent billing preflight unavailable", "user_id", key.UserID, "error", err)
		writeError(c, http.StatusServiceUnavailable, "api_error", "Billing information is temporarily unavailable")
		return false
	}
	c.Request = c.Request.WithContext(ctx)
	return true
}

type agentBillingContextRefresher interface {
	RefreshAgentBillingContext(context.Context, int64) (context.Context, error)
}

func refreshAgentBillingTurn(ctx context.Context, key *service.APIKey, refresher agentBillingContextRefresher) (context.Context, error) {
	if key.Group != nil && (key.Group.IsSubscriptionType() || key.Group.FreeOpenAIFast) {
		return service.WithAgentTokenBillingExcluded(ctx), nil
	}
	return refresher.RefreshAgentBillingContext(ctx, key.UserID)
}

type openAIWSTurnAgentBillingSnapshot struct {
	ctx       context.Context
	pricingAt time.Time
}

// Keep current and previous turns, matching the API-key billing snapshot: the
// next BeforeTurn may precede the previous AfterTurn. Detached queued recorders
// keep their own immutable copy after this bounded map advances.
type openAIWSTurnAgentBilling struct {
	mu        sync.Mutex
	snapshots map[int]openAIWSTurnAgentBillingSnapshot
}

func (s *openAIWSTurnAgentBilling) store(turn int, ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.snapshots == nil {
		s.snapshots = make(map[int]openAIWSTurnAgentBillingSnapshot, 2)
	}
	for previous := range s.snapshots {
		if previous < turn-1 {
			delete(s.snapshots, previous)
		}
	}
	s.snapshots[turn] = openAIWSTurnAgentBillingSnapshot{ctx: service.CopyAgentBillingSnapshotContext(ctx, context.Background()), pricingAt: service.RequestPricingAtFromContext(ctx)}
}

func (s *openAIWSTurnAgentBilling) forTurn(turn int, fallback context.Context) context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	if snapshot, ok := s.snapshots[turn]; ok {
		return service.CopyAgentBillingSnapshotContext(snapshot.ctx, fallback)
	}
	return fallback
}

func (s *openAIWSTurnAgentBilling) pricingAt(turn int, fallback time.Time) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if snapshot, ok := s.snapshots[turn]; ok && !snapshot.pricingAt.IsZero() {
		return snapshot.pricingAt
	}
	return fallback
}
