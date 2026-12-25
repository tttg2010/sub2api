//go:build unit

package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

type settlementTestSettings struct{}

func (settlementTestSettings) IsAgentCommissionEnabled(context.Context) bool { return true }
func (settlementTestSettings) GetAgentDefaultBaseRateBp(context.Context) int { return 1900 }
func (settlementTestSettings) GetAgentSupportWeChat(context.Context) service.AgentSupportContact {
	return service.AgentSupportContact{}
}

type failingPostgresSettlement struct {
	service.AgentCommissionRepository
}
type failPostgresEventMarker struct {
	service.AgentSettlementRepository
}

func (r failPostgresEventMarker) MarkEventsPosted(context.Context, int64, []int64) error {
	return errors.New("injected marker failure after wallet update")
}
func (r failingPostgresSettlement) WithSettlement(ctx context.Context, day time.Time, fn func(service.AgentSettlementRepository) error) error {
	return r.AgentCommissionRepository.WithSettlement(ctx, day, func(tx service.AgentSettlementRepository) error { return fn(failPostgresEventMarker{tx}) })
}

// Opt-in real PostgreSQL test. It accepts only a private Unix socket under a
// dedicated temporary cluster, and verifies data_directory before any writes.
func TestAgentSettlementPostgres(t *testing.T) {
	socket := os.Getenv("TEST_AGENT_PG_SOCKET")
	if socket == "" {
		t.Skip("requires an isolated temporary PostgreSQL cluster")
	}
	require.True(t, strings.HasPrefix(filepath.Clean(socket), "/tmp/usmanta-settlement-validation-"))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	u := &url.URL{Scheme: "postgres", User: url.User("jiang"), Path: "/postgres"}
	q := u.Query()
	q.Set("host", socket)
	q.Set("sslmode", "disable")
	q.Set("connect_timeout", "5")
	u.RawQuery = q.Encode()
	admin, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	defer admin.Close()
	var dataDir string
	require.NoError(t, admin.QueryRowContext(ctx, "SHOW data_directory").Scan(&dataDir))
	require.Equal(t, filepath.Join(filepath.Dir(socket), "data"), filepath.Clean(dataDir), "refusing a non-test cluster")
	schema := fmt.Sprintf("settlement_%d", time.Now().UnixNano())
	_, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer func() {
		_, err := admin.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		require.NoError(t, err)
	}()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db1, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	defer db1.Close()
	db1.SetMaxOpenConns(8)
	db2, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	defer db2.Close()
	db2.SetMaxOpenConns(8)
	_, err = db1.ExecContext(ctx, "CREATE TABLE users (id BIGINT PRIMARY KEY); INSERT INTO users VALUES (1)")
	require.NoError(t, err)
	ddl, err := migrations.FS.ReadFile("254_agent_commission_system.sql")
	require.NoError(t, err)
	_, err = db1.ExecContext(ctx, string(ddl))
	require.NoError(t, err)
	_, err = db1.ExecContext(ctx, "INSERT INTO agents (id,user_id,name) VALUES (1,1,'test agent')")
	require.NoError(t, err)
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	insertEvent := func(key string, amount int) {
		_, err := db1.ExecContext(ctx, `INSERT INTO agent_commission_events
		(agent_id,customer_user_id,source_kind,source_key,service_day,currency,list_amount,charged_amount,base_amount,commission,sale_rate_bp,base_rate_bp)
		VALUES (1,1,'usage',$1,$2,'USD',10,10,8,$3,3000,1900)`, key, day, amount)
		require.NoError(t, err)
	}
	readTotals := func(wantStatements, wantEvents int, wantBalance float64) {
		var statements, entries, events int
		var balance float64
		require.NoError(t, db1.QueryRowContext(ctx, "SELECT count(*) FROM agent_daily_statements").Scan(&statements))
		require.NoError(t, db1.QueryRowContext(ctx, "SELECT count(*) FROM agent_wallet_entries").Scan(&entries))
		require.NoError(t, db1.QueryRowContext(ctx, "SELECT count(*) FROM agent_commission_events WHERE posted_statement_id IS NOT NULL").Scan(&events))
		require.NoError(t, db1.QueryRowContext(ctx, "SELECT COALESCE(sum(available),0) FROM agent_wallet_balances").Scan(&balance))
		require.Equal(t, wantStatements, statements)
		require.Equal(t, wantStatements, entries)
		require.Equal(t, wantEvents, events)
		require.Equal(t, wantBalance, balance)
	}
	r1 := &agentCommissionRepository{db: db1}
	r2 := &agentCommissionRepository{db: db2}
	insertEvent("first", 2)
	n, err := service.NewAgentCommissionService(failingPostgresSettlement{r1}, settlementTestSettings{}).Settle(ctx, day)
	require.ErrorContains(t, err, "injected marker failure")
	require.Zero(t, n)
	readTotals(0, 0, 0)

	var wg sync.WaitGroup
	errs := make(chan error, 12)
	results := make(chan int, 12)
	for i := 0; i < 12; i++ {
		r := r1
		if i%2 == 1 {
			r = r2
		}
		wg.Add(1)
		go func(r *agentCommissionRepository) {
			defer wg.Done()
			n, err := service.NewAgentCommissionService(r, settlementTestSettings{}).Settle(ctx, day)
			errs <- err
			results <- n
		}(r)
	}
	wg.Wait()
	close(errs)
	close(results)
	for err := range errs {
		require.NoError(t, err)
	}
	total := 0
	for n := range results {
		total += n
	}
	require.Equal(t, 1, total)
	readTotals(1, 1, 2)
	insertEvent("late", 1)
	n, err = service.NewAgentCommissionService(r2, settlementTestSettings{}).Settle(ctx, day)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	readTotals(2, 2, 3)

	// A lock waiter can be cancelled without starting its callback or leaving
	// the transaction/lock alive. Afterwards a new settlement still works.
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- r1.WithSettlement(ctx, day, func(service.AgentSettlementRepository) error { close(entered); <-release; return nil })
	}()
	<-entered
	waitCtx, waitCancel := context.WithTimeout(ctx, 100*time.Millisecond)
	called := false
	err = r2.WithSettlement(waitCtx, day, func(service.AgentSettlementRepository) error { called = true; return nil })
	waitCancel()
	close(release)
	require.NoError(t, <-done)
	require.Error(t, err)
	require.False(t, called)
	n, err = service.NewAgentCommissionService(r2, settlementTestSettings{}).Settle(ctx, day)
	require.NoError(t, err)
	require.Zero(t, n)
	readTotals(2, 2, 3)
	// An incomplete event claim is a rollback, not partial settlement success.
	err = r1.WithSettlement(ctx, day, func(tx service.AgentSettlementRepository) error { return tx.MarkEventsPosted(ctx, 1, []int64{999999}) })
	require.ErrorContains(t, err, "claimed 0")
	readTotals(2, 2, 3)
}
