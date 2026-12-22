package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"math/big"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type GateUSDTOrder struct {
	TradeNo      string     `json:"trade_no"`
	UserID       int64      `json:"user_id,omitempty"`
	Amount       int64      `json:"amount"` // frozen USD credit, never includes the matching tail
	PayAmount    string     `json:"pay_amount"`
	PaidAmount   string     `json:"paid_amount,omitempty"`
	Credited     string     `json:"credited_amount,omitempty"` // USD actually added; differs from Amount after manual settlement
	Network      string     `json:"network"`
	Address      string     `json:"address,omitempty"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	PaidAt       *time.Time `json:"paid_at,omitempty"`
	TxID         string     `json:"tx_id,omitempty"`
	ReviewReason string     `json:"review_reason,omitempty"`
	ReviewTxID   string     `json:"review_tx_id,omitempty"`
}

// Manual settlements are stored apart from the order row.
const (
	gateSettlementSQL = ` FROM gate_usdt_settlements m WHERE m.trade_no=gate_usdt_orders.trade_no)`
	gateSettledSQL    = `EXISTS(SELECT 1` + gateSettlementSQL
)

// Expiration is a presentation state. Matching uses the actual deposit time,
// so a delayed scanner can still recover an on-time transfer.
const gateOrderStatusSQL = `CASE
	WHEN completed_at IS NOT NULL OR ` + gateSettledSQL + ` THEN 'COMPLETED'
	WHEN review_tx_id IS NOT NULL THEN 'REVIEW'
	WHEN expires_at <= now() THEN 'EXPIRED'
	ELSE 'PENDING' END`

const gateOrderFields = `trade_no, user_id, credit_usd, pay_micros, coalesce(paid_micros,(SELECT m.paid_micros` + gateSettlementSQL + `), address, ` + gateOrderStatusSQL + `,
	created_at, expires_at, coalesce(paid_at,(SELECT m.paid_at` + gateSettlementSQL + `), coalesce(tx_id,(SELECT m.tx_id` + gateSettlementSQL + `,''),
	coalesce(review_reason,''), coalesce(review_tx_id,''), (SELECT m.credited_micros` + gateSettlementSQL

func scanGateOrder(row interface{ Scan(...any) error }, admin bool, showAddress bool) (*GateUSDTOrder, error) {
	o := GateUSDTOrder{Network: "TRON/TRC20"}
	var pay int64
	var paid, settled sql.NullInt64
	if err := row.Scan(&o.TradeNo, &o.UserID, &o.Amount, &pay, &paid, &o.Address, &o.Status,
		&o.CreatedAt, &o.ExpiresAt, &o.PaidAt, &o.TxID, &o.ReviewReason, &o.ReviewTxID, &settled); err != nil {
		return nil, err
	}
	o.PayAmount = gateAmount(pay)
	if paid.Valid {
		o.PaidAmount = gateAmount(paid.Int64)
	}
	if settled.Valid {
		o.Credited = gateAmount(settled.Int64)
	} else if o.Status == OrderStatusCompleted {
		o.Credited = gateAmount(o.Amount * gateMicros)
	}
	if !admin {
		o.UserID, o.ReviewReason, o.ReviewTxID = 0, "", ""
	}
	if !showAddress || o.Status != OrderStatusPending {
		o.Address = ""
	}
	return &o, nil
}

func (s *PaymentService) GetGateUSDTOrder(ctx context.Context, userID int64, tradeNo string) (*GateUSDTOrder, error) {
	if userID <= 0 || tradeNo == "" {
		return nil, infraerrors.NotFound("NOT_FOUND", "order not found")
	}
	g := s.gateUSDT
	if g == nil || g.db == nil {
		return nil, gateUnavailable()
	}
	o, err := scanGateOrder(g.db.QueryRowContext(ctx, `SELECT `+gateOrderFields+`
		FROM gate_usdt_orders WHERE trade_no=$1 AND user_id=$2`, tradeNo, userID), false, true)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, infraerrors.NotFound("NOT_FOUND", "order not found")
	}
	if err != nil {
		return nil, err
	}
	if o.Status == OrderStatusPending {
		if !g.accept || g.address != o.Address || !g.scanHealthy(ctx) {
			o.Address = ""
		} else {
			cfg, err := s.configService.GetPaymentConfig(ctx)
			if err != nil || !cfg.Enabled || cfg.BalanceDisabled {
				o.Address = ""
			}
		}
	}
	return o, nil
}

func (s *PaymentService) ListGateUSDTOrders(ctx context.Context, userID int64, page, size int, status string) ([]GateUSDTOrder, int64, error) {
	if userID <= 0 {
		return nil, 0, infraerrors.Forbidden("FORBIDDEN", "login required")
	}
	return s.listGateUSDTOrders(ctx, userID, page, size, status, false)
}

func (s *PaymentService) AdminListGateUSDTOrders(ctx context.Context, userID int64, page, size int, status string) ([]GateUSDTOrder, int64, error) {
	return s.listGateUSDTOrders(ctx, userID, page, size, status, true)
}

func (s *PaymentService) listGateUSDTOrders(ctx context.Context, userID int64, page, size int, status string, admin bool) ([]GateUSDTOrder, int64, error) {
	if userID < 0 || page < 1 || page > 1_000_000 || size < 1 || size > maxPageSize {
		return nil, 0, infraerrors.BadRequest("INVALID_INPUT", "invalid order filter")
	}
	switch status {
	case "", OrderStatusPending, OrderStatusExpired, OrderStatusCompleted, "REVIEW":
	default:
		return nil, 0, infraerrors.BadRequest("INVALID_STATUS", "invalid order status")
	}
	if s.gateUSDT == nil || s.gateUSDT.db == nil {
		return nil, 0, gateUnavailable()
	}
	const scope = ` FROM gate_usdt_orders WHERE ($1::bigint = 0 OR user_id=$1) AND ($2::text='' OR ` + gateOrderStatusSQL + `=$2)`
	db := s.gateUSDT.db
	var total int64
	if err := db.QueryRowContext(ctx, `SELECT count(*)`+scope, userID, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := db.QueryContext(ctx, `SELECT `+gateOrderFields+scope+` ORDER BY created_at DESC, trade_no DESC LIMIT $3 OFFSET $4`, userID, status, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	orders := make([]GateUSDTOrder, 0, size)
	for rows.Next() {
		o, err := scanGateOrder(rows, admin, false)
		if err != nil {
			return nil, 0, err
		}
		orders = append(orders, *o)
	}
	return orders, total, rows.Err()
}

func (g *gateUSDTRuntime) scanHealthy(ctx context.Context) bool {
	var recent bool
	err := g.db.QueryRowContext(ctx, `SELECT last_success_at BETWEEN now()-interval '3 minutes' AND now()
		FROM gate_usdt_scan_state WHERE address=$1`, g.address).Scan(&recent)
	return err == nil && recent
}

func (s *PaymentService) CreateGateUSDTOrder(ctx context.Context, userID, amount int64) (*GateUSDTOrder, error) {
	if userID <= 0 || s.configService == nil || s.gateUSDT == nil || !s.gateUSDT.accept {
		return nil, infraerrors.Forbidden("GATE_USDT_DISABLED", "USDT deposits are disabled")
	}
	cfg, err := s.configService.GetPaymentConfig(ctx)
	if err != nil {
		return nil, err
	}
	enabled, minUSD, maxUSD := s.GateUSDTLimits(cfg)
	if !enabled {
		return nil, infraerrors.Forbidden("GATE_USDT_DISABLED", "USDT deposits are disabled")
	}
	if amount < minUSD || amount > maxUSD {
		return nil, infraerrors.BadRequest("INVALID_AMOUNT", "amount out of range")
	}
	g := s.gateUSDT
	// Only quote while transfers can actually be observed. Never hold a user
	// row lock while performing network I/O.
	if !g.scanHealthy(ctx) || g.wallet.Healthy(ctx) != nil {
		return nil, gateUnavailable()
	}
	return g.create(ctx, userID, amount, cfg.DailyLimit)
}

func (g *gateUSDTRuntime) create(ctx context.Context, userID, amount int64, dailyLimit float64) (*GateUSDTOrder, error) {
	tx, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var active bool
	err = tx.QueryRowContext(ctx, `SELECT status='active' AND deleted_at IS NULL FROM users WHERE id=$1 FOR UPDATE`, userID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
		return nil, infraerrors.Forbidden("USER_INACTIVE", "user account is disabled")
	}
	if err != nil {
		return nil, err
	}
	// This lookup and the limits below are serialized by the user row. A
	// retry after losing the create response must not get a different quote.
	old, err := scanGateOrder(tx.QueryRowContext(ctx, `SELECT `+gateOrderFields+` FROM gate_usdt_orders
		WHERE user_id=$1 AND completed_at IS NULL AND NOT `+gateSettledSQL+` AND review_tx_id IS NULL AND expires_at>now() LIMIT 1`, userID), false, true)
	if err == nil {
		if old.Amount == amount && old.Address == g.address {
			return old, nil
		}
		return nil, infraerrors.Conflict("GATE_USDT_PENDING", "you already have a pending USDT order")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	// Count even expired quotes against the rolling anti-abuse cap. Reserve
	// their USD amounts as well: an on-time deposit may still be in transit.
	var count, reserved int64
	if err := tx.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(credit_usd),0) FROM gate_usdt_orders
		WHERE user_id=$1 AND created_at >= now()-interval '24 hours'`, userID).Scan(&count, &reserved); err != nil {
		return nil, err
	}
	if count >= gateOrderLimit || (dailyLimit > 0 && float64(reserved+amount) > dailyLimit) {
		return nil, infraerrors.TooManyRequests("GATE_USDT_LIMIT", "USDT order limit reached")
	}
	// Different users requesting the same USD denomination must not race
	// the near-quote check. This two-key namespace is distinct from the sweep.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1196766036, $1::integer)`, amount); err != nil {
		return nil, err
	}
	for range 32 {
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return nil, err
		}
		tradeNo := "gu_" + hex.EncodeToString(id[:])
		tail, err := rand.Int(rand.Reader, big.NewInt(gateTailMax))
		if err != nil {
			return nil, err
		}
		pay := amount*gateMicros + 1 + tail.Int64()
		// Leave room for all tolerance modes, including across future config
		// changes. Historical quotes retain their exact unique reservation.
		o, err := scanGateOrder(tx.QueryRowContext(ctx, `INSERT INTO gate_usdt_orders
			(trade_no,user_id,credit_usd,pay_micros,address,tolerance,created_at,expires_at)
			SELECT $1,$2,$3,$4,$5,$6,date_trunc('second',now()),date_trunc('second',now())+interval '15 minutes'
			WHERE NOT EXISTS (SELECT 1 FROM gate_usdt_orders WHERE address=$5 AND expires_at>now()
				AND pay_micros BETWEEN $4::bigint-100 AND $4::bigint+100)
			ON CONFLICT DO NOTHING RETURNING `+gateOrderFields,
			tradeNo, userID, amount, pay, g.address, g.tolerance), false, true)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return o, nil
	}
	return nil, gateUnavailable()
}
