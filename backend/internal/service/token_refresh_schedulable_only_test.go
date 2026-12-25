//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestTokenRefreshSchedulableOnlySkipsIsolatedAccounts(t *testing.T) {
	_, _, executor, account := newInspectionFixture()
	account.Schedulable = false
	s := &TokenRefreshService{cfg: &config.TokenRefreshConfig{SchedulableOnly: true}}
	states := map[string]*tokenRefreshProviderState{PlatformAnthropic: {service: s, registration: tokenRefreshRegistration{platform: PlatformAnthropic, refresher: executor, executor: executor}}}
	stats := s.processCandidatePage(context.Background(), []Account{*account}, states, time.Hour)
	require.Equal(t, 1, stats.skipped)
	require.Zero(t, stats.needsRefresh)
	require.Zero(t, executor.calls.Load())
}

func TestTokenRefreshSchedulableOnlyRechecksAfterDatabaseReread(t *testing.T) {
	p, repo, executor, account := newInspectionFixture()
	repo.account.Schedulable = false
	wrapped := &rateLimitedOAuthRefreshExecutor{OAuthRefreshExecutor: executor, schedulableOnly: true}
	result, err := p.refreshAPI.RefreshIfNeeded(context.Background(), account, wrapped, time.Hour)
	require.NoError(t, err)
	require.False(t, result.Refreshed)
	require.Zero(t, executor.calls.Load())
	require.False(t, result.Account.Schedulable)
}
