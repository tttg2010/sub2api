package service

import (
	"context"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"math"
	"testing"
	"time"
)

func TestAgentCustomerRateValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*Agent, *AgentBinding, *UpdateAgentCustomerRateInput)
		base   int
		want   error
	}{
		{name: "min", base: 3000},
		{name: "max", base: 3000, mutate: func(a *Agent, b *AgentBinding, in *UpdateAgentCustomerRateInput) { in.SaleRateBp = 5000 }},
		{name: "lower", base: 3000, mutate: func(a *Agent, b *AgentBinding, in *UpdateAgentCustomerRateInput) { in.SaleRateBp = 2999 }, want: ErrAgentRateOutOfRange},
		{name: "upper", base: 3000, mutate: func(a *Agent, b *AgentBinding, in *UpdateAgentCustomerRateInput) { in.SaleRateBp = 5001 }, want: ErrAgentRateOutOfRange},
		{name: "global-floor", base: 4000, want: ErrAgentRateOutOfRange},
		{name: "binding-floor", base: 1900, mutate: func(a *Agent, b *AgentBinding, in *UpdateAgentCustomerRateInput) { b.BaseRateBp = 3500 }, want: ErrAgentRateOutOfRange},
		{name: "IDOR", base: 3000, mutate: func(a *Agent, b *AgentBinding, in *UpdateAgentCustomerRateInput) { b.AgentID = 99 }, want: ErrAgentBindingNotFound},
		{name: "actor", base: 3000, mutate: func(a *Agent, b *AgentBinding, in *UpdateAgentCustomerRateInput) { in.ActorUserID = 99 }, want: ErrAgentBindingNotFound},
		{name: "ended", base: 3000, mutate: func(a *Agent, b *AgentBinding, in *UpdateAgentCustomerRateInput) { now := time.Now(); b.EndedAt = &now }, want: ErrAgentCustomerNotEditable},
		{name: "manual", base: 3000, mutate: func(a *Agent, b *AgentBinding, in *UpdateAgentCustomerRateInput) { b.Source = "manual" }, want: ErrAgentCustomerNotEditable},
		{name: "paused", base: 3000, mutate: func(a *Agent, b *AgentBinding, in *UpdateAgentCustomerRateInput) { a.Status = AgentStatusPaused }, want: ErrAgentDisabled},
		{name: "terminated", base: 3000, mutate: func(a *Agent, b *AgentBinding, in *UpdateAgentCustomerRateInput) { a.Status = AgentStatusTerminated }, want: ErrAgentDisabled},
		{name: "stale", base: 3000, mutate: func(a *Agent, b *AgentBinding, in *UpdateAgentCustomerRateInput) { in.ExpectedSaleRateBp = 3999 }, want: ErrAgentRateConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &Agent{ID: 1, UserID: 10, Status: AgentStatusActive, AllowMinRateBp: 2000, AllowMaxRateBp: 5000}
			b := &AgentBinding{AgentID: 1, CustomerUserID: 20, SaleRateBp: 4000, BaseRateBp: 3000, Source: "register"}
			in := UpdateAgentCustomerRateInput{ActorUserID: 10, CustomerUserID: 20, SaleRateBp: 3000, ExpectedSaleRateBp: 4000}
			if tc.mutate != nil {
				tc.mutate(a, b, &in)
			}
			require.ErrorIs(t, ValidateAgentCustomerRate(a, b, tc.base, in), tc.want)
		})
	}
}

