//go:build unit

package service

import (
	"context"
	"fmt"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestAgentCustomerGatewayActualCharging(t *testing.T) {
	for _, gateway := range []string{"generic", "openai"} {
		t.Run(gateway, func(t *testing.T) {
			ctx := context.Background()
			repo := newAgentMemoryRepo()
			agents := NewAgentCommissionService(repo, &agentFakeSettings{enabled: true, baseBp: 3000})
			a, err := repo.CreateAgent(ctx, &Agent{UserID: 10, Status: "active", AllowMinRateBp: 3000, AllowMaxRateBp: 6000})
			require.NoError(t, err)
			_, err = repo.CreateBinding(ctx, &AgentBinding{AgentID: a.ID, CustomerUserID: 20, SaleRateBp: 4000, BaseRateBp: 3000, Source: "register"})
			require.NoError(t, err)
			logs := &openAIRecordUsageLogRepoStub{inserted: true}
			billing := &openAIRecordUsageBillingRepoStub{}
			groupID := int64(5)
			key := &APIKey{ID: 3, GroupID: &groupID, Group: &Group{ID: groupID, RateMultiplier: 0.8}}
			user := &User{ID: 20}
			account := &Account{ID: 4, Type: AccountTypeAPIKey}
			var record func(context.Context, string) error
			if gateway == "generic" {
				svc := newGatewayRecordUsageServiceWithBillingRepoForTest(logs, billing, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{})
				svc.agentCommission = agents
				record = func(ctx context.Context, id string) error {
					return svc.RecordUsage(ctx, &RecordUsageInput{Result: &ForwardResult{RequestID: id, Model: "claude-sonnet-4-5", Usage: ClaudeUsage{InputTokens: 1000, OutputTokens: 100}}, APIKey: key, User: user, Account: account, PricingAt: time.Now()})
				}
			} else {
				svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, billing, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
				svc.agentCommission = agents
				record = func(ctx context.Context, id string) error {
					return svc.RecordUsage(ctx, &OpenAIRecordUsageInput{Result: &OpenAIForwardResult{RequestID: id, Model: "gpt-5.1", Usage: OpenAIUsage{InputTokens: 1000, OutputTokens: 100}}, APIKey: key, User: user, Account: account, PricingAt: time.Now()})
				}
			}
			require.NoError(t, record(ctx, "legacy"))
			require.InDelta(t, 0.8, logs.lastLog.RateMultiplier, 1e-12)
			for i, rate := range []int{4000, 5000} {
				expected := 4000
				if i > 0 {
					expected = 4000
				}
				_, err := agents.UpdateCustomerRate(ctx, UpdateAgentCustomerRateInput{ActorUserID: 10, CustomerUserID: 20, SaleRateBp: rate, ExpectedSaleRateBp: expected})
				require.NoError(t, err)
				require.NoError(t, record(ctx, fmt.Sprintf("updated-%d", i)))
				require.InDelta(t, float64(rate)/10000, logs.lastLog.RateMultiplier, 1e-12)
				require.InDelta(t, QuantizeUsageBillingAmount(logs.lastLog.TotalCost*float64(rate)/10000), billing.lastCmd.BalanceCost, 1e-8)
				require.Equal(t, billing.lastCmd.BalanceCost, logs.lastLog.ActualCost)
				ev := repo.events[int64(i+2)]
				require.NotNil(t, ev)
				require.Equal(t, rate, ev.SaleRateBp)
				require.InDelta(t, ev.ChargedAmount-ev.BaseAmount, ev.Commission, 1e-8)
			}
			require.Equal(t, 4000, repo.events[2].SaleRateBp, "historical event immutable")
		})
	}
}
