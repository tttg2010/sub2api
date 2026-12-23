package service

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

func preflightManagedContext(group *Group, managed bool, bp int) context.Context {
	ctx := context.WithValue(context.Background(), ctxkey.UserID, int64(20))
	ctx = context.WithValue(ctx, ctxkey.Group, group)
	return context.WithValue(ctx, agentBillingContextKey{}, agentRequestBillingSnapshot{UserID: 20, Binding: &AgentBinding{Source: "register", CustomerRateManaged: managed, SaleRateBp: bp}})
}

func TestAgentPreflightProfitBoundsBothPossibleSettlements(t *testing.T) {
	for _, legacy := range []float64{0.2, 0.8} {
		for _, excluded := range []bool{false, true} {
			group := profitControlTestGroup(10, 0.1, 0)
			group.RateMultiplier = legacy
			group.PeakRateEnabled, group.PeakStart, group.PeakEnd, group.PeakRateMultiplier = true, "00:00", "23:59", 1.5
			at := time.Date(2026, 7, 12, 12, 0, 0, 0, timezone.Location())
			ctx := preflightManagedContext(group, true, 4000)
			if excluded {
				ctx = WithAgentTokenBillingExcluded(ctx)
			}
			ctx = context.WithValue(ctx, openAIPricingAtCtxKey{}, at)
			gatewayCtx, _ := WithGatewayTokenRequestPricing(ctx)
			// Use the same explicit timestamp in both gate implementations.
			gatewayCtx = context.WithValue(gatewayCtx, gatewayTokenRequestPricingAtCtxKey{}, at)
			openAI := (&OpenAIGatewayService{}).resolveOpenAIProfitControlGate(ctx, &group.ID)
			gatewayCtx = (&GatewayService{}).withGatewayProfitControlGate(gatewayCtx, &group.ID)
			gateway, _ := gatewayCtx.Value(openAIProfitControlGateCtxKey{}).(*openAIProfitControlGate)
			want := math.Min(legacy, 0.4) * group.PeakMultiplierAt(at) * 0.9
			if excluded {
				want = legacy * group.PeakMultiplierAt(at) * 0.9
			}
			require.NotNil(t, openAI)
			require.NotNil(t, gateway)
			require.InDelta(t, want, openAI.threshold, 1e-12)
			require.InDelta(t, want, gateway.threshold, 1e-12)
			group.SubscriptionType = SubscriptionTypeSubscription
			subGate := (&OpenAIGatewayService{}).resolveOpenAIProfitControlGate(ctx, &group.ID)
			require.InDelta(t, legacy*1.5*0.9, subGate.threshold, 1e-12, "subscription peak preserved exactly once")
		}
	}
}

func TestAgentPreflightReservationBoundsAndExcludedPrices(t *testing.T) {
	cfg := &config.Config{}
	billing := NewBillingService(cfg, nil)
	d := inflightEstimateDeps{cfg: cfg, billing: billing}
	group := &Group{ID: 10, RateMultiplier: 0.2, SubscriptionType: SubscriptionTypeStandard}
	key := &APIKey{UserID: 20, User: &User{ID: 20}, GroupID: &group.ID, Group: group}
	req := InflightEstimateRequest{Model: "claude-sonnet-4-5", BodyBytes: 400, MaxTokens: 100, Kind: InflightEstimateToken}
	legacy, ok := d.estimate(context.Background(), key, req)
	require.True(t, ok)
	managedCtx := preflightManagedContext(group, true, 4000)
	managed, ok := d.estimate(managedCtx, key, req)
	require.True(t, ok)
	require.InDelta(t, legacy*2, managed, 1e-12)
	// Both pure-token settlement and an excluded mixed settlement fit inside the reservation.
	require.GreaterOrEqual(t, managed, legacy)
	group.RateMultiplier = 0.8
	legacyHigh, _ := d.estimate(context.Background(), key, req)
	managedHigh, _ := d.estimate(managedCtx, key, req)
	require.InDelta(t, legacyHigh, managedHigh, 1e-12)
	for _, kind := range []InflightEstimateKind{InflightEstimateImage, InflightEstimateVideo, InflightEstimateAudio, InflightEstimatePerRequest} {
		req.Kind = kind
		a := d.estimateOne(context.Background(), key, req.Model, req, 0.2, 0.2)
		b := d.estimateOne(managedCtx, key, req.Model, req, 0.2, 0.2)
		require.Equal(t, a, b)
	}
	req.Kind, req.SearchCalls = InflightEstimateToken, 1
	require.Equal(t, d.estimateOne(context.Background(), key, req.Model, req, 0.2, 0.2), d.estimateOne(managedCtx, key, req.Model, req, 0.2, 0.2))
	req.SearchCalls = 0
	for _, mode := range []string{"legacy", "subscription", "free_fast", "simple"} {
		group.SubscriptionType, group.FreeOpenAIFast, cfg.RunMode = SubscriptionTypeStandard, false, ""
		ctx := managedCtx
		switch mode {
		case "legacy":
			ctx = preflightManagedContext(group, false, 4000)
		case "subscription":
			group.SubscriptionType = SubscriptionTypeSubscription
		case "free_fast":
			group.FreeOpenAIFast = true
		case "simple":
			cfg.RunMode = config.RunModeSimple
		}
		require.Equal(t, d.estimateOne(context.Background(), key, req.Model, req, 0.2, 0.2), d.estimateOne(ctx, key, req.Model, req, 0.2, 0.2), mode)
	}
	cfg.RunMode = ""
	group.FreeOpenAIFast = true
	for _, tier := range []string{"", "priority"} {
		req.ServiceTier = tier
		require.Equal(t, d.estimateOne(context.Background(), key, req.Model, req, 0.2, 0.2), d.estimateOne(managedCtx, key, req.Model, req, 0.2, 0.2), "Free Fast group excludes both standard and priority requests")
	}
}