func TestAgentCustomerRateSnapshotAndHistory(t *testing.T) {
	ctx := context.Background()
	repo := newAgentMemoryRepo()
	svc := NewAgentCommissionService(repo, &agentFakeSettings{enabled: true, baseBp: 3000})
	a, err := repo.CreateAgent(ctx, &Agent{UserID: 10, Status: AgentStatusActive, AllowMinRateBp: 3000, AllowMaxRateBp: 6000})
	require.NoError(t, err)
	_, err = repo.CreateBinding(ctx, &AgentBinding{AgentID: a.ID, CustomerUserID: 20, SaleRateBp: 4000, BaseRateBp: 3000, Source: "register", CustomerRateManaged: true})
	require.NoError(t, err)
	old, err := agentBillingSnapshot(ctx, svc, nil, &User{ID: 20}, nil, nil)
	require.NoError(t, err)
	_, err = svc.UpdateCustomerRate(ctx, UpdateAgentCustomerRateInput{ActorUserID: 10, CustomerUserID: 20, SaleRateBp: 5000, ExpectedSaleRateBp: 4000})
	require.NoError(t, err)
	require.Equal(t, 4000, old.SaleRateBp)
	writeAgentCommission(ctx, svc, &postUsageBillingParams{User: &User{ID: 20}, Cost: &CostBreakdown{TotalCost: 100, ActualCost: 40}, AgentBindingSnapshot: old, AgentRateApplied: true, DeductionKey: "old"})
	require.Equal(t, 4000, repo.events[1].SaleRateBp)
	require.Equal(t, 10.0, repo.events[1].Commission)
	fresh, err := agentBillingSnapshot(ctx, svc, nil, &User{ID: 20}, nil, nil)
	require.NoError(t, err)
	cost := &CostBreakdown{TotalCost: 100, ActualCost: 90, BillingMode: string(BillingModeToken)}
	rate, ok := applyAgentCustomerTokenRate(fresh, nil, cost, time.Now(), false)
	require.True(t, ok)
	require.Equal(t, 0.5, rate)
	require.Equal(t, 50.0, cost.ActualCost)
	cmd := buildUsageBillingCommand("new", &UsageLog{}, &postUsageBillingParams{Cost: cost, User: &User{ID: 20}, APIKey: &APIKey{ID: 3}, Account: &Account{ID: 4}})
	require.Equal(t, 50.0, cmd.BalanceCost)
	writeAgentCommission(ctx, svc, &postUsageBillingParams{User: &User{ID: 20}, Cost: cost, AgentBindingSnapshot: fresh, AgentRateApplied: true, DeductionKey: "new"})
	require.Equal(t, 20.0, repo.events[2].Commission)
	require.Equal(t, 10.0, repo.events[1].Commission)
}

func TestAgentCustomerTokenRateExclusions(t *testing.T) {
	for _, tc := range []struct {
		name              string
		managed, excluded bool
		mode              string
	}{{"legacy", false, false, "token"}, {"media", true, true, "token"}, {"per-request", true, false, "per_request"}, {"image", true, false, "image"}} {
		t.Run(tc.name, func(t *testing.T) {
			c := &CostBreakdown{TotalCost: 100, ActualCost: 70, BillingMode: tc.mode}
			_, ok := applyAgentCustomerTokenRate(&AgentBinding{CustomerRateManaged: tc.managed, Source: "register", SaleRateBp: 4000}, nil, c, time.Now(), tc.excluded)
			require.False(t, ok)
			require.Equal(t, 70.0, c.ActualCost)
		})
	}
}

type agentBillingFailureRepo struct{ AgentCommissionRepository }

func (agentBillingFailureRepo) GetBillingBinding(context.Context, int64) (*AgentBinding, error) {
	return nil, errors.New("database unavailable")
}
func TestAgentCustomerBillingLookupFailure(t *testing.T) {
	svc := NewAgentCommissionService(agentBillingFailureRepo{}, nil)
	_, err := agentBillingSnapshot(context.Background(), svc, nil, &User{ID: 20}, nil, nil)
	require.Error(t, err)
	b, err := agentBillingSnapshot(context.Background(), svc, &config.Config{RunMode: config.RunModeSimple}, &User{ID: 20}, nil, nil)
	require.NoError(t, err)
	require.Nil(t, b)
	b, err = agentBillingSnapshot(context.Background(), svc, nil, &User{ID: 20}, &APIKey{Group: &Group{SubscriptionType: SubscriptionTypeSubscription}}, &UserSubscription{})
	require.NoError(t, err)
	require.Nil(t, b)
}

