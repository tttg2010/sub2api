//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/renewallog"
	"github.com/stretchr/testify/require"
	"strings"
	"sync"
	"testing"
	"time"
)

type renewalAuditFake struct {
	mu      sync.Mutex
	entries []renewallog.Entry
	cycles  []string
	status  string
	fail    bool
}

func (f *renewalAuditFake) Start(_ context.Context, id, _ string, _ time.Time) error {
	f.cycles = append(f.cycles, id)
	return nil
}
func (f *renewalAuditFake) Put(_ context.Context, e renewallog.Entry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("database unavailable")
	}
	f.entries = append(f.entries, e)
	return nil
}
func (f *renewalAuditFake) Finish(_ context.Context, _, status, _ string) error {
	f.status = status
	return nil
}
func (f *renewalAuditFake) Prune(context.Context) error { return nil }

func TestTokenRefreshAuditRecordsSuccessExpiryAndSkippedIsolation(t *testing.T) {
	_, _, executor, account := newInspectionFixture()
	isolated := snapshotOAuthRefreshAccount(account)
	isolated.ID = 2
	isolated.Schedulable = false
	notDue := snapshotOAuthRefreshAccount(account)
	notDue.ID = 3
	notDue.Credentials["expires_at"] = time.Now().Add(8 * time.Hour).Unix()
	repo := &tokenRefreshCandidateRepo{accounts: []Account{*account, *isolated, *notDue}}
	audit := &renewalAuditFake{}
	svc := &TokenRefreshService{accountRepo: repo, candidatePager: repo, renewalAudit: audit, cfg: &config.TokenRefreshConfig{SchedulableOnly: true, RefreshBeforeExpiryHours: 1, MaxRetries: 1, ProviderQPS: 100},
		refreshPolicy: DefaultBackgroundRefreshPolicy(), registrations: []tokenRefreshRegistration{{platform: PlatformAnthropic, refresher: executor, executor: executor}}}
	svc.processRefresh()
	require.Equal(t, "completed", audit.status)
	require.Len(t, audit.entries, 4)
	byID := map[int64]renewallog.Entry{}
	for _, e := range audit.entries {
		byID[e.AccountID] = e
	}
	require.Equal(t, "success", byID[1].Status)
	require.NotNil(t, byID[1].NewExpiresAt)
	require.True(t, byID[1].NewExpiresAt.After(*byID[1].OldExpiresAt))
	require.Equal(t, "skipped", byID[2].Status)
	require.Equal(t, "not_due", byID[3].Status)
	require.EqualValues(t, 1, executor.calls.Load())
	encoded, err := json.Marshal(audit.entries)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "refresh_token")
	require.NotContains(t, string(encoded), "renewed-access")
	svc.processRefresh()
	require.NotEqual(t, audit.cycles[0], audit.cycles[1], "separate rounds/workers must never merge")
}

func TestTokenRefreshAuditFailureIsSanitizedAndLoggingFailureDoesNotBlock(t *testing.T) {
	for _, loggingFails := range []bool{false, true} {
		t.Run(map[bool]string{false: "provider failure", true: "audit unavailable"}[loggingFails], func(t *testing.T) {
			repo := &tokenRefreshCandidateRepo{accounts: []Account{{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, Credentials: map[string]any{"refresh_token": "never-record-this"}}}}
			executor := &tokenRefreshTestRefresher{err: errors.New("invalid_grant account_on_hold secret=never-record-this")}
			audit := &renewalAuditFake{fail: loggingFails}
			svc := &TokenRefreshService{accountRepo: repo, candidatePager: repo, renewalAudit: audit, cfg: &config.TokenRefreshConfig{RefreshBeforeExpiryHours: 1, MaxRetries: 1}, registrations: []tokenRefreshRegistration{{platform: PlatformAnthropic, refresher: executor}}}
			svc.processRefresh()
			require.Equal(t, 1, repo.setErrorCalls)
			if loggingFails {
				require.Equal(t, "incomplete", audit.status)
			} else {
				require.Equal(t, "completed", audit.status)
				last := audit.entries[len(audit.entries)-1]
				require.Equal(t, "failed", last.Status)
				require.Equal(t, "account_on_hold", last.Reason)
				encoded, _ := json.Marshal(audit.entries)
				require.False(t, strings.Contains(string(encoded), "never-record-this"))
			}
		})
	}
}

func TestTokenRefreshAuditEmptyAndCanceledCycles(t *testing.T) {
	audit := &renewalAuditFake{}
	repo := &tokenRefreshCandidateRepo{}
	svc := &TokenRefreshService{accountRepo: repo, candidatePager: repo, renewalAudit: audit, cfg: &config.TokenRefreshConfig{}, registrations: []tokenRefreshRegistration{{platform: PlatformAnthropic, refresher: &tokenRefreshTestRefresher{}}}}
	svc.processRefresh()
	require.Equal(t, "completed", audit.status)
	require.Empty(t, audit.entries)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	svc.processRefreshContext(ctx)
	require.Equal(t, "interrupted", audit.status)
}
