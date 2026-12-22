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

	"github.com/Wei-Shaw/sub2api/internal/payment/tronwallet"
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
			slog.Error("USDT reconciliation failed", "error", err)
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
	deposits, err := g.wallet.Deposits(ctx, g.address, from, to)
	if err != nil {
		return fmt.Errorf("fetch on-chain transfers: %w", err)
	}
	// An on-time transfer must be processed before a later duplicate even
	// if the API returns pages out of order.
	sort.SliceStable(deposits, func(i, j int) bool { return deposits[i].Timestamp < deposits[j].Timestamp })
	var roundErr error
	for _, d := range deposits {
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Timestamp < from || d.Timestamp > to || d.Address != g.address {
			continue
		}
		var uid int64
		err := g.verifyIfPayable(ctx, d)
		if err == nil {
			uid, err = g.recordDeposit(ctx, d)
		}
		if err != nil {
			roundErr = err // retry this transfer, but don't starve unrelated orders
			continue
		}
		s.gateInvalidateBalance(ctx, uid)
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

func (s *PaymentService) gateInvalidateBalance(ctx context.Context, userID int64) {
	if userID <= 0 || s.redeemService == nil {
		return
	}
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	s.redeemService.invalidateRedeemCaches(cacheCtx, userID, &RedeemCode{Type: RedeemTypeBalance})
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
		completed_at IS NOT NULL OR `+gateSettledSQL+`,coalesce(review_reason,'') FROM gate_usdt_orders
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
		// The scanner may surface a different, on-time transaction after we already
		// recorded a late transfer. The latter stays in the receipt ledger.
		return candidate, OrderStatusCompleted, nil
	}
}

// verifyIfPayable re-reads a transfer from the irreversible chain state before
// it can credit an order. Known and unrelated transfers need no extra request,
// so dust sent to the public address cannot exhaust the API quota.
func (g *gateUSDTRuntime) verifyIfPayable(ctx context.Context, d tronwallet.Deposit) error {
	var payable bool
	if err := g.db.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM gate_usdt_receipts WHERE tx_id=$1)
		AND EXISTS(SELECT 1 FROM gate_usdt_orders WHERE address=$2 AND pay_micros BETWEEN $3::bigint-100 AND $3)`,
		d.TxID, d.Address, d.Micros).Scan(&payable); err != nil || !payable {
		return err
	}
	return g.wallet.Verify(ctx, d)
}

// Reserve the normalized TxID before making any changes. Only a conflict
// on this receipt key is an ordinary replay. All other errors roll back.
func (g *gateUSDTRuntime) recordDeposit(ctx context.Context, d tronwallet.Deposit) (int64, error) {
	txID, ok := gateTxID(d.TxID)
	if !ok || d.Address != g.address || d.Micros <= 0 || d.Timestamp <= 0 {
		return 0, nil
	}
	at := time.Unix(d.Timestamp, 0).UTC()
	tx, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO gate_usdt_receipts(tx_id,address,paid_micros,deposit_at,gate_status,outcome)
		VALUES($1,$2,$3,$4,'DONE','UNMATCHED') ON CONFLICT (tx_id) DO NOTHING`, txID, g.address, d.Micros, at)
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return 0, err
	}
	c, outcome, err := gateMatch(ctx, tx, g.address, d.Micros, at)
	if err != nil {
		return 0, err
	}
	var tradeNo string
	var credited int64
	if c != nil {
		tradeNo = c.tradeNo
		if outcome == OrderStatusCompleted {
			if outcome, err = c.checkUser(ctx, tx); err != nil {
				return 0, err
			}
		}
		if outcome == OrderStatusCompleted {
			if err := c.credit(ctx, tx, gateCredit{txID: txID, paid: d.Micros, at: at, micros: c.usd * gateMicros}); err != nil {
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
		slog.Warn("USDT deposit needs review", "reason", outcome, "transaction_suffix", txID[56:])
	}
	return credited, nil
}

func gateTxID(raw string) (string, bool) {
	_, err := hex.DecodeString(raw)
	return strings.ToLower(raw), err == nil && len(raw) == 64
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

type gateCredit struct {
	txID    string
	paid    int64 // received micro-USDT
	at      time.Time
	micros  int64 // micro-USD added to the balance
	adminID int64 // zero for automatic credits
}

func (c *gateCandidate) credit(ctx context.Context, tx *sql.Tx, p gateCredit) error {
	update := func(query string, args ...any) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return errors.New("unexpected USDT credit row count")
		}
		return nil
	}
	action, operator := "GATE_USDT_CREDITED", "usdt-trc20"
	if p.adminID > 0 {
		action, operator = "GATE_USDT_SETTLED", fmt.Sprintf("admin:%d", p.adminID)
		if err := update(`UPDATE gate_usdt_orders SET review_tx_id=NULL, review_reason=NULL
			WHERE trade_no=$1 AND completed_at IS NULL`, c.tradeNo); err != nil {
			return err
		}
		if err := update(`INSERT INTO gate_usdt_settlements(trade_no,tx_id,paid_micros,credited_micros,paid_at,settled_by)
			VALUES($1,$2,$3,$4,$5,$6)`, c.tradeNo, p.txID, p.paid, p.micros, p.at, p.adminID); err != nil {
			return err
		}
	} else if err := update(`UPDATE gate_usdt_orders SET tx_id=$1, paid_micros=$2, paid_at=$3, completed_at=now(),
		review_tx_id=NULL, review_reason=NULL
		WHERE trade_no=$4 AND completed_at IS NULL AND (review_tx_id IS NULL OR review_reason='LATE')
		AND NOT `+gateSettledSQL, p.txID, p.paid, p.at, c.tradeNo); err != nil {
		// A settlement committed while we waited for the row lock is caught here;
		// the next scan then records this transfer as a second one.
		return err
	}
	amount := gateAmount(p.micros)
	if err := update(`UPDATE users SET balance=balance+$1::numeric,total_recharged=total_recharged+$1::numeric,updated_at=now()
		WHERE id=$2 AND deleted_at IS NULL AND status='active'`, amount, c.userID); err != nil {
		return err
	}
	// Insert an already-used, deterministic recharge record. Do NOT pass it
	// through Redeem() again: the balance delta is in this transaction.
	if err := update(`INSERT INTO redeem_codes(code,type,value,status,used_by,used_at,notes)
		VALUES($1,'balance',$2::numeric,'used',$3,now(),$4)`, strings.TrimPrefix(c.tradeNo, "gu_"), amount, c.userID, "USDT/TRC20 "+c.tradeNo); err != nil {
		return err
	}
	detail, err := json.Marshal(map[string]any{
		"credit_usd": amount, "pay_micros": c.pay, "paid_micros": p.paid, "tx_id": p.txID, "deposit_at": p.at, "tolerance_micros": c.tolerance,
	})
	if err != nil {
		return err
	}
	return update(`INSERT INTO payment_audit_logs(order_id,action,operator,detail)
		VALUES($1,$2,$3,$4)`, c.tradeNo, action, operator, string(detail))
}
