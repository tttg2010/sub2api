package service

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment/tronwallet"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// GateUSDTSettlement describes what settling an order with a transaction does.
type GateUSDTSettlement struct {
	TradeNo      string    `json:"trade_no"`
	UserID       int64     `json:"user_id"`
	TxID         string    `json:"tx_id"`
	PayAmount    string    `json:"pay_amount"`
	PaidAmount   string    `json:"paid_amount"`
	CreditAmount string    `json:"credit_amount"`
	PaidAt       time.Time `json:"paid_at"`
	Outcome      string    `json:"outcome"`
	// ManualCredit warns that an administrator already added balance to this
	// user after the order was created, possibly for this same payment.
	ManualCredit bool `json:"manual_credit"`
}

func (s *PaymentService) PreviewGateUSDTSettlement(ctx context.Context, tradeNo, txID string) (*GateUSDTSettlement, error) {
	return s.settleGateUSDT(ctx, 0, tradeNo, txID, "", false)
}

// SettleGateUSDTOrder credits an unfinished order from a transfer that automatic
// matching could not assign. creditAmount must equal the previewed amount.
func (s *PaymentService) SettleGateUSDTOrder(ctx context.Context, adminID int64, tradeNo, txID, creditAmount string, confirmManualCredit bool) (*GateUSDTSettlement, error) {
	if adminID <= 0 {
		return nil, infraerrors.Forbidden("FORBIDDEN", "administrator required")
	}
	return s.settleGateUSDT(ctx, adminID, tradeNo, txID, creditAmount, confirmManualCredit)
}

func (s *PaymentService) settleGateUSDT(ctx context.Context, adminID int64, tradeNo, rawTxID, creditAmount string, confirmManualCredit bool) (*GateUSDTSettlement, error) {
	g := s.gateUSDT
	if g == nil || g.db == nil || g.wallet == nil {
		return nil, gateUnavailable()
	}
	txID, ok := gateTxID(rawTxID)
	if !ok {
		return nil, infraerrors.BadRequest("GATE_USDT_TX_INVALID", "invalid transaction ID")
	}
	notSeen := infraerrors.NotFound("GATE_USDT_TX_NOT_FOUND", "no confirmed USDT transfer to this address was found for the transaction")
	d := tronwallet.Deposit{TxID: txID}
	var at time.Time
	err := g.db.QueryRowContext(ctx, `SELECT address,paid_micros,deposit_at FROM gate_usdt_receipts WHERE tx_id=$1`, txID).Scan(&d.Address, &d.Micros, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notSeen
	}
	if err != nil {
		return nil, err
	}
	d.Timestamp = at.Unix()
	// Network I/O stays outside the transaction. Receipts are immutable apart
	// from their outcome, which is read again under lock below.
	if err := g.wallet.Verify(ctx, d); err != nil {
		return nil, infraerrors.ServiceUnavailable("GATE_USDT_TX_UNVERIFIED", "the transaction could not be verified on chain")
	}

	tx, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Lock order matches the scanner: receipt, order, user.
	var outcome, linked string
	if err := tx.QueryRowContext(ctx, `SELECT outcome,coalesce(trade_no,'') FROM gate_usdt_receipts WHERE tx_id=$1 FOR UPDATE`, txID).Scan(&outcome, &linked); err != nil {
		return nil, err
	}
	var c gateCandidate
	var address string
	err = tx.QueryRowContext(ctx, `SELECT trade_no,user_id,credit_usd,pay_micros,tolerance,created_at,expires_at,completed_at IS NOT NULL,address
		FROM gate_usdt_orders WHERE trade_no=$1 FOR UPDATE`, tradeNo).
		Scan(&c.tradeNo, &c.userID, &c.usd, &c.pay, &c.tolerance, &c.created, &c.expires, &c.completed, &address)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, infraerrors.NotFound("NOT_FOUND", "order not found")
	}
	if err != nil {
		return nil, err
	}
	// A new statement, so a settlement committed while waiting for the lock is seen.
	if !c.completed {
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM gate_usdt_settlements WHERE trade_no=$1)`, tradeNo).Scan(&c.completed); err != nil {
			return nil, err
		}
	}
	if c.completed {
		return nil, infraerrors.Conflict("GATE_USDT_SETTLED", "the order is already completed")
	}
	if outcome == OrderStatusCompleted {
		return nil, infraerrors.Conflict("GATE_USDT_TX_USED", "the transaction already credited an order")
	}
	if address != d.Address || at.Before(c.created) {
		return nil, infraerrors.Conflict("GATE_USDT_TX_MISMATCH", "the transaction does not belong to this order")
	}
	if linked != "" && linked != c.tradeNo {
		// The exact amount identified another order; only its owner may use it.
		var owner int64
		if err := tx.QueryRowContext(ctx, `SELECT user_id FROM gate_usdt_orders WHERE trade_no=$1`, linked).Scan(&owner); err != nil {
			return nil, err
		}
		if owner != c.userID {
			return nil, infraerrors.Conflict("GATE_USDT_TX_MISMATCH", "the transaction belongs to another user's order")
		}
	}
	state, err := c.checkUser(ctx, tx)
	if err != nil {
		return nil, err
	}
	if state == "USER_INACTIVE" {
		return nil, infraerrors.Conflict("USER_INACTIVE", "user account is disabled")
	}
	// The exact quote credits its face value, like an automatic match. Any other
	// amount is credited 1:1 for what was really received.
	credit := d.Micros
	if d.Micros == c.pay {
		credit = c.usd * gateMicros
	}
	result := &GateUSDTSettlement{
		TradeNo: c.tradeNo, UserID: c.userID, TxID: txID, PayAmount: gateAmount(c.pay), PaidAmount: gateAmount(d.Micros),
		CreditAmount: gateAmount(credit), PaidAt: at, Outcome: outcome, ManualCredit: state == "MANUAL_CREDIT",
	}
	if adminID == 0 {
		return result, nil
	}
	if creditAmount != result.CreditAmount {
		return nil, infraerrors.Conflict("GATE_USDT_AMOUNT_CHANGED", "the credit amount does not match the preview")
	}
	if result.ManualCredit && !confirmManualCredit {
		return nil, infraerrors.Conflict("GATE_USDT_MANUAL_CREDIT", "balance was already added manually after this order was created")
	}
	if err := c.credit(ctx, tx, gateCredit{txID: txID, paid: d.Micros, at: at, micros: credit, adminID: adminID}); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE gate_usdt_receipts SET outcome=$1,trade_no=$2 WHERE tx_id=$3`, OrderStatusCompleted, c.tradeNo, txID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.gateInvalidateBalance(ctx, c.userID)
	return result, nil
}
