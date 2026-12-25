//go:build unit

package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type inspectionAccountRepo struct {
	AccountRepository
	mu      sync.Mutex
	account *Account
	saveErr error
}

func (r *inspectionAccountRepo) GetByID(context.Context, int64) (*Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return snapshotOAuthRefreshAccount(r.account), nil
}

func (r *inspectionAccountRepo) UpdateCredentials(_ context.Context, _ int64, credentials map[string]any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.saveErr != nil {
		return r.saveErr
	}
	r.account.Credentials = shallowCopyMap(credentials)
	return nil
}

type inspectionExecutor struct {
	ClaudeTokenRefresher
	calls atomic.Int32
	err   error
}

func (e *inspectionExecutor) Refresh(_ context.Context, account *Account) (map[string]any, error) {
	e.calls.Add(1)
	if e.err != nil {
		return nil, e.err
	}
	credentials := shallowCopyMap(account.Credentials)
	credentials["access_token"] = "renewed-access"
	credentials["refresh_token"] = "rotated-refresh"
	credentials["expires_at"] = strconv.FormatInt(time.Now().Add(8*time.Hour).Unix(), 10)
	return credentials, nil
}

func newInspectionFixture() (*ClaudeTokenProvider, *inspectionAccountRepo, *inspectionExecutor, *Account) {
	account := &Account{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, Credentials: map[string]any{
		"access_token": "expired-access", "refresh_token": "original-refresh", "expires_at": strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10),
	}}
	repo := &inspectionAccountRepo{account: snapshotOAuthRefreshAccount(account)}
	cache := newClaudeTokenCacheStub()
	_ = cache.SetAccessToken(context.Background(), ClaudeTokenCacheKey(account), "expired-access", time.Minute)
	executor := &inspectionExecutor{}
	provider := NewClaudeTokenProvider(repo, cache, nil)
	provider.SetRefreshAPI(NewOAuthRefreshAPI(repo, cache), executor)
	return provider, repo, executor, account
}

func TestClaudeInspectionRenewsExpiredTokenAndPersists(t *testing.T) {
	p, repo, executor, account := newInspectionFixture()
	token, err := p.GetAccessTokenForInspection(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "renewed-access", token)
	require.EqualValues(t, 1, executor.calls.Load())
	stored, err := repo.GetByID(context.Background(), account.ID)
	require.NoError(t, err)
	require.Equal(t, "rotated-refresh", stored.GetCredential("refresh_token"))
	require.Equal(t, "expired-access", account.GetCredential("access_token"), "do not mutate the caller's snapshot")
	cached, err := p.tokenCache.GetAccessToken(context.Background(), ClaudeTokenCacheKey(account))
	require.NoError(t, err)
	require.Empty(t, cached, "remove stale gateway cache after durable rotation")
}

func TestClaudeInspectionConcurrentRequestsRotateOnlyOnce(t *testing.T) {
	p, _, executor, account := newInspectionFixture()
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			token, err := p.GetAccessTokenForInspection(context.Background(), account)
			if err == nil && token != "renewed-access" {
				err = errors.New("stale token returned")
			}
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	for err := range results {
		require.NoError(t, err)
	}
	require.EqualValues(t, 1, executor.calls.Load())
}

func TestClaudeInspectionErrorsDoNotUseExpiredFallback(t *testing.T) {
	for _, failure := range []string{"upstream", "persistence", "inactive", "lock_held"} {
		t.Run(failure, func(t *testing.T) {
			p, repo, executor, account := newInspectionFixture()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
			defer cancel()
			switch failure {
			case "upstream":
				executor.err = errors.New("invalid_grant")
			case "persistence":
				repo.saveErr = errors.New("database unavailable")
			case "inactive":
				repo.account.Status = "inactive"
			case "lock_held":
				p.tokenCache.(*claudeTokenCacheStub).lockAcquired = false
			}
			token, err := p.GetAccessTokenForInspection(ctx, account)
			require.Error(t, err)
			require.Empty(t, token)
		})
	}
}

func TestClaudeInspectionValidAndAccessOnlySetupTokensDoNotRefresh(t *testing.T) {
	p, _, executor, account := newInspectionFixture()
	account.Credentials["expires_at"] = strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	token, err := p.GetAccessTokenForInspection(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "expired-access", token)
	account.Type = AccountTypeSetupToken
	delete(account.Credentials, "expires_at")
	delete(account.Credentials, "refresh_token")
	token, err = p.GetAccessTokenForInspection(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "expired-access", token)
	require.Zero(t, executor.calls.Load())
}

func TestClaudeInspectionUsageUsesRenewedTokenAndPreservesRestrictedRead(t *testing.T) {
	for _, restricted := range []bool{false, true} {
		p, _, executor, account := newInspectionFixture()
		fetcher := &stubClaudeUsageFetcher{}
		s := &AccountUsageService{claudeTokenProvider: p, usageFetcher: fetcher}
		ctx := context.Background()
		if restricted {
			ctx = adminaccess.WithPrincipal(ctx, &adminaccess.Principal{})
		}
		_, err := s.fetchOAuthUsageRaw(ctx, account)
		require.NoError(t, err)
		if restricted {
			require.Zero(t, executor.calls.Load())
			require.Equal(t, "expired-access", fetcher.lastOpts.AccessToken)
		} else {
			require.EqualValues(t, 1, executor.calls.Load())
			require.Equal(t, "renewed-access", fetcher.lastOpts.AccessToken)
		}
	}
}

func TestClaudeInspectionUsageAndManualTestStopOnRenewalFailure(t *testing.T) {
	p, _, executor, account := newInspectionFixture()
	executor.err = errors.New("invalid_grant")
	fetcher := &stubClaudeUsageFetcher{}
	usage := &AccountUsageService{claudeTokenProvider: p, usageFetcher: fetcher}
	_, err := usage.fetchOAuthUsageRaw(context.Background(), account)
	require.ErrorContains(t, err, "renewal failed")
	require.Nil(t, fetcher.lastOpts)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/test", nil)
	tester := &AccountTestService{claudeTokenProvider: p}
	err = tester.testClaudeAccountConnection(c, account, "claude-sonnet-5-6")
	require.Error(t, err)
	require.Contains(t, recorder.Body.String(), "renewal failed")
	// A nil HTTPUpstream would panic if the stale-token test request was sent.
}
