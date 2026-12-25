package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *agentCommissionRepository) settlementDB() agentExecer {
	if r.settlementTx != nil {
		return r.settlementTx
	}
	return r.db
}

func (r *agentCommissionRepository) WithSettlement(ctx context.Context, day time.Time, fn func(service.AgentSettlementRepository) error) error {
	if r.settlementTx != nil {
		return fmt.Errorf("nested agent settlement is not supported")
	}
	// READ COMMITTED is deliberate: a waiter must read the first worker's
	// committed event markers after it acquires the transaction-scoped lock.
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Serialize the infrequent daily jobs globally. This also avoids opposite
	// wallet lock order when different days contain the same agents.
	if _, err := tx.ExecContext(ctx, `SET LOCAL lock_timeout = '5s'`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `SET LOCAL statement_timeout = '60s'`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1937072754, 1094928212)`); err != nil {
		return fmt.Errorf("lock agent settlement: %w", err)
	}
	bound := &agentCommissionRepository{client: r.client, db: r.db, settlementTx: tx}
	if err := fn(bound); err != nil {
		return err
	}
	return tx.Commit()
}
