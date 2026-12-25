package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// GetAccessTokenForInspection renews expiring credentials through the same
// local/distributed lock and durable save used by gateway requests. Unlike the
// gateway's compatibility fallback, an inspection must not send an expired
// token after a failed renewal and misreport that as a new upstream rejection.
func (p *ClaudeTokenProvider) GetAccessTokenForInspection(ctx context.Context, account *Account) (string, error) {
	if account == nil || account.Platform != PlatformAnthropic || !account.IsOAuth() {
		return "", errors.New("not an anthropic OAuth account")
	}
	expires := account.GetCredentialAsTime("expires_at")
	if expires != nil && time.Until(*expires) > claudeTokenRefreshSkew {
		return claudeInspectionToken(account)
	}
	// Access-only imports may have no expiry metadata. Preserve their existing
	// probe behavior; a known expired credential must never use this fallback.
	if expires == nil && strings.TrimSpace(account.GetCredential("refresh_token")) == "" {
		return claudeInspectionToken(account)
	}
	if p == nil || p.refreshAPI == nil || p.executor == nil {
		return "", errors.New("Claude OAuth renewal is not configured")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		result, err := p.refreshAPI.RefreshIfNeeded(ctx, account, p.executor, claudeTokenRefreshSkew)
		if err != nil {
			return "", fmt.Errorf("Claude OAuth renewal failed: %w", err)
		}
		if result == nil {
			return "", errors.New("Claude OAuth renewal returned no account")
		}
		if !result.LockHeld {
			if result.Refreshed && p.tokenCache != nil {
				cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultRefreshPostPersistCleanupTimeout)
				cacheErr := p.tokenCache.DeleteAccessToken(cleanupCtx, ClaudeTokenCacheKey(account))
				cancel()
				if cacheErr != nil {
					slog.Warn("claude_inspection_token_cache_delete_failed", "account_id", account.ID, "error", cacheErr)
				}
			}
			return claudeInspectionToken(result.Account)
		}
		if time.Now().After(deadline) {
			return "", errors.New("Claude OAuth renewal is in progress; retry shortly")
		}
		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}
	}
}

func claudeInspectionToken(account *Account) (string, error) {
	if account == nil {
		return "", errors.New("Claude OAuth account is unavailable")
	}
	if expires := account.GetCredentialAsTime("expires_at"); expires != nil && !expires.After(time.Now()) {
		return "", errors.New("Claude OAuth access token is expired and was not renewed")
	}
	token := account.GetCredential("access_token")
	if strings.TrimSpace(token) == "" {
		return "", errors.New("no access token available")
	}
	return token, nil
}
