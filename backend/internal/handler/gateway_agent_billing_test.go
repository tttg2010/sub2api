package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type preflightAgentRepo struct {
	service.AgentCommissionRepository
	binding *service.AgentBinding
	err     error
	calls   int
}

func (r *preflightAgentRepo) GetBillingBinding(context.Context, int64) (*service.AgentBinding, error) {
	r.calls++
	return r.binding, r.err
}

func preflightHandler(repo *preflightAgentRepo) *GatewayHandler {
	h := newKeyBillingHandler(nil)
	agents := service.NewAgentCommissionService(repo, nil)
	h.gatewayService.SetAgentCommissionService(agents)
	h.openAIGatewayService.SetAgentCommissionService(agents)
	return h
}

func TestAgentPreflightRequestAsyncSnapshotFixedAcrossPatch(t *testing.T) {
	for _, initiallyBound := range []bool{true, false} {
		repo := &preflightAgentRepo{}
		if initiallyBound {
			repo.binding = &service.AgentBinding{Source: "register", CustomerRateManaged: true, SaleRateBp: 4000}
		}
		h := preflightHandler(repo)
		key := &service.APIKey{UserID: 20}
		c, _ := newKeyBillingContext(key)
		require.True(t, prepareAgentBillingRequest(c, key, h.gatewayService, h.errorResponse))
		source := c.Request.Context()
		var seen float64
		task, abandon := wrapUsageRecordTaskContext(source, func(ctx context.Context) {
			seen = service.AgentTokenRateFromContext(ctx, 20, 0.9)
		})
		defer abandon()
		// Simulate PATCH, including first activation, while the upstream is running.
		if repo.binding != nil {
			repo.binding.SaleRateBp = 5000
		} else {
			repo.binding = &service.AgentBinding{Source: "register", CustomerRateManaged: true, SaleRateBp: 5000}
		}
		task(context.Background())
		want := 0.9
		if initiallyBound {
			want = 0.4
		}
		require.Equal(t, want, seen)
		require.Equal(t, want, service.AgentTokenRateFromContext(source, 20, 0.9), "async copy must not mutate source")
		require.Equal(t, 1, repo.calls)
		fresh, err := h.gatewayService.PrepareAgentBillingContext(context.Background(), 20)
		require.NoError(t, err)
		require.Equal(t, 0.5, service.AgentTokenRateFromContext(fresh, 20, 0.9))
	}
}

func TestAgentPreflightFailsBeforeForwardAndSkipsExcluded(t *testing.T) {
	repo := &preflightAgentRepo{err: errors.New("private database error")}
	h := preflightHandler(repo)
	c, w := newKeyBillingContext(&service.APIKey{UserID: 20})
	forwarded := false
	if prepareAgentBillingRequest(c, &service.APIKey{UserID: 20}, h.gatewayService, h.errorResponse) {
		forwarded = true
	}
	require.False(t, forwarded)
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.NotContains(t, w.Body.String(), "private database error")
	for _, group := range []*service.Group{{SubscriptionType: service.SubscriptionTypeSubscription}, {FreeOpenAIFast: true}} {
		key := &service.APIKey{UserID: 20, Group: group}
		c, _ := newKeyBillingContext(key)
		require.True(t, prepareAgentBillingRequest(c, key, h.gatewayService, func(*gin.Context, int, string, string) { t.Fatal("excluded request must not fail") }))
		ctx := usageRecordContext(c.Request.Context(), context.Background())
		require.Equal(t, 0.9, service.AgentTokenRateFromContext(ctx, 20, 0.9))
	}
	require.Equal(t, 1, repo.calls)
}

func TestAgentPreflightKeyBillingPreviewScopedRate(t *testing.T) {
	for _, platform := range []string{service.PlatformOpenAI, service.PlatformAnthropic} {
		repo := &preflightAgentRepo{binding: &service.AgentBinding{Source: "register", CustomerRateManaged: true, SaleRateBp: 4000}}
		h := preflightHandler(repo)
		gid := int64(10)
		key := &service.APIKey{UserID: 20, GroupID: &gid, Group: &service.Group{ID: gid, Platform: platform, RateMultiplier: 0.9}}
		c, w := newKeyBillingContext(key)
		h.KeyBillingInfo(c)
		require.Equal(t, http.StatusOK, w.Code)
		var info keyBillingInfoResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &info))
		require.Equal(t, 0.4, info.ResolvedRateMultiplier)
		require.Equal(t, 0.4, info.EffectiveRateMultiplier)
		require.Equal(t, "standard_token_balance", info.AgentTokenRateScope)
		require.Contains(t, info.AgentTokenRateExclusions, "free_fast")
		require.Contains(t, info.AgentTokenRateExclusions, "media")
		require.Equal(t, 1, repo.calls)
	}
}

func TestAgentPreflightWebSocketRefreshPerTurn(t *testing.T) {
	for _, initiallyBound := range []bool{true, false} {
		repo := &preflightAgentRepo{}
		if initiallyBound {
			repo.binding = &service.AgentBinding{Source: "register", CustomerRateManaged: true, SaleRateBp: 4000}
		}
		h := preflightHandler(repo)
		key := &service.APIKey{UserID: 20}
		first, err := h.openAIGatewayService.PrepareAgentBillingContext(context.Background(), 20)
		require.NoError(t, err)
		var turns openAIWSTurnAgentBilling
		turns.store(1, first)
		oldTask := usageRecordContext(turns.forTurn(1, context.Background()), context.Background())
		repo.binding = &service.AgentBinding{Source: "register", CustomerRateManaged: true, SaleRateBp: 5000}
		second, err := refreshAgentBillingTurn(first, key, h.openAIGatewayService)
		require.NoError(t, err)
		turns.store(2, second)
		wantOld := 0.9
		if initiallyBound {
			wantOld = 0.4
		}
		require.Equal(t, wantOld, service.AgentTokenRateFromContext(oldTask, 20, 0.9))
		require.Equal(t, wantOld, service.AgentTokenRateFromContext(first, 20, 0.9))
		require.Equal(t, 0.5, service.AgentTokenRateFromContext(turns.forTurn(2, context.Background()), 20, 0.9))
		require.Equal(t, 2, repo.calls)
		key.Group = &service.Group{FreeOpenAIFast: true}
		excluded, err := refreshAgentBillingTurn(second, key, h.openAIGatewayService)
		require.NoError(t, err)
		require.Equal(t, 0.9, service.AgentTokenRateFromContext(excluded, 20, 0.9))
		key.Group.FreeOpenAIFast = false
		eligibleAgain, err := refreshAgentBillingTurn(excluded, key, h.openAIGatewayService)
		require.NoError(t, err)
		require.Equal(t, 0.5, service.AgentTokenRateFromContext(eligibleAgain, 20, 0.9))
		copied := service.CopyAgentBillingSnapshotContext(eligibleAgain, excluded)
		require.Equal(t, 0.5, service.AgentTokenRateFromContext(copied, 20, 0.9), "eligible turn clears the prior connection exclusion when copied")
		repo.binding.SaleRateBp = 6000
		third, err := refreshAgentBillingTurn(second, key, h.openAIGatewayService)
		require.NoError(t, err)
		turns.store(3, third)
		require.Equal(t, 0.5, service.AgentTokenRateFromContext(turns.forTurn(2, first), 20, 0.9), "previous AfterTurn retains its own snapshot after next BeforeTurn")
		require.Equal(t, 0.6, service.AgentTokenRateFromContext(turns.forTurn(3, first), 20, 0.9))
	}
}
