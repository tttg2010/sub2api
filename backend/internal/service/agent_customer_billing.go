package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/shopspring/decimal"
	"math"
	"time"
)

// Request ingress supplies the immutable admission snapshot, including absence.
// Internal callers without ingress context fall back to billing-calculation time.
// Direct DB reads bypass group/auth caches and fail closed on lookup errors.
func agentBillingSnapshot(ctx context.Context, svc *AgentCommissionService, cfg *config.Config, user *User, key *APIKey, sub *UserSubscription) (*AgentBinding, error) {
	if svc == nil || user == nil || (cfg != nil && cfg.RunMode == config.RunModeSimple) || (sub != nil && key != nil && key.Group != nil && key.Group.IsSubscriptionType()) {
		return nil, nil
	}
	if snapshot, ok := ctx.Value(agentBillingContextKey{}).(agentRequestBillingSnapshot); ok && snapshot.UserID == user.ID {
		if snapshot.Binding == nil {
			return nil, nil
		}
		cp := *snapshot.Binding
		return &cp, nil
	}
	if agentTokenBillingExcluded(ctx) {
		return nil, nil
	}
	b, err := svc.repo.GetBillingBinding(ctx, user.ID)
	if err != nil || b == nil {
		return nil, err
	}
	cp := *b
	return &cp, nil
}

type agentBillingContextKey struct{}
type agentTokenBillingExcludedKey struct{}

func WithAgentTokenBillingExcluded(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, agentTokenBillingExcludedKey{}, true)
}
func agentTokenBillingExcluded(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	excluded, _ := ctx.Value(agentTokenBillingExcludedKey{}).(bool)
	return excluded
}

type agentRequestBillingSnapshot struct {
	UserID  int64
	Binding *AgentBinding
}

// PrepareAgentBillingContext fixes both presence and absence before admission.
// A later first activation cannot change the price of an admitted request.
func prepareAgentBillingContext(ctx context.Context, svc *AgentCommissionService, cfg *config.Config, userID int64) (context.Context, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if existing, ok := ctx.Value(agentBillingContextKey{}).(agentRequestBillingSnapshot); ok && existing.UserID == userID {
		return ctx, nil
	}
	var binding *AgentBinding
	if !agentTokenBillingExcluded(ctx) && svc != nil && userID > 0 && (cfg == nil || cfg.RunMode != config.RunModeSimple) {
		var err error
		binding, err = svc.repo.GetBillingBinding(ctx, userID)
		if err != nil {
			return ctx, err
		}
		if binding != nil {
			cp := *binding
			binding = &cp
		}
	}
	return context.WithValue(ctx, agentBillingContextKey{}, agentRequestBillingSnapshot{UserID: userID, Binding: binding}), nil
}

func (s *GatewayService) PrepareAgentBillingContext(ctx context.Context, userID int64) (context.Context, error) {
	if s == nil {
		return ctx, nil
	}
	return prepareAgentBillingContext(ctx, s.agentCommission, s.cfg, userID)
}
func (s *OpenAIGatewayService) PrepareAgentBillingContext(ctx context.Context, userID int64) (context.Context, error) {
	if s == nil {
		return ctx, nil
	}
	return prepareAgentBillingContext(ctx, s.agentCommission, s.cfg, userID)
}

// RefreshAgentBillingContext starts a new WebSocket turn without retaining the
// previous turn's binding. The returned context leaves already-captured tasks intact.
func (s *GatewayService) RefreshAgentBillingContext(ctx context.Context, userID int64) (context.Context, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = context.WithValue(ctx, agentTokenBillingExcludedKey{}, false)
	return s.PrepareAgentBillingContext(context.WithValue(ctx, agentBillingContextKey{}, agentRequestBillingSnapshot{UserID: -1}), userID)
}
func (s *OpenAIGatewayService) RefreshAgentBillingContext(ctx context.Context, userID int64) (context.Context, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = context.WithValue(ctx, agentTokenBillingExcludedKey{}, false)
	return s.PrepareAgentBillingContext(context.WithValue(ctx, agentBillingContextKey{}, agentRequestBillingSnapshot{UserID: -1}), userID)
}

// AgentTokenRateFromContext is token-only. Never use it for independently priced
// media, subscriptions, Free Fast or per-request pricing.
func AgentTokenRateFromContext(ctx context.Context, userID int64, fallback float64) float64 {
	if ctx == nil || agentTokenBillingExcluded(ctx) {
		return fallback
	}
	snapshot, ok := ctx.Value(agentBillingContextKey{}).(agentRequestBillingSnapshot)
	if !ok || snapshot.UserID != userID {
		return fallback
	}
	b := snapshot.Binding
	if b == nil || !b.CustomerRateManaged || b.Source != "register" || b.EndedAt != nil || b.SaleRateBp <= 0 || b.SaleRateBp > AgentDiscountRateMax {
		return fallback
	}
	return float64(b.SaleRateBp) / 10000
}

func CopyAgentBillingSnapshotContext(source, target context.Context) context.Context {
	if target == nil {
		target = context.Background()
	}
	if source == nil {
		return target
	}
	if excluded, ok := source.Value(agentTokenBillingExcludedKey{}).(bool); ok {
		target = context.WithValue(target, agentTokenBillingExcludedKey{}, excluded)
	}
	if snapshot, ok := source.Value(agentBillingContextKey{}).(agentRequestBillingSnapshot); ok {
		target = context.WithValue(target, agentTokenBillingExcludedKey{}, agentTokenBillingExcluded(source))
		if snapshot.Binding != nil {
			cp := *snapshot.Binding
			snapshot.Binding = &cp
		}
		return context.WithValue(target, agentBillingContextKey{}, snapshot)
	}
	return target
}

// Replace (never multiply) the user/group discount only for pure token balance
// usage. Provider eligibility, resolved raw prices and peak factors remain intact.
// Media, tools, storage and non-token channel prices keep their existing prices.
func applyAgentCustomerTokenRate(b *AgentBinding, key *APIKey, cost *CostBreakdown, pricingAt time.Time, excluded bool) (float64, bool) {
	if b == nil || !b.CustomerRateManaged || b.EndedAt != nil || b.Source != "register" || excluded || cost == nil || cost.TotalCost <= 0 || math.IsNaN(cost.TotalCost) || math.IsInf(cost.TotalCost, 0) || cost.ImageInputCost > 0 || cost.ImageOutputCost > 0 || (cost.BillingMode != "" && cost.BillingMode != string(BillingModeToken)) {
		return 0, false
	}
	if b.SaleRateBp <= 0 || b.SaleRateBp > AgentDiscountRateMax {
		return 0, false
	}
	multiplier, _ := computePeakAwareMultipliers(key, float64(b.SaleRateBp)/10000, pricingAt)
	if multiplier <= 0 || math.IsNaN(multiplier) || math.IsInf(multiplier, 0) {
		return 0, false
	}
	cost.ActualCost = decimal.NewFromFloat(cost.TotalCost).Mul(decimal.NewFromFloat(multiplier)).Round(UsageBillingMonetaryScale).InexactFloat64()
	return multiplier, true
}
