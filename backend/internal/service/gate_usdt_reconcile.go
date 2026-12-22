package service

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment/gatewallet"
)

const gateRoundLock = "payment:gate-usdt:reconcile"

func (s *PaymentService) runGateScanner(stop <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		round, done := context.WithTimeout(ctx, 50*time.Second)
		err := s.reconcileGateUSDT(round)
		done()
		if err != nil && ctx.Err() == nil {
			slog.Error("Gate USDT reconciliation failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *PaymentService) reconcileGateUSDT(ctx context.Context) error {
	g := s.gateUSDT
	// Holding a transaction-scoped lock on a separate connection avoids
	// leaked session locks on cancellation. Every deposit commits separately.
	lock, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer lock.Rollback()
	var leader bool
	if err := lock.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock($1)`, hashAdvisoryLockID(gateRoundLock)).Scan(&leader); err != nil || !leader {
		return err
	}
	// Re-scan 72h for delayed confirmations. When recovering from a longer
	// outage include the entire gap since the previous successful scan.
	var from, to int64
	if err := lock.QueryRowContext(ctx, `SELECT
		extract(epoch FROM date_trunc('second',least(now(),coalesce((SELECT last_success_at FROM gate_usdt_scan_state WHERE address=$1),now()))-interval '72 hours'))::bigint,
		extract(epoch FROM date_trunc('second',now()))::bigint`, g.address).Scan(&from, &to); err != nil {
		return err
	}
	deposits, err := g.wallet.Deposits(ctx, from, to)
	if err != nil {
		return fmt.Errorf("fetch private deposits: %w", err)
	}
	// An on-time transfer must be processed before a later duplicate even
	// when Gate returns pages in descending timestamp order.
	sort.SliceStable(deposits, func(i, j int) bool { return deposits[i].Timestamp < deposits[j].Timestamp })
	var roundErr error
	for _, d := range deposits {
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Timestamp < from || d.Timestamp > to || d.Address != g.address {
			continue
		}
		uid, err := g.recordDeposit(ctx, d)
		if err != nil {
			roundErr = err // retry this transfer, but don't starve unrelated orders
			continue
		}
		if uid > 0 && s.redeemService != nil {
			cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			s.redeemService.invalidateRedeemCaches(cacheCtx, uid, &RedeemCode{Type: RedeemTypeBalance})
			cancel()
		}
	}
	if roundErr != nil {
		return roundErr
	}
	if _, err := lock.ExecContext(ctx, `INSERT INTO gate_usdt_scan_state(address,last_success_at) VALUES($1,now())
		ON CONFLICT (address) DO UPDATE SET last_success_at=EXCLUDED.last_success_at`, g.address); err != nil {
		return err
	}
	return lock.Commit()
}

type gateCandidate struct {
	tradeNo                     string
	userID, usd, pay, tolerance int64
	created, expires            time.Time
	completed                   bool
	review                      string
}

// Consider *all* statuses including completed orders. A second transfer
// should never slide into a nearby unpaid quote. A late transfer is only
// associated for review when the exact quote is unambiguous.
func gateMatch(ctx context.Context, tx *sql.Tx, address string, micros int64, at time.Time) (*gateCandidate, string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT trade_no,user_id,credit_usd,pay_micros,tolerance,created_at,expires_at,
		completed_at IS NOT NULL,coalesce(review_reason,'') FROM gate_usdt_orders
		WHERE address=$1 AND pay_micros BETWEEN $2::bigint-100 AND $2 AND created_at <= $3
		AND (expires_at > $3 OR pay_micros=$2) ORDER BY pay_micros FOR UPDATE`, address, micros, at)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var candidate *gateCandidate
	for rows.Next() {
		var c gateCandidate
		if err := rows.Scan(&c.tradeNo, &c.userID, &c.usd, &c.pay, &c.tolerance, &c.created, &c.expires, &c.completed, &c.review); err != nil {
			return nil, "", err
		}
		if micros-c.pay > c.tolerance {
			continue
		}
		if candidate != nil {
			return nil, "AMBIGUOUS", nil
		}
		candidate = &c
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	switch {
	case candidate == nil:
		return nil, "UNMATCHED", nil
	case candidate.completed:
		return candidate, "SECOND_TRANSFER", nil
	case candidate.review != "" && candidate.review != "LATE":
		return candidate, "IN_REVIEW", nil
	case !at.Before(candidate.expires):
		return candidate, "LATE", nil
	default:
		// Gate may surface a different, on-time transaction after we already
		// recorded a late transfer. The latter stays in the receipt ledger.
		return candidate, OrderStatusCompleted, nil
	}
}

// Reserve the normalized TxID before making any changes. Only a conflict
// on this receipt key is an ordinary replay. All other errors roll back.
func (g *gateUSDTRuntime) recordDeposit(ctx context.Context, d gatewallet.Deposit) (int64, error) {
	if d.Currency != "USDT" || d.Chain != "TRX" || d.Address != g.address || (!d.Creditable() && d.Status != "DEP_CREDITED") {
		return 0, nil
	}
	micros, ok := gateParseMicros(d.Amount)
	if !ok || len(d.TxID) != 64 || d.Timestamp <= 0 {
		return 0, nil
	}
	if _, err := hex.DecodeString(d.TxID); err != nil {
		return 0, nil
	}
	txID := strings.ToLower(d.TxID)
	at := time.Unix(d.Timestamp, 0).UTC()
	tx, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO gate_usdt_receipts(tx_id,address,paid_micros,deposit_at,gate_status,outcome)
		VALUES($1,$2,$3,$4,$5,'UNMATCHED') ON CONFLICT (tx_id) DO NOTHING`, txID, g.address, micros, at, d.Status)
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return 0, err
	}
	c, outcome, err := gateMatch(ctx, tx, g.address, micros, at)
	if err != nil {
		return 0, err
	}
	var tradeNo string
	var credited int64
	if c != nil {
		tradeNo = c.tradeNo
		if outcome == OrderStatusCompleted {
			if !d.Creditable() {
				outcome = "DEP_CREDITED"
			} else if outcome, err = c.checkUser(ctx, tx); err != nil {
				return 0, err
			}
		}
		if outcome == OrderStatusCompleted {
			if err := c.credit(ctx, tx, txID, micros, at); err != nil {
				return 0, err
			}
			credited = c.userID
		} else if !c.completed && (c.review == "" || (c.review == "LATE" && outcome != "LATE")) {
			if _, err := tx.ExecContext(ctx, `UPDATE gate_usdt_orders SET review_tx_id=$1,review_reason=$2
				WHERE trade_no=$3 AND completed_at IS NULL AND (review_tx_id IS NULL OR review_reason='LATE')`, txID, outcome, tradeNo); err != nil {
				return 0, err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE gate_usdt_receipts SET outcome=$1,trade_no=nullif($2,'') WHERE tx_id=$3`, outcome, tradeNo, txID); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if credited == 0 {
		slog.Warn("Gate USDT deposit needs review", "reason", outcome, "transaction_suffix", txID[56:])
	}
	return credited, nil
}

func (c *gateCandidate) checkUser(ctx context.Context, tx *sql.Tx) (string, error) {
	var active, adjusted bool
	if err := tx.QueryRowContext(ctx, `SELECT status='active' AND deleted_at IS NULL FROM users WHERE id=$1 FOR UPDATE`, c.userID).Scan(&active); err != nil {
		return "", err
	}
	if !active {
		return "USER_INACTIVE", nil
	}
	// A possible manual credit is a stop signal, not proof of payment. Never
	// silently continue on lookup failure or re-credit after an adjustment.
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM redeem_codes WHERE used_by=$1 AND status='used'
		AND value>0 AND coalesce(used_at,created_at)>=$2 AND (type='admin_balance' OR (type='balance' AND strpos(notes,$3)>0)))`,
		c.userID, c.created, c.tradeNo).Scan(&adjusted); err != nil {
		return "", err
	}
	if adjusted {
		return "MANUAL_CREDIT", nil
	}
	return OrderStatusCompleted, nil
}

func (c *gateCandidate) credit(ctx context.Context, tx *sql.Tx, txID string, paid int64, at time.Time) error {
	update := func(query string, args ...any) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return errors.New("unexpected Gate USDT credit row count")
		}
		return nil
	}
	if err := update(`UPDATE gate_usdt_orders SET tx_id=$1, paid_micros=$2, paid_at=$3, completed_at=now(),
		review_tx_id=NULL, review_reason=NULL
		WHERE trade_no=$4 AND completed_at IS NULL AND (review_tx_id IS NULL OR review_reason='LATE')`, txID, paid, at, c.tradeNo); err != nil {
		return err
	}
	if err := update(`UPDATE users SET balance=balance+$1,total_recharged=total_recharged+$1,updated_at=now()
		WHERE id=$2 AND deleted_at IS NULL AND status='active'`, c.usd, c.userID); err != nil {
		return err
	}
	// Insert an already-used, deterministic recharge record. Do NOT pass it
	// through Redeem() again: the balance delta is in this transaction.
	if err := update(`INSERT INTO redeem_codes(code,type,value,status,used_by,used_at,notes)
		VALUES($1,'balance',$2,'used',$3,now(),$4)`, strings.TrimPrefix(c.tradeNo, "gu_"), c.usd, c.userID, "USDT/TRC20 "+c.tradeNo); err != nil {
		return err
	}
	detail, err := json.Marshal(map[string]any{
		"credit_usd": c.usd, "pay_micros": c.pay, "paid_micros": paid, "tx_id": txID, "deposit_at": at, "tolerance_micros": c.tolerance,
	})
	if err != nil {
		return err
	}
	return update(`INSERT INTO payment_audit_logs(order_id,action,operator,detail)
		VALUES($1,'GATE_USDT_CREDITED','gate-usdt',$2)`, c.tradeNo, string(detail))
}
