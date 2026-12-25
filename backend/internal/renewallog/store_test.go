package renewallog

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// Run only against the disposable database created by the isolated application harness.
func TestStoreDurableLifecycle(t *testing.T) {
	dsn := os.Getenv("RENEWAL_TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("isolated database not supplied")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	store := NewStore(db)
	first, second := uuid.NewString(), uuid.NewString()
	defer db.ExecContext(ctx, `DELETE FROM oauth_renewal_cycles WHERE id IN ($1,$2)`, first, second)
	require.NoError(t, store.Start(ctx, first, "test-worker-a", time.Now().Add(time.Minute)))
	require.NoError(t, store.Start(ctx, second, "test-worker-b", time.Now().Add(-time.Minute)))
	now := time.Now().UTC()
	old := now.Add(-time.Hour)
	renewed := now.Add(8 * time.Hour)
	entry := Entry{CycleID: first, AccountID: 777001, AccountName: "test-account", Platform: "anthropic", Status: "running", StartedAt: now, OldExpiresAt: &old}
	require.NoError(t, store.Put(ctx, entry))
	entry.Status = "success"
	entry.NewExpiresAt = &renewed
	entry.FinishedAt = &now
	require.NoError(t, store.Put(ctx, entry))
	require.NoError(t, store.Put(ctx, entry))
	entry.CycleID = second
	entry.Status = "running"
	entry.FinishedAt = nil
	entry.NewExpiresAt = nil
	require.NoError(t, store.Put(ctx, entry))
	require.NoError(t, store.Finish(ctx, first, "completed", ""))
	page, err := store.Entries(ctx, Filter{Page: 1, Size: 10, AccountID: 777001})
	require.NoError(t, err)
	require.EqualValues(t, 2, page.Total)
	only, err := store.Entries(ctx, Filter{Page: 1, Size: 10, CycleID: second, Status: "interrupted"})
	require.NoError(t, err)
	require.EqualValues(t, 1, only.Total)
	require.Contains(t, string(only.Items[0]), `"status": "interrupted"`)
	page, err = store.Cycles(ctx, Filter{Page: 1, Size: 100})
	require.NoError(t, err)
	found := false
	for _, raw := range page.Items {
		var c struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Counts struct {
				Checked int `json:"checked"`
				Success int `json:"success"`
			} `json:"counts"`
		}
		require.NoError(t, json.Unmarshal(raw, &c))
		if c.ID == first {
			found = true
			require.Equal(t, "completed", c.Status)
			require.Equal(t, 1, c.Counts.Checked)
			require.Equal(t, 1, c.Counts.Success)
		}
	}
	require.True(t, found)
	_, err = db.ExecContext(ctx, `UPDATE oauth_renewal_cycles SET started_at=now()-interval '91 days',deadline_at=now()-interval '91 days' WHERE id=$1`, second)
	require.NoError(t, err)
	require.NoError(t, store.Prune(ctx))
	page, err = store.Entries(ctx, Filter{Page: 1, Size: 10, AccountID: 777001})
	require.NoError(t, err)
	require.EqualValues(t, 1, page.Total)
	raw, err := store.Summary(ctx)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"total_accounts"`)
}