func TestAgentCustomerRateFiniteAndImageGuards(t *testing.T) {
	b := &AgentBinding{CustomerRateManaged: true, Source: "register", SaleRateBp: 4000}
	for _, total := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1, 0} {
		c := &CostBreakdown{TotalCost: total, ActualCost: 7}
		require.NotPanics(t, func() { _, ok := applyAgentCustomerTokenRate(b, nil, c, time.Now(), false); require.False(t, ok) })
		require.Equal(t, 7.0, c.ActualCost)
	}
	c := &CostBreakdown{TotalCost: 100, ActualCost: 70, ImageInputCost: 10, BillingMode: "token"}
	_, ok := applyAgentCustomerTokenRate(b, nil, c, time.Now(), false)
	require.False(t, ok)
	require.Equal(t, 70.0, c.ActualCost)
}

func TestAgentCustomerFirstActivationAdmissionSnapshot(t *testing.T) {
	repo := newAgentMemoryRepo()
	ctx := context.Background()
	svc := NewAgentCommissionService(repo, &agentFakeSettings{enabled: true})
	a, err := repo.CreateAgent(ctx, &Agent{UserID: 10, Status: "active", AllowMinRateBp: 3000, AllowMaxRateBp: 6000})
	require.NoError(t, err)
	_, err = repo.CreateBinding(ctx, &AgentBinding{AgentID: a.ID, CustomerUserID: 20, SaleRateBp: 4000, BaseRateBp: 3000, Source: "register"})
	require.NoError(t, err)
	admitted, err := prepareAgentBillingContext(ctx, svc, nil, 20)
	require.NoError(t, err)
	_, err = svc.UpdateCustomerRate(ctx, UpdateAgentCustomerRateInput{ActorUserID: 10, CustomerUserID: 20, SaleRateBp: 4000, ExpectedSaleRateBp: 4000})
	require.NoError(t, err)
	detached := CopyAgentBillingSnapshotContext(admitted, context.Background())
	old, err := agentBillingSnapshot(detached, svc, nil, &User{ID: 20}, nil, nil)
	require.NoError(t, err)
	require.False(t, old.CustomerRateManaged)
	require.Equal(t, 0.8, AgentTokenRateFromContext(detached, 20, 0.8))
	fresh, err := prepareAgentBillingContext(ctx, svc, nil, 20)
	require.NoError(t, err)
	require.Equal(t, 0.4, AgentTokenRateFromContext(fresh, 20, 0.8))
	require.Equal(t, 0.8, AgentTokenRateFromContext(fresh, 99, 0.8))
	absent, err := prepareAgentBillingContext(ctx, svc, nil, 99)
	require.NoError(t, err)
	_, err = repo.CreateBinding(ctx, &AgentBinding{AgentID: a.ID, CustomerUserID: 99, SaleRateBp: 4000, BaseRateBp: 3000, Source: "register", CustomerRateManaged: true})
	require.NoError(t, err)
	b, err := agentBillingSnapshot(absent, svc, nil, &User{ID: 99}, nil, nil)
	require.NoError(t, err)
	require.Nil(t, b)
}

func TestAgentCustomerLegacyExcludedCommission(t *testing.T) {
	ctx := context.Background()
	repo := newAgentMemoryRepo()
	svc := NewAgentCommissionService(repo, &agentFakeSettings{enabled: true})
	_, err := repo.CreateBinding(ctx, &AgentBinding{AgentID: 1, CustomerUserID: 20, SaleRateBp: 4000, BaseRateBp: 3000, Source: "register"})
	require.NoError(t, err)
	legacy, err := repo.GetBindingByCustomer(ctx, 20)
	require.NoError(t, err)
	params := func(id string) *postUsageBillingParams {
		return &postUsageBillingParams{User: &User{ID: 20}, Cost: &CostBreakdown{TotalCost: 100, ActualCost: 70}, DeductionKey: id, AgentLegacyCommissionLookup: true}
	}
	writeAgentCommission(ctx, svc, params("legacy-media"))
	require.Len(t, repo.events, 1)
	repo.bindings[legacy.ID].CustomerRateManaged = true
	writeAgentCommission(ctx, svc, params("managed-media"))
	require.Len(t, repo.events, 1)
	p := params("captured-legacy-media")
	p.AgentBindingSnapshot = legacy
	writeAgentCommission(ctx, svc, p)
	require.Len(t, repo.events, 2, "captured unmanaged snapshot survives activation")
	p = params("resolved-nil-token")
	p.AgentLegacyCommissionLookup = false
	writeAgentCommission(ctx, svc, p)
	require.Len(t, repo.events, 2, "eligible-token nil snapshot never looks up later binding")
}

