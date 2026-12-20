package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"modernc.org/sqlite"
)

// Production AdjustBalance uses PostgreSQL's NOW(). Give only the test
// driver the equivalent clock so the real UPDATE can run under SQLite.
var gateTestClock = sync.OnceValue(func() error {
	return sqlite.RegisterScalarFunction("now", 0, func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error) {
		return time.Now().UTC().Format(time.RFC3339Nano), nil
	})
})

// The scanner relies on the admin_balance record being visible as soon as
// the user's balance changes. Exercise the real repositories, not stubs.
func TestGateUSDTAdminAdjustmentRequiresLedger(t *testing.T) {
	require.NoError(t, gateTestClock())
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:gate_admin_adjustment?mode=memory&cache=shared")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec("PRAGMA foreign_keys = ON")
	require.NoError(t, err)
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(entsql.OpenDB(dialect.SQLite, db))))
	t.Cleanup(func() { _ = client.Close() })
	u, err := client.User.Create().SetEmail("test@example.invalid").SetPasswordHash("fixture").SetBalance(10).Save(ctx)
	require.NoError(t, err)
	admin := service.NewAdminService(nil, NewUserRepository(client, db), nil, nil, nil, nil, NewRedeemCodeRepository(client),
		nil, nil, nil, nil, nil, nil, client, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	_, err = db.Exec(`CREATE TRIGGER reject_adjustment BEFORE INSERT ON redeem_codes
		BEGIN SELECT RAISE(ABORT,'fixture: ledger unavailable'); END`)
	require.NoError(t, err)
	_, err = admin.UpdateUserBalance(ctx, u.ID, 5, "add", "fixture")
	require.ErrorContains(t, err, "ledger unavailable")
	unchanged, err := client.User.Get(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, 10.0, unchanged.Balance)
	_, err = db.Exec(`DROP TRIGGER reject_adjustment`)
	require.NoError(t, err)
	updated, err := admin.UpdateUserBalance(ctx, u.ID, 5, "add", "fixture")
	require.NoError(t, err)
	require.Equal(t, 15.0, updated.Balance)
	entry, err := client.RedeemCode.Query().Only(ctx)
	require.NoError(t, err)
	require.Equal(t, service.AdjustmentTypeAdminBalance, entry.Type)
	require.Equal(t, 5.0, entry.Value)
	require.Equal(t, u.ID, *entry.UsedBy)
}
