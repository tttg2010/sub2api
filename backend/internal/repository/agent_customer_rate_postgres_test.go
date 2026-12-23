//go:build agent_rate_integration && !integration

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// This focused suite deliberately avoids the Docker TestMain. It only accepts
// an explicitly supplied LOCAL disposable database and uses a fresh schema.
func agentRateTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("AGENT_RATE_TEST_DSN")
	if dsn == "" {
		t.Skip("set AGENT_RATE_TEST_DSN to an isolated local PostgreSQL database")
	}
	if !strings.Contains(dsn, "host=127.0.0.1") || !strings.Contains(dsn, "dbname=agent_customer_rates_test") {
		t.Fatal("requires local disposable agent_customer_rates_test database")
	}
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	schema := fmt.Sprintf("agent_rate_%d", time.Now().UnixNano())
	_, err = admin.Exec(`CREATE SCHEMA ` + schema)
	require.NoError(t, err)
	// schema is a generated literal validated by construction; no user input.
	t.Cleanup(func() { _, _ = admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`) })
	db, err := sql.Open("postgres", dsn+" search_path="+schema)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`CREATE TABLE users(id BIGINT PRIMARY KEY,email TEXT); CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT,updated_at TIMESTAMPTZ DEFAULT NOW()); INSERT INTO users VALUES (10,'agent@test'),(20,'customer@test'),(30,'other@test'),(40,'othercustomer@test');`)
	require.NoError(t, err)
	for _, name := range []string{"254_agent_commission_system.sql", "258_agent_customer_rate_audit.sql"} {
		content, err := os.ReadFile("../../migrations/" + name)
		require.NoError(t, err)
		_, err = db.Exec(string(content))
		require.NoError(t, err, name)
	}
	_, err = db.Exec(`INSERT INTO settings(key,value) VALUES ('agent_commission_enabled','true'),('agent_default_base_rate_bp','3000');`)
	require.NoError(t, err)
	return db
}

func TestAgentCustomerRatePostgres(t *testing.T) {
	db := agentRateTestDB(t)
	ctx := context.Background()
	repo := &agentCommissionRepository{db: db}
	a, err := repo.CreateAgent(ctx, &service.Agent{UserID: 10, Name: "a", Status: "active", ContractVersion: "v1", AllowMinRateBp: 2000, AllowMaxRateBp: 6000, DefaultSaleRateBp: 4000})
	require.NoError(t, err)
	other, err := repo.CreateAgent(ctx, &service.Agent{UserID: 30, Name: "other", Status: "active", ContractVersion: "v1", AllowMinRateBp: 3000, AllowMaxRateBp: 6000, DefaultSaleRateBp: 4000})
	require.NoError(t, err)
	offer, err := repo.CreateOffer(ctx, &service.AgentOffer{AgentID: a.ID, Label: "invite", SaleRateBp: 4000, BaseRateBp: 3000, Status: "active"}, strings.Repeat("a", 64))
	require.NoError(t, err)
	b, err := repo.CreateBinding(ctx, &service.AgentBinding{AgentID: a.ID, CustomerUserID: 20, OfferID: offer.ID, SaleRateBp: 4000, BaseRateBp: 3000, Source: "register", BoundAt: time.Now()})
	require.NoError(t, err)
	in := service.UpdateAgentCustomerRateInput{ActorUserID: 10, CustomerUserID: 20, SaleRateBp: 3500, ExpectedSaleRateBp: 4000}
	count := func() int {
		var n int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM agent_customer_rate_changes`).Scan(&n))
		return n
	}
	exec := func(q string, args ...any) { _, err := db.Exec(q, args...); require.NoError(t, err) }
	snapshot, err := repo.GetBillingBinding(ctx, 20)
	require.NoError(t, err)
	require.False(t, snapshot.CustomerRateManaged)
	t.Run("ownership", func(t *testing.T) {
		bad := in
		bad.ActorUserID = other.UserID
		_, err := repo.UpdateCustomerRate(ctx, bad)
		require.ErrorIs(t, err, service.ErrAgentBindingNotFound)
		require.Zero(t, count())
	})
	t.Run("floors-and-bounds", func(t *testing.T) {
		for _, rate := range []int{0, 2999, 6001, 10001} {
			bad := in
			bad.SaleRateBp = rate
			_, err := repo.UpdateCustomerRate(ctx, bad)
			require.ErrorIs(t, err, service.ErrAgentRateOutOfRange)
		}
		exec(`UPDATE settings SET value='4500' WHERE key='agent_default_base_rate_bp'`)
		_, err := repo.UpdateCustomerRate(ctx, in)
		require.ErrorIs(t, err, service.ErrAgentRateOutOfRange)
		exec(`UPDATE settings SET value='1900' WHERE key='agent_default_base_rate_bp'`)
		bad := in
		bad.SaleRateBp = 2999
		_, err = repo.UpdateCustomerRate(ctx, bad)
		require.ErrorIs(t, err, service.ErrAgentRateOutOfRange)
		exec(`UPDATE settings SET value='3000' WHERE key='agent_default_base_rate_bp'`)
		require.Zero(t, count())
	})
	t.Run("inactive-and-ended", func(t *testing.T) {
		for _, status := range []string{"paused", "terminated"} {
			exec(`UPDATE agents SET status=$1 WHERE id=$2`, status, a.ID)
			_, err := repo.UpdateCustomerRate(ctx, in)
			require.ErrorIs(t, err, service.ErrAgentDisabled)
		}
		exec(`UPDATE agents SET status='active' WHERE id=$1`, a.ID)
		exec(`UPDATE agent_bindings SET ended_at=NOW() WHERE id=$1`, b.ID)
		_, err := repo.UpdateCustomerRate(ctx, in)
		require.ErrorIs(t, err, service.ErrAgentCustomerNotEditable)
		exec(`UPDATE agent_bindings SET ended_at=NULL,source='manual' WHERE id=$1`, b.ID)
		_, err = repo.UpdateCustomerRate(ctx, in)
		require.ErrorIs(t, err, service.ErrAgentCustomerNotEditable)
		exec(`UPDATE agent_bindings SET source='register' WHERE id=$1`, b.ID)
	})
	t.Run("disabled", func(t *testing.T) {
		exec(`UPDATE settings SET value='false' WHERE key='agent_commission_enabled'`)
		_, err := repo.UpdateCustomerRate(ctx, in)
		require.ErrorIs(t, err, service.ErrAgentFeatureDisabled)
		got, err := repo.GetBillingBinding(ctx, 20)
		require.NoError(t, err)
		require.Nil(t, got)
		exec(`UPDATE settings SET value='true' WHERE key='agent_commission_enabled'`)
	})
	t.Run("audit-failure-rolls-back", func(t *testing.T) {
		exec(`CREATE FUNCTION reject_rate_audit() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'test audit failure'; END$$; CREATE TRIGGER reject_rate_audit BEFORE INSERT ON agent_customer_rate_changes FOR EACH ROW EXECUTE FUNCTION reject_rate_audit()`)
		_, err := repo.UpdateCustomerRate(ctx, in)
		require.Error(t, err)
		got, err := repo.GetBindingByCustomer(ctx, 20)
		require.NoError(t, err)
		require.Equal(t, 4000, got.SaleRateBp)
		require.Zero(t, count())
		exec(`DROP TRIGGER reject_rate_audit ON agent_customer_rate_changes`)
	})
	t.Run("admin-floor-and-status-serialization", func(t *testing.T) {
		for _, tc := range []struct {
			query string
			want  error
			reset string
		}{
			{`UPDATE settings SET value='4500' WHERE key='agent_default_base_rate_bp'`, service.ErrAgentRateOutOfRange, `UPDATE settings SET value='3000' WHERE key='agent_default_base_rate_bp'`},
			{fmt.Sprintf(`UPDATE agents SET status='paused' WHERE id=%d`, a.ID), service.ErrAgentDisabled, fmt.Sprintf(`UPDATE agents SET status='active' WHERE id=%d`, a.ID)},
		} {
			tx, err := db.BeginTx(ctx, nil)
			require.NoError(t, err)
			_, err = tx.Exec(tc.query)
			require.NoError(t, err)
			result := make(chan error, 1)
			go func() { _, err := repo.UpdateCustomerRate(ctx, in); result <- err }()
			// Verify the competing PATCH is actually blocked on the held DB lock,
			// rather than relying on scheduling sleeps.
			require.Eventually(t, func() bool {
				var waiting bool
				err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid() AND wait_event_type='Lock')`).Scan(&waiting)
				return err == nil && waiting
			}, time.Second, 10*time.Millisecond)
			require.NoError(t, tx.Commit())
			require.ErrorIs(t, <-result, tc.want)
			exec(tc.reset)
		}
		require.Zero(t, count())
	})
	t.Run("same-value-activation-history-immutable", func(t *testing.T) {
		_, err := repo.InsertCommissionEvent(ctx, &service.CommissionEvent{AgentID: a.ID, CustomerUserID: 20, BindingID: &b.ID, SourceKind: "usage", SourceKey: "historical", ServiceDay: time.Now(), Currency: "USD", ListAmount: 100, ChargedAmount: 40, BaseAmount: 30, Commission: 10, SaleRateBp: 4000, BaseRateBp: 3000, Eligibility: "eligible"})
		require.NoError(t, err)
		same := in
		same.SaleRateBp = 4000
		res, err := repo.UpdateCustomerRate(ctx, same)
		require.NoError(t, err)
		require.True(t, res.CustomerRateManaged)
		require.Equal(t, 1, count())
		_, err = repo.UpdateCustomerRate(ctx, same)
		require.NoError(t, err)
		require.Equal(t, 1, count(), "already-managed no-op must not duplicate audit")
		res, err = repo.UpdateCustomerRate(ctx, in)
		require.NoError(t, err)
		require.Equal(t, 3500, res.SaleRateBp)
		require.Equal(t, 2, count())
		got, err := repo.GetBillingBinding(ctx, 20)
		require.NoError(t, err)
		require.True(t, got.CustomerRateManaged)
		require.Equal(t, 3500, got.SaleRateBp)
		require.Equal(t, 3000, got.BaseRateBp)
		var sale int
		var commission float64
		require.NoError(t, db.QueryRow(`SELECT sale_rate_bp,commission FROM agent_commission_events WHERE source_key='historical'`).Scan(&sale, &commission))
		require.Equal(t, 4000, sale)
		require.Equal(t, 10.0, commission)
		rows, total, err := repo.ListAgentCustomers(ctx, a.ID, 1, 20)
		require.NoError(t, err)
		require.Equal(t, 1, total)
		require.Equal(t, 3500, rows[0].SaleRateBp)
		require.True(t, rows[0].CustomerRateManaged)
	})
	t.Run("stale-and-concurrent-writes", func(t *testing.T) {
		_, err := repo.UpdateCustomerRate(ctx, in)
		require.ErrorIs(t, err, service.ErrAgentRateConflict)
		var wg sync.WaitGroup
		results := make(chan error, 2)
		for _, rate := range []int{4500, 5000} {
			wg.Add(1)
			go func(rate int) {
				defer wg.Done()
				cmd := in
				cmd.ExpectedSaleRateBp = 3500
				cmd.SaleRateBp = rate
				_, err := repo.UpdateCustomerRate(ctx, cmd)
				results <- err
			}(rate)
		}
		wg.Wait()
		close(results)
		success, conflict := 0, 0
		for err := range results {
			if err == nil {
				success++
			} else if err == service.ErrAgentRateConflict {
				conflict++
			} else {
				t.Fatal(err)
			}
		}
		require.Equal(t, 1, success)
		require.Equal(t, 1, conflict)
		require.Equal(t, 3, count())
	})
	t.Run("agent-profile-CAS", func(t *testing.T) {
		old, err := repo.GetAgent(ctx, a.ID)
		require.NoError(t, err)
		fresh := *old
		fresh.Status = "paused"
		_, err = repo.UpdateAgent(ctx, &fresh)
		require.NoError(t, err)
		old.Name = "stale"
		_, err = repo.UpdateAgent(ctx, old)
		require.ErrorIs(t, err, service.ErrAgentProfileConflict)
	})
	t.Run("binding-lookup-fails-closed", func(t *testing.T) {
		exec(`ALTER TABLE settings RENAME TO unavailable_settings`)
		_, err := repo.GetBillingBinding(ctx, 20)
		require.Error(t, err)
		exec(`ALTER TABLE unavailable_settings RENAME TO settings`)
	})
	t.Run("missing-audit-does-not-break-disabled-or-unbound", func(t *testing.T) {
		exec(`ALTER TABLE agent_customer_rate_changes RENAME TO unavailable_audit`)
		got, err := repo.GetBillingBinding(ctx, 40)
		require.NoError(t, err)
		require.Nil(t, got)
		exec(`UPDATE settings SET value='false' WHERE key='agent_commission_enabled'`)
		got, err = repo.GetBillingBinding(ctx, 20)
		require.NoError(t, err)
		require.Nil(t, got)
		exec(`UPDATE settings SET value='true' WHERE key='agent_commission_enabled'`)
		_, err = repo.GetBillingBinding(ctx, 20)
		require.Error(t, err, "bound enabled billing fails closed without required migration")
		exec(`ALTER TABLE unavailable_audit RENAME TO agent_customer_rate_changes`)
	})
}