func TestAgentCustomerRefreshPerTurn(t *testing.T) {
	ctx := context.Background()
	repo := newAgentMemoryRepo()
	agents := NewAgentCommissionService(repo, &agentFakeSettings{enabled: true})
	b, err := repo.CreateBinding(ctx, &AgentBinding{AgentID: 1, CustomerUserID: 20, SaleRateBp: 4000, BaseRateBp: 3000, Source: "register", CustomerRateManaged: true})
	require.NoError(t, err)
	svc := &OpenAIGatewayService{agentCommission: agents}
	first, err := svc.PrepareAgentBillingContext(ctx, 20)
	require.NoError(t, err)
	repo.bindings[b.ID].SaleRateBp = 5000
	next, err := svc.RefreshAgentBillingContext(WithAgentTokenBillingExcluded(first), 20)
	require.NoError(t, err)
	require.Equal(t, 0.4, AgentTokenRateFromContext(first, 20, 0.8))
	require.Equal(t, 0.5, AgentTokenRateFromContext(next, 20, 0.8))
	oldBilling, err := agentBillingSnapshot(CopyAgentBillingSnapshotContext(first, ctx), agents, nil, &User{ID: 20}, nil, nil)
	require.NoError(t, err)
	require.Equal(t, 4000, oldBilling.SaleRateBp)
}

func TestAgentCustomerStandardGroupDoesNotApplySubscriptionPeak(t *testing.T) {
	repo := newAgentMemoryRepo()
	svc := NewAgentCommissionService(repo, &agentFakeSettings{enabled: true})
	b := &AgentBinding{ID: 1, AgentID: 1, CustomerUserID: 20, Source: "register", SaleRateBp: 4000, BaseRateBp: 3000, CustomerRateManaged: true}
	key := &APIKey{Group: &Group{PeakRateEnabled: true, PeakStart: "00:00", PeakEnd: "23:59", PeakRateMultiplier: 2}}
	cost := &CostBreakdown{TotalCost: 100, ActualCost: 180, BillingMode: "token"}
	rate, ok := applyAgentCustomerTokenRate(b, key, cost, time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), false)
	require.True(t, ok)
	require.Equal(t, 0.4, rate)
	require.Equal(t, 40.0, cost.ActualCost)
	writeAgentCommission(context.Background(), svc, &postUsageBillingParams{User: &User{ID: 20}, Cost: cost, AgentBindingSnapshot: b, AgentRateApplied: true, DeductionKey: "peak"})
	ev := repo.events[1]
	require.Equal(t, 100.0, ev.ListAmount)
	require.Equal(t, 30.0, ev.BaseAmount)
	require.Equal(t, 10.0, ev.Commission)
	require.Equal(t, 4000, ev.SaleRateBp)
}

// Commission uses the effective charged reference rather than raw upstream
// accounting cost. This tests the split in isolation, not peak eligibility.
func TestAgentCustomerCommissionEffectiveReference(t *testing.T) {
	repo := newAgentMemoryRepo()
	svc := NewAgentCommissionService(repo, &agentFakeSettings{enabled: true})
	b := &AgentBinding{ID: 1, AgentID: 1, CustomerUserID: 20, Source: "register", SaleRateBp: 4000, BaseRateBp: 3000, CustomerRateManaged: true}
	writeAgentCommission(context.Background(), svc, &postUsageBillingParams{User: &User{ID: 20}, Cost: &CostBreakdown{TotalCost: 100, ActualCost: 80}, AgentBindingSnapshot: b, AgentRateApplied: true, DeductionKey: "effective-reference"})
	ev := repo.events[1]
	require.Equal(t, 200.0, ev.ListAmount)
	require.Equal(t, 60.0, ev.BaseAmount)
	require.Equal(t, 20.0, ev.Commission)
	require.Equal(t, 4000, ev.SaleRateBp)
}
