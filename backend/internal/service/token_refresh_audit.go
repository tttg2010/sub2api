package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/renewallog"
	"github.com/google/uuid"
)

type renewalAuditStore interface {
	Start(context.Context, string, string, time.Time) error
	Put(context.Context, renewallog.Entry) error
	Finish(context.Context, string, string, string) error
	Prune(context.Context) error
}
type renewalCycleKey struct{}
type renewalAttemptKey struct{}
type renewalCycleAudit struct {
	id     string
	broken atomic.Bool
}
type renewalAttemptAudit struct{ newExpiry *time.Time }

func (s *TokenRefreshService) beginRenewalAudit(ctx context.Context) (context.Context, *renewalCycleAudit) {
	if s.renewalAudit == nil {
		return ctx, nil
	}
	cycle := &renewalCycleAudit{id: uuid.NewString()}
	host, _ := os.Hostname()
	deadline := time.Now().Add(s.cycleTimeout() + 30*time.Second)
	if err := s.renewalAudit.Start(ctx, cycle.id, fmt.Sprintf("%s/%d", host, os.Getpid()), deadline); err != nil {
		slog.Error("token_refresh.audit_start_failed")
		return ctx, nil
	}
	return context.WithValue(ctx, renewalCycleKey{}, cycle), cycle
}

func (s *TokenRefreshService) finishRenewalAudit(cycle *renewalCycleAudit, status, reason string) {
	if cycle == nil {
		return
	}
	if cycle.broken.Load() {
		status = "incomplete"
		reason = "audit_write_failed"
	}
	if err := s.renewalAudit.Finish(context.Background(), cycle.id, status, reason); err != nil {
		slog.Error("token_refresh.audit_finish_failed", "cycle_id", cycle.id)
	}
	if err := s.renewalAudit.Prune(context.Background()); err != nil {
		slog.Warn("token_refresh.audit_retention_failed")
	}
}

func (s *TokenRefreshService) putRenewalAudit(ctx context.Context, e renewallog.Entry) {
	cycle, _ := ctx.Value(renewalCycleKey{}).(*renewalCycleAudit)
	if cycle == nil || cycle.broken.Load() {
		return
	}
	e.CycleID = cycle.id
	if err := s.renewalAudit.Put(context.Background(), e); err != nil {
		cycle.broken.Store(true)
		slog.Error("token_refresh.audit_write_failed", "cycle_id", cycle.id)
	}
}

func renewalAuditEntry(a *Account, status, reason string) renewallog.Entry {
	now := time.Now().UTC()
	return renewallog.Entry{AccountID: a.ID, AccountName: a.Name, Platform: a.Platform, Status: status,
		StartedAt: now, FinishedAt: &now, OldExpiresAt: a.GetCredentialAsTime("expires_at"), Reason: reason}
}

func (s *TokenRefreshService) auditRenewalSkipped(ctx context.Context, a *Account, status, reason string) {
	s.putRenewalAudit(ctx, renewalAuditEntry(a, status, reason))
}

// Store only known reason codes. Never persist upstream bodies, URLs, credentials,
// request headers, or arbitrary error text in this administrator-visible journal.
func renewalFailureReason(err error) string {
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	// Internal refresh wrappers deliberately hide the upstream error in Error().
	// Inspect their causes for known classifications, but never return their text.
	var messages strings.Builder
	for cause, depth := err, 0; cause != nil && depth < 16; cause, depth = errors.Unwrap(cause), depth+1 {
		messages.WriteString(strings.ToLower(cause.Error()))
		messages.WriteByte('\n')
	}
	message := messages.String()
	for _, code := range []string{"account_on_hold", "invalid_grant", "invalid_client", "invalid_scope", "token_revoked", "refresh_token_reused", "rate_limit"} {
		if strings.Contains(message, code) {
			return code
		}
	}
	if strings.Contains(message, "429") {
		return "rate_limit"
	}
	if strings.Contains(message, "timeout") || strings.Contains(message, "deadline") {
		return "timeout"
	}
	if strings.Contains(message, "connection") || strings.Contains(message, "dial tcp") {
		return "network_error"
	}
	return "refresh_failed"
}

func (s *TokenRefreshService) auditedRenewal(ctx context.Context, a *Account, state *tokenRefreshProviderState, window time.Duration) error {
	cycle, _ := ctx.Value(renewalCycleKey{}).(*renewalCycleAudit)
	if cycle == nil {
		return s.refreshWithRetryWithRateGate(ctx, a, state.registration.refresher, state.registration.executor, window, state)
	}
	entry := renewalAuditEntry(a, "running", "")
	entry.FinishedAt = nil
	s.putRenewalAudit(ctx, entry)
	observation := &renewalAttemptAudit{}
	attemptCtx := context.WithValue(ctx, renewalAttemptKey{}, observation)
	err := s.refreshWithRetryWithRateGate(attemptCtx, a, state.registration.refresher, state.registration.executor, window, state)
	ended := time.Now().UTC()
	entry.FinishedAt = &ended
	entry.NewExpiresAt = observation.newExpiry
	switch {
	case err == nil:
		entry.Status = "success"
	case errors.Is(err, errRefreshSkipped):
		entry.Status = "skipped"
		entry.Reason = "state_changed_or_locked"
	case ctx.Err() != nil:
		entry.Status = "interrupted"
		entry.Reason = renewalFailureReason(ctx.Err())
	default:
		entry.Status = "failed"
		entry.Reason = renewalFailureReason(err)
	}
	s.putRenewalAudit(ctx, entry)
	return err
}

func observeRenewalCredentials(ctx context.Context, a *Account) {
	if observation, ok := ctx.Value(renewalAttemptKey{}).(*renewalAttemptAudit); ok && a != nil {
		observation.newExpiry = a.GetCredentialAsTime("expires_at")
	}
}
