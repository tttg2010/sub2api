package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type failedSettlementRepo struct{ AgentCommissionRepository }
type failedEventMark struct{ AgentSettlementRepository }

func (r failedEventMark) MarkEventsPosted(context.Context, int64, []int64) error {
	return errors.New("injected event marker failure")
}
func (r failedSettlementRepo) WithSettlement(ctx context.Context, day time.Time, fn func(AgentSettlementRepository) error) error {
	return r.AgentCommissionRepository.WithSettlement(ctx, day, func(tx AgentSettlementRepository) error { return fn(failedEventMark{tx}) })
}

func TestAgentSettlementAtomicRetryAndConcurrentWorkers(t *testing.T) {
	ctx := context.Background()
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	repo := newAgentMemoryRepo()
	repo.events[1] = &CommissionEvent{ID: 1, AgentID: 7, SourceKind: "usage", ServiceDay: day, Currency: "USD", Eligibility: CommissionEligibilityEligible, ChargedAmount: 10, BaseAmount: 8, Commission: 2}
	settings := &agentFakeSettings{enabled: true}
	failing := NewAgentCommissionService(failedSettlementRepo{repo}, settings)
	n, err := failing.Settle(ctx, day)
	require.ErrorContains(t, err, "injected event marker failure")
	require.Zero(t, n)
	require.Empty(t, repo.statements)
	require.Empty(t, repo.walletEntries)
	require.Empty(t, repo.wallets)
	require.Nil(t, repo.events[1].PostedStatementID)

	var wg sync.WaitGroup
	errs := make(chan error, 12)
	posted := make(chan int, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Separate service instances share only the repository, as workers do.
			n, err := NewAgentCommissionService(repo, settings).Settle(ctx, day)
			errs <- err
			posted <- n
		}()
	}
	wg.Wait()
	close(errs)
	close(posted)
	for err := range errs {
		require.NoError(t, err)
	}
	total := 0
	for n := range posted {
		total += n
	}
	require.Equal(t, 1, total)
	require.Len(t, repo.statements, 1)
	require.Len(t, repo.walletEntries, 1)
	require.Equal(t, 2.0, repo.wallets[walletKey(7, "USD")].Available)
	require.NotNil(t, repo.events[1].PostedStatementID)
	// A late event creates one additional revision, not a duplicate first credit.
	repo.events[2] = &CommissionEvent{ID: 2, AgentID: 7, SourceKind: "usage", ServiceDay: day, Currency: "USD", Eligibility: CommissionEligibilityEligible, ChargedAmount: 5, BaseAmount: 4, Commission: 1}
	n, err = NewAgentCommissionService(repo, settings).Settle(ctx, day)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, 3.0, repo.wallets[walletKey(7, "USD")].Available)
	require.Len(t, repo.statements, 2)
}
