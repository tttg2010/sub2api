package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// agentCommissionRepository 用 ent 的 Tx 复用现有 withTx 机制，
// 同一事务内写扣费事实与佣金事件；非事务路径直接使用底层 *sql.DB。
type agentCommissionRepository struct {
	client       *dbent.Client
	db           *sql.DB
	settlementTx *sql.Tx
}

// NewAgentCommissionRepository 构造并注入到 wire。
func NewAgentCommissionRepository(client *dbent.Client, sqlDB *sql.DB) service.AgentCommissionRepository {
	return &agentCommissionRepository{client: client, db: sqlDB}
}

// execer 对 *sql.DB 和 *sql.Tx 的最小抽象，便于复用语句。
type agentExecer interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

func (r *agentCommissionRepository) exec(ctx context.Context) agentExecer {
	if tx := dbent.TxFromContext(ctx); tx != nil {
		// ent 的 Tx 之下，我们没法直接拿到原生 *sql.Tx，但本模块所有写入都走独立
		// 连接池即可——外部调用需保证 Tx 已经提交。为与现有同事务写入事实的需求
		// 对齐，参见 writeCommissionEventOnTx 直接接收 *sql.Tx。
		_ = tx
	}
	return r.db
}

// ============================= Agents ==========================================

func (r *agentCommissionRepository) CreateAgent(ctx context.Context, a *service.Agent) (*service.Agent, error) {
	row := r.db.QueryRowContext(ctx, `
INSERT INTO agents (user_id, name, status, contract_version, allow_min_rate_bp, allow_max_rate_bp, default_sale_rate_bp, contact, payout_account, payout_verified, notes)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
RETURNING id, created_at, updated_at
`, a.UserID, a.Name, a.Status, a.ContractVersion, a.AllowMinRateBp, a.AllowMaxRateBp, a.DefaultSaleRateBp, a.Contact, a.PayoutAccount, a.PayoutVerified, a.Notes)
	if err := row.Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt); err != nil {
		if isAgentUniqueViolation(err, "agents_user_id_key") {
			return nil, service.ErrAgentDuplicateUser
		}
		return nil, fmt.Errorf("create agent: %w", err)
	}
	// 同时建立钱包行，便于后续原子更新
	if _, err := r.db.ExecContext(ctx, `
INSERT INTO agent_wallet_balances (agent_id, currency) VALUES ($1,$2)
ON CONFLICT DO NOTHING
`, a.ID, service.AgentCommissionCurrencyUSD); err != nil {
		return nil, fmt.Errorf("init wallet: %w", err)
	}
	return a, nil
}

func (r *agentCommissionRepository) UpdateAgent(ctx context.Context, a *service.Agent) (*service.Agent, error) {
	res, err := r.db.ExecContext(ctx, `
UPDATE agents
   SET name = $2,
       status = $3,
       contract_version = $4,
       allow_min_rate_bp = $5,
       allow_max_rate_bp = $6,
       default_sale_rate_bp = $7,
       contact = $8,
       payout_account = $9,
       payout_verified = $10,
       notes = $11,
       updated_at = NOW()
 WHERE id = $1 AND updated_at = $12
`, a.ID, a.Name, a.Status, a.ContractVersion, a.AllowMinRateBp, a.AllowMaxRateBp, a.DefaultSaleRateBp, a.Contact, a.PayoutAccount, a.PayoutVerified, a.Notes, a.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("update agent: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, service.ErrAgentProfileConflict
	}
	return r.GetAgent(ctx, a.ID)
}

const agentSelectCols = `id, user_id, name, status, contract_version, allow_min_rate_bp, allow_max_rate_bp, default_sale_rate_bp, contact, payout_account, payout_verified, notes, created_at, updated_at`

func scanAgent(row interface{ Scan(...any) error }) (*service.Agent, error) {
	a := &service.Agent{}
	if err := row.Scan(&a.ID, &a.UserID, &a.Name, &a.Status, &a.ContractVersion,
		&a.AllowMinRateBp, &a.AllowMaxRateBp, &a.DefaultSaleRateBp, &a.Contact,
		&a.PayoutAccount, &a.PayoutVerified, &a.Notes, &a.CreatedAt, &a.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return a, nil
}

func (r *agentCommissionRepository) GetAgent(ctx context.Context, id int64) (*service.Agent, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+agentSelectCols+` FROM agents WHERE id = $1`, id)
	a, err := scanAgent(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrAgentNotFound
		}
		return nil, err
	}
	return a, nil
}

func (r *agentCommissionRepository) GetAgentByUserID(ctx context.Context, userID int64) (*service.Agent, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+agentSelectCols+` FROM agents WHERE user_id = $1`, userID)
	a, err := scanAgent(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrAgentNotFound
		}
		return nil, err
	}
	return a, nil
}

func (r *agentCommissionRepository) ListAgents(ctx context.Context, status string, page, pageSize int) ([]*service.Agent, int, error) {
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 20
	}
	if page <= 0 {
		page = 1
	}
	args := []any{pageSize, (page - 1) * pageSize}
	where := "TRUE"
	if status != "" {
		where = "status = $3"
		args = append(args, status)
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+agentSelectCols+` FROM agents WHERE `+where+` ORDER BY id DESC LIMIT $1 OFFSET $2`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]*service.Agent, 0)
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	var total int
	countArgs := []any{}
	countSQL := "SELECT COUNT(*) FROM agents"
	if status != "" {
		countSQL += " WHERE status = $1"
		countArgs = append(countArgs, status)
	}
	if err := r.db.QueryRowContext(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}
	return out, total, rows.Err()
}

// ============================= Offers =========================================

const offerSelectCols = `id, agent_id, label, sale_rate_bp, base_rate_bp, status, max_uses, used_count, expires_at, created_at, updated_at`

func scanOffer(row interface{ Scan(...any) error }) (*service.AgentOffer, error) {
	o := &service.AgentOffer{}
	var expires sql.NullTime
	if err := row.Scan(&o.ID, &o.AgentID, &o.Label, &o.SaleRateBp, &o.BaseRateBp, &o.Status,
		&o.MaxUses, &o.UsedCount, &expires, &o.CreatedAt, &o.UpdatedAt); err != nil {
		return nil, err
	}
	if expires.Valid {
		t := expires.Time
		o.ExpiresAt = &t
	}
	return o, nil
}

func (r *agentCommissionRepository) CreateOffer(ctx context.Context, o *service.AgentOffer, tokenHash string) (*service.AgentOffer, error) {
	var expires sql.NullTime
	if o.ExpiresAt != nil {
		expires = sql.NullTime{Time: *o.ExpiresAt, Valid: true}
	}
	row := r.db.QueryRowContext(ctx, `
INSERT INTO agent_offers (agent_id, label, sale_rate_bp, base_rate_bp, token_hash, status, max_uses, expires_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
RETURNING id, used_count, created_at, updated_at
`, o.AgentID, o.Label, o.SaleRateBp, o.BaseRateBp, tokenHash, o.Status, o.MaxUses, expires)
	if err := row.Scan(&o.ID, &o.UsedCount, &o.CreatedAt, &o.UpdatedAt); err != nil {
		if isAgentUniqueViolation(err, "agent_offers_token_unique") {
			return nil, fmt.Errorf("token collision, retry create: %w", err)
		}
		return nil, fmt.Errorf("create offer: %w", err)
	}
	return o, nil
}

func (r *agentCommissionRepository) RevokeOffer(ctx context.Context, agentID, offerID int64) error {
	res, err := r.db.ExecContext(ctx, `
UPDATE agent_offers SET status = 'revoked', updated_at = NOW()
 WHERE id = $1 AND agent_id = $2 AND status <> 'revoked'
`, offerID, agentID)
	if err != nil {
		return fmt.Errorf("revoke offer: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return service.ErrAgentOfferNotFound
	}
	return nil
}

func (r *agentCommissionRepository) GetOfferByTokenHash(ctx context.Context, tokenHash string) (*service.AgentOffer, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+offerSelectCols+` FROM agent_offers WHERE token_hash = $1`, tokenHash)
	o, err := scanOffer(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrAgentOfferNotFound
		}
		return nil, err
	}
	return o, nil
}

func (r *agentCommissionRepository) ListOffers(ctx context.Context, agentID int64) ([]*service.AgentOffer, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+offerSelectCols+` FROM agent_offers WHERE agent_id = $1 ORDER BY id DESC`, agentID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]*service.AgentOffer, 0)
	for rows.Next() {
		o, err := scanOffer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ============================= Intents & Bindings =============================

func (r *agentCommissionRepository) CreateSignupIntent(ctx context.Context, intent *service.AgentSignupIntent, offerID int64) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO agent_signup_intents (token_hash, offer_id, agent_id, intent_key, sale_rate_bp, base_rate_bp, status, expires_at)
VALUES (
  (SELECT token_hash FROM agent_offers WHERE id = $2),
  $2, $3, $1, $4, $5, 'pending', $6
)
`, intent.IntentKey, offerID, intent.AgentID, intent.SaleRateBp, intent.BaseRateBp, intent.ExpiresAt)
	if err != nil {
		return fmt.Errorf("create intent: %w", err)
	}
	return nil
}

func (r *agentCommissionRepository) ConsumeSignupIntent(ctx context.Context, intentKey string, customerUserID int64) (*service.AgentSignupIntent, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	intent := &service.AgentSignupIntent{IntentKey: intentKey}
	// 原子性：消费 intent + 增加 offer.used_count
	row := tx.QueryRowContext(ctx, `
UPDATE agent_signup_intents
   SET status = 'consumed', consumed_user_id = $2
 WHERE intent_key = $1 AND status = 'pending' AND expires_at > NOW()
RETURNING offer_id, agent_id, sale_rate_bp, base_rate_bp, expires_at
`, intentKey, customerUserID)
	if err := row.Scan(&intent.OfferID, &intent.AgentID, &intent.SaleRateBp, &intent.BaseRateBp, &intent.ExpiresAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrAgentIntentInvalid
		}
		return nil, err
	}
	// 在 offer 上扣一个 use（若 max_uses>0 时严格校验）
	res, err := tx.ExecContext(ctx, `
UPDATE agent_offers
   SET used_count = used_count + 1, updated_at = NOW()
 WHERE id = $1
   AND status = 'active'
   AND (max_uses = 0 OR used_count < max_uses)
`, intent.OfferID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, service.ErrAgentOfferExhausted
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return intent, nil
}

func (r *agentCommissionRepository) CreateBinding(ctx context.Context, b *service.AgentBinding) (*service.AgentBinding, error) {
	var endedAt sql.NullTime
	if b.EndedAt != nil {
		endedAt = sql.NullTime{Time: *b.EndedAt, Valid: true}
	}
	row := r.db.QueryRowContext(ctx, `
INSERT INTO agent_bindings (customer_user_id, agent_id, offer_id, sale_rate_bp, base_rate_bp, bound_at, ended_at, source)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
RETURNING id
`, b.CustomerUserID, b.AgentID, b.OfferID, b.SaleRateBp, b.BaseRateBp, b.BoundAt, endedAt, b.Source)
	if err := row.Scan(&b.ID); err != nil {
		if isAgentUniqueViolation(err, "agent_bindings_customer_user_id_key") {
			return nil, service.ErrAgentBindingExists
		}
		return nil, fmt.Errorf("create binding: %w", err)
	}
	return b, nil
}

func (r *agentCommissionRepository) GetBindingByCustomer(ctx context.Context, customerUserID int64) (*service.AgentBinding, error) {
	return r.getBinding(ctx, customerUserID, false)
}

func (r *agentCommissionRepository) GetBillingBinding(ctx context.Context, customerUserID int64) (*service.AgentBinding, error) {
	// Cheap candidate/gate precheck does not reference the new audit table:
	// disabled feature and unbound users retain the legacy path. The final read
	// still snapshots gate, binding rate and activation marker in ONE statement.
	var candidate bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS (
 SELECT 1 FROM agent_bindings b WHERE b.customer_user_id = $1 AND b.ended_at IS NULL
 AND (SELECT value FROM settings WHERE key = $2) = 'true')`, customerUserID, service.SettingKeyAgentCommissionEnabled).Scan(&candidate); err != nil {
		return nil, err
	}
	if !candidate {
		return nil, nil
	}
	b, err := r.getBinding(ctx, customerUserID, true)
	if errors.Is(err, service.ErrAgentBindingNotFound) {
		return nil, nil
	}
	return b, err
}

func (r *agentCommissionRepository) getBinding(ctx context.Context, customerUserID int64, billing bool) (*service.AgentBinding, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, customer_user_id, agent_id, offer_id, sale_rate_bp, base_rate_bp, bound_at, ended_at, source,
       EXISTS (SELECT 1 FROM agent_customer_rate_changes c WHERE c.binding_id = agent_bindings.id)
  FROM agent_bindings WHERE customer_user_id = $1
    AND (NOT $2 OR (ended_at IS NULL AND (SELECT value FROM settings WHERE key = $3) = 'true'))
`, customerUserID, billing, service.SettingKeyAgentCommissionEnabled)
	b := &service.AgentBinding{}
	var endedAt sql.NullTime
	if err := row.Scan(&b.ID, &b.CustomerUserID, &b.AgentID, &b.OfferID, &b.SaleRateBp,
		&b.BaseRateBp, &b.BoundAt, &endedAt, &b.Source, &b.CustomerRateManaged); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrAgentBindingNotFound
		}
		return nil, err
	}
	if endedAt.Valid {
		t := endedAt.Time
		b.EndedAt = &t
	}
	return b, nil
}

func (r *agentCommissionRepository) UpdateCustomerRate(ctx context.Context, in service.UpdateAgentCustomerRateInput) (*service.AgentCustomerRateResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// Bound lock waits so an abandoned customer edit cannot stall settings writes.
	if _, err := tx.ExecContext(ctx, `SET LOCAL lock_timeout = '2s'; SET LOCAL statement_timeout = '5s'`); err != nil {
		return nil, err
	}
	// Lock settings including
	// absent rows via a short table SHARE lock; concurrent admin upserts cannot
	// change the feature gate or floor between validation and commit.
	if _, err := tx.ExecContext(ctx, `LOCK TABLE settings IN SHARE MODE`); err != nil {
		return nil, err
	}
	var enabled string
	if err := tx.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = $1`, service.SettingKeyAgentCommissionEnabled).Scan(&enabled); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrAgentFeatureDisabled
		}
		return nil, err
	}
	if enabled != "true" {
		return nil, service.ErrAgentFeatureDisabled
	}
	globalBase := 3000
	var raw string
	err = tx.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = $1`, service.SettingKeyAgentDefaultBaseRateBp).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if v, parseErr := strconv.Atoi(strings.TrimSpace(raw)); parseErr == nil && v >= 0 && v <= service.AgentDiscountRateMax {
		globalBase = v
	}
	a, err := scanAgent(tx.QueryRowContext(ctx, `SELECT `+agentSelectCols+` FROM agents WHERE user_id = $1 FOR UPDATE`, in.ActorUserID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrAgentNotFound
	}
	if err != nil {
		return nil, err
	}
	b := &service.AgentBinding{}
	var ended sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT id, customer_user_id, agent_id, sale_rate_bp, base_rate_bp, source, ended_at,
 EXISTS (SELECT 1 FROM agent_customer_rate_changes c WHERE c.binding_id = agent_bindings.id)
 FROM agent_bindings WHERE customer_user_id = $1 AND agent_id = $2 FOR UPDATE`, in.CustomerUserID, a.ID).
		Scan(&b.ID, &b.CustomerUserID, &b.AgentID, &b.SaleRateBp, &b.BaseRateBp, &b.Source, &ended, &b.CustomerRateManaged)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrAgentBindingNotFound
	}
	if err != nil {
		return nil, err
	}
	if ended.Valid {
		b.EndedAt = &ended.Time
	}
	if err := service.ValidateAgentCustomerRate(a, b, globalBase, in); err != nil {
		return nil, err
	}
	lo, hi := service.AgentCustomerRateBounds(a, globalBase, b.BaseRateBp)
	result := &service.AgentCustomerRateResult{CustomerRateManaged: true, CustomerUserID: b.CustomerUserID, SaleRateBp: in.SaleRateBp, PreviousSaleRateBp: b.SaleRateBp, EffectiveMinRateBp: lo, EffectiveMaxRateBp: hi}
	if b.CustomerRateManaged && b.SaleRateBp == in.SaleRateBp {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return result, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent_bindings SET sale_rate_bp = $2 WHERE id = $1`, b.ID, in.SaleRateBp); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO agent_customer_rate_changes
 (binding_id, agent_id, customer_user_id, actor_user_id, old_sale_rate_bp, new_sale_rate_bp,
 effective_min_rate_bp, effective_max_rate_bp, global_base_rate_bp, binding_base_rate_bp)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, b.ID, a.ID, b.CustomerUserID, in.ActorUserID, b.SaleRateBp, in.SaleRateBp, lo, hi, globalBase, b.BaseRateBp); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// ============================= Commission events & statements =================

func (r *agentCommissionRepository) InsertCommissionEvent(ctx context.Context, ev *service.CommissionEvent) (bool, error) {
	var bindingID sql.NullInt64
	if ev.BindingID != nil {
		bindingID = sql.NullInt64{Int64: *ev.BindingID, Valid: true}
	}
	row := r.db.QueryRowContext(ctx, `
INSERT INTO agent_commission_events (
  agent_id, customer_user_id, binding_id, source_kind, source_key, service_day, currency,
  list_amount, charged_amount, base_amount, commission, sale_rate_bp, base_rate_bp,
  eligibility, hold_reason
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
ON CONFLICT (source_kind, source_key) DO NOTHING
RETURNING id
`, ev.AgentID, ev.CustomerUserID, bindingID, ev.SourceKind, ev.SourceKey, ev.ServiceDay,
		ev.Currency, ev.ListAmount, ev.ChargedAmount, ev.BaseAmount, ev.Commission,
		ev.SaleRateBp, ev.BaseRateBp, ev.Eligibility, ev.HoldReason)
	if err := row.Scan(&ev.ID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("insert commission event: %w", err)
	}
	return true, nil
}

const commissionEventSelectCols = `id, agent_id, customer_user_id, binding_id, source_kind, source_key, service_day, currency,
list_amount, charged_amount, base_amount, commission, sale_rate_bp, base_rate_bp,
eligibility, hold_reason, posted_statement_id, created_at`

func scanCommissionEvent(row interface{ Scan(...any) error }) (*service.CommissionEvent, error) {
	ev := &service.CommissionEvent{}
	var bindingID sql.NullInt64
	var posted sql.NullInt64
	if err := row.Scan(&ev.ID, &ev.AgentID, &ev.CustomerUserID, &bindingID, &ev.SourceKind,
		&ev.SourceKey, &ev.ServiceDay, &ev.Currency, &ev.ListAmount, &ev.ChargedAmount,
		&ev.BaseAmount, &ev.Commission, &ev.SaleRateBp, &ev.BaseRateBp, &ev.Eligibility,
		&ev.HoldReason, &posted, &ev.CreatedAt); err != nil {
		return nil, err
	}
	if bindingID.Valid {
		v := bindingID.Int64
		ev.BindingID = &v
	}
	if posted.Valid {
		v := posted.Int64
		ev.PostedStatementID = &v
	}
	return ev, nil
}

func (r *agentCommissionRepository) ListPendingEvents(ctx context.Context, serviceDay time.Time) ([]*service.CommissionEvent, error) {
	rows, err := r.settlementDB().QueryContext(ctx,
		`SELECT `+commissionEventSelectCols+`
   FROM agent_commission_events
  WHERE service_day = $1 AND posted_statement_id IS NULL
  ORDER BY id`, serviceDay.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]*service.CommissionEvent, 0)
	for rows.Next() {
		ev, err := scanCommissionEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// ListRecentEventsByAgent 返回某代理在指定时间窗内的佣金事件，按 created_at 倒序。
// 用于代理工作台的「近 N 分钟实时佣金」卡片；同时覆盖已入账、待入账、冲正、排除等状态，
// 由上层根据 eligibility / posted_statement_id 判断展示色。
func (r *agentCommissionRepository) ListRecentEventsByAgent(ctx context.Context, agentID int64, since time.Time, limit int) ([]*service.CommissionEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+commissionEventSelectCols+`
   FROM agent_commission_events
  WHERE agent_id = $1 AND created_at >= $2
  ORDER BY id DESC
  LIMIT $3`, agentID, since, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]*service.CommissionEvent, 0)
	for rows.Next() {
		ev, err := scanCommissionEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (r *agentCommissionRepository) MarkEventsPosted(ctx context.Context, statementID int64, eventIDs []int64) error {
	if len(eventIDs) == 0 {
		return nil
	}
	result, err := r.settlementDB().ExecContext(ctx, `
UPDATE agent_commission_events
   SET posted_statement_id = $1
 WHERE id = ANY($2) AND posted_statement_id IS NULL
`, statementID, pq.Array(eventIDs))
	if err != nil {
		return fmt.Errorf("mark events posted: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != int64(len(eventIDs)) {
		return fmt.Errorf("mark events posted: expected %d events, claimed %d", len(eventIDs), n)
	}
	return nil
}

func (r *agentCommissionRepository) CreateStatement(ctx context.Context, s *service.AgentStatementSummary, walletBusinessKey, memo string) (*service.AgentStatementSummary, error) {
	if r.settlementTx != nil {
		return createAgentStatementTx(ctx, r.settlementTx, s, walletBusinessKey, memo)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	created, err := createAgentStatementTx(ctx, tx, s, walletBusinessKey, memo)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return created, nil
}

func createAgentStatementTx(ctx context.Context, tx *sql.Tx, s *service.AgentStatementSummary, walletBusinessKey, memo string) (*service.AgentStatementSummary, error) {
	row := tx.QueryRowContext(ctx, `
INSERT INTO agent_daily_statements
  (agent_id, service_day, currency, revision, event_count, gross_charged, base_total, commission_total, adjustment_total, net_total, status, posted_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NOW())
RETURNING id, posted_at
`, s.AgentID, s.ServiceDay, s.Currency, s.Revision, s.EventCount, s.GrossCharged,
		s.BaseTotal, s.CommissionTotal, s.AdjustmentTotal, s.NetTotal, s.Status)
	if err := row.Scan(&s.ID, &s.PostedAt); err != nil {
		return nil, fmt.Errorf("create statement: %w", err)
	}
	if err := applyWalletMutationTx(ctx, tx, service.WalletMutation{
		AgentID:        s.AgentID,
		Currency:       s.Currency,
		EntryType:      "accrual",
		BusinessKey:    walletBusinessKey,
		ReferenceID:    &s.ID,
		AvailableDelta: s.NetTotal,
		Memo:           memo,
	}); err != nil {
		return nil, err
	}
	return s, nil
}

func (r *agentCommissionRepository) NextStatementRevision(ctx context.Context, agentID int64, serviceDay time.Time, currency string) (int, error) {
	var max sql.NullInt64
	err := r.settlementDB().QueryRowContext(ctx, `
SELECT MAX(revision) FROM agent_daily_statements
 WHERE agent_id = $1 AND service_day = $2 AND currency = $3
`, agentID, serviceDay, currency).Scan(&max)
	if err != nil {
		return 0, err
	}
	if !max.Valid {
		return 1, nil
	}
	return int(max.Int64) + 1, nil
}

func (r *agentCommissionRepository) ListStatementsByAgent(ctx context.Context, agentID int64, page, pageSize int) ([]*service.AgentStatementSummary, int, error) {
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 20
	}
	if page <= 0 {
		page = 1
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT id, agent_id, service_day, currency, revision, event_count,
       gross_charged, base_total, commission_total, adjustment_total, net_total,
       status, posted_at
  FROM agent_daily_statements
 WHERE agent_id = $1
 ORDER BY service_day DESC, revision DESC
 LIMIT $2 OFFSET $3`, agentID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]*service.AgentStatementSummary, 0)
	for rows.Next() {
		s := &service.AgentStatementSummary{}
		if err := rows.Scan(&s.ID, &s.AgentID, &s.ServiceDay, &s.Currency, &s.Revision, &s.EventCount,
			&s.GrossCharged, &s.BaseTotal, &s.CommissionTotal, &s.AdjustmentTotal, &s.NetTotal,
			&s.Status, &s.PostedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, s)
	}
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_daily_statements WHERE agent_id = $1`, agentID).Scan(&total); err != nil {
		return nil, 0, err
	}
	return out, total, rows.Err()
}

// ============================= Wallet =========================================

// applyWalletMutationTx 在给定事务里把一次钱包变更写入流水并更新聚合。
// 业务键重复时视为成功（不再累加），保证幂等。
func applyWalletMutationTx(ctx context.Context, tx *sql.Tx, m service.WalletMutation) error {
	var refID sql.NullInt64
	if m.ReferenceID != nil {
		refID = sql.NullInt64{Int64: *m.ReferenceID, Valid: true}
	}
	// 幂等：如果已经存在同一个 (agent, currency, business_key)，跳过
	var exists bool
	if err := tx.QueryRowContext(ctx, `
SELECT EXISTS (
  SELECT 1 FROM agent_wallet_entries
  WHERE agent_id = $1 AND currency = $2 AND business_key = $3
)`, m.AgentID, m.Currency, m.BusinessKey).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	// 读取当前聚合（行锁）
	var avail, held, paid float64
	if _, err := tx.ExecContext(ctx, `
INSERT INTO agent_wallet_balances (agent_id, currency) VALUES ($1,$2)
ON CONFLICT (agent_id, currency) DO NOTHING
`, m.AgentID, m.Currency); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `
SELECT available, held, paid FROM agent_wallet_balances
 WHERE agent_id = $1 AND currency = $2
 FOR UPDATE
`, m.AgentID, m.Currency).Scan(&avail, &held, &paid); err != nil {
		return err
	}
	newAvail := avail + m.AvailableDelta
	newHeld := held + m.HeldDelta
	newPaid := paid + m.PaidDelta
	if newAvail < 0 {
		return service.ErrWithdrawalNoBalance
	}
	if newHeld < 0 {
		newHeld = 0
	}
	if newPaid < 0 {
		newPaid = 0
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE agent_wallet_balances
   SET available = $3, held = $4, paid = $5, updated_at = NOW()
 WHERE agent_id = $1 AND currency = $2
`, m.AgentID, m.Currency, newAvail, newHeld, newPaid); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO agent_wallet_entries
  (agent_id, currency, entry_type, business_key, reference_id,
   available_delta, held_delta, paid_delta,
   available_after, held_after, paid_after, memo)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
`, m.AgentID, m.Currency, m.EntryType, m.BusinessKey, refID,
		m.AvailableDelta, m.HeldDelta, m.PaidDelta,
		newAvail, newHeld, newPaid, m.Memo); err != nil {
		return err
	}
	return nil
}

func (r *agentCommissionRepository) ApplyWalletMutation(ctx context.Context, m service.WalletMutation) (*service.AgentWallet, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := applyWalletMutationTx(ctx, tx, m); err != nil {
		return nil, err
	}
	w := &service.AgentWallet{AgentID: m.AgentID, Currency: m.Currency}
	if err := tx.QueryRowContext(ctx, `
SELECT available, held, paid, updated_at FROM agent_wallet_balances
 WHERE agent_id = $1 AND currency = $2
`, m.AgentID, m.Currency).Scan(&w.Available, &w.Held, &w.Paid, &w.UpdatedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return w, nil
}

func (r *agentCommissionRepository) GetWallet(ctx context.Context, agentID int64, currency string) (*service.AgentWallet, error) {
	w := &service.AgentWallet{AgentID: agentID, Currency: currency}
	row := r.db.QueryRowContext(ctx, `
SELECT available, held, paid, updated_at FROM agent_wallet_balances
 WHERE agent_id = $1 AND currency = $2
`, agentID, currency)
	if err := row.Scan(&w.Available, &w.Held, &w.Paid, &w.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			w.UpdatedAt = time.Now()
			return w, nil
		}
		return nil, err
	}
	return w, nil
}

// ============================= Withdrawals ===================================

func (r *agentCommissionRepository) CreateWithdrawal(ctx context.Context, w *service.WithdrawalTicket) (*service.WithdrawalTicket, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	row := tx.QueryRowContext(ctx, `
INSERT INTO agent_withdrawals (ticket, agent_id, currency, amount, state, external_ref, payout_memo, created_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
RETURNING id, created_at, updated_at
`, w.Ticket, w.AgentID, w.Currency, w.Amount, w.State, w.ExternalRef, w.PayoutMemo, w.CreatedBy)
	if err := row.Scan(&w.ID, &w.CreatedAt, &w.UpdatedAt); err != nil {
		if isAgentUniqueViolation(err, "agent_withdrawals_ticket_key") {
			return nil, service.ErrWithdrawalTicketTaken
		}
		return nil, fmt.Errorf("create withdrawal: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO agent_withdrawal_events (withdrawal_id, from_state, to_state, actor, actor_role, memo)
VALUES ($1, '', $2, $3, 'intake', '')
`, w.ID, w.State, w.CreatedBy); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return w, nil
}

func (r *agentCommissionRepository) GetWithdrawal(ctx context.Context, id int64) (*service.WithdrawalTicket, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, ticket, agent_id, currency, amount, state, external_ref, payout_memo, created_by, created_at, updated_at
  FROM agent_withdrawals WHERE id = $1`, id)
	w := &service.WithdrawalTicket{}
	if err := row.Scan(&w.ID, &w.Ticket, &w.AgentID, &w.Currency, &w.Amount, &w.State,
		&w.ExternalRef, &w.PayoutMemo, &w.CreatedBy, &w.CreatedAt, &w.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrWithdrawalNotFound
		}
		return nil, err
	}
	return w, nil
}

func (r *agentCommissionRepository) GetWithdrawalByTicket(ctx context.Context, ticket string) (*service.WithdrawalTicket, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, ticket, agent_id, currency, amount, state, external_ref, payout_memo, created_by, created_at, updated_at
  FROM agent_withdrawals WHERE ticket = $1`, ticket)
	w := &service.WithdrawalTicket{}
	if err := row.Scan(&w.ID, &w.Ticket, &w.AgentID, &w.Currency, &w.Amount, &w.State,
		&w.ExternalRef, &w.PayoutMemo, &w.CreatedBy, &w.CreatedAt, &w.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrWithdrawalNotFound
		}
		return nil, err
	}
	return w, nil
}

func (r *agentCommissionRepository) ListWithdrawals(ctx context.Context, f service.WithdrawalFilter) ([]*service.WithdrawalTicket, int, error) {
	if f.PageSize <= 0 || f.PageSize > 500 {
		f.PageSize = 20
	}
	if f.Page <= 0 {
		f.Page = 1
	}
	// 分两组参数：filterArgs 只带 WHERE 条件（给 COUNT），
	// listArgs 在 filterArgs 后追加 LIMIT/OFFSET，占位符以当前长度 +1 递增。
	// 这样 COUNT 不会出现 $3/$4 悬空而列表仍能复用同一组条件。
	filterArgs := []any{}
	conds := []string{}
	if f.AgentID > 0 {
		filterArgs = append(filterArgs, f.AgentID)
		conds = append(conds, fmt.Sprintf("agent_id = $%d", len(filterArgs)))
	}
	if f.State != "" {
		filterArgs = append(filterArgs, f.State)
		conds = append(conds, fmt.Sprintf("state = $%d", len(filterArgs)))
	}
	where := "TRUE"
	if len(conds) > 0 {
		where = strings.Join(conds, " AND ")
	}
	listArgs := append([]any{}, filterArgs...)
	listArgs = append(listArgs, f.PageSize, (f.Page-1)*f.PageSize)
	limitPos := fmt.Sprintf("$%d", len(filterArgs)+1)
	offsetPos := fmt.Sprintf("$%d", len(filterArgs)+2)

	rows, err := r.db.QueryContext(ctx,
		`SELECT id, ticket, agent_id, currency, amount, state, external_ref, payout_memo, created_by, created_at, updated_at
       FROM agent_withdrawals WHERE `+where+`
      ORDER BY id DESC LIMIT `+limitPos+` OFFSET `+offsetPos, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]*service.WithdrawalTicket, 0)
	for rows.Next() {
		w := &service.WithdrawalTicket{}
		if err := rows.Scan(&w.ID, &w.Ticket, &w.AgentID, &w.Currency, &w.Amount, &w.State,
			&w.ExternalRef, &w.PayoutMemo, &w.CreatedBy, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, w)
	}
	var total int
	countSQL := `SELECT COUNT(*) FROM agent_withdrawals WHERE ` + where
	if err := r.db.QueryRowContext(ctx, countSQL, filterArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}
	return out, total, rows.Err()
}

func (r *agentCommissionRepository) TransitionWithdrawal(ctx context.Context, cmd service.WithdrawalTransitionCmd) (*service.WithdrawalTicket, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// 行锁读取工单
	w := &service.WithdrawalTicket{}
	row := tx.QueryRowContext(ctx, `
SELECT id, ticket, agent_id, currency, amount, state, external_ref, payout_memo, created_by, created_at, updated_at
  FROM agent_withdrawals WHERE id = $1 FOR UPDATE`, cmd.WithdrawalID)
	if err := row.Scan(&w.ID, &w.Ticket, &w.AgentID, &w.Currency, &w.Amount, &w.State,
		&w.ExternalRef, &w.PayoutMemo, &w.CreatedBy, &w.CreatedAt, &w.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrWithdrawalNotFound
		}
		return nil, err
	}
	if w.State != cmd.FromState {
		return nil, service.ErrWithdrawalStateInvalid
	}
	// 钱包联动
	prevHold := isHoldStateString(cmd.FromState)
	nowHold := isHoldStateString(cmd.ToState)
	businessKey := fmt.Sprintf("withdraw:%d:%s", w.ID, cmd.ToState)
	var mutation *service.WalletMutation
	switch {
	case !prevHold && nowHold:
		mutation = &service.WalletMutation{
			AgentID: w.AgentID, Currency: w.Currency, EntryType: "hold",
			BusinessKey: businessKey, ReferenceID: &w.ID,
			AvailableDelta: -w.Amount, HeldDelta: w.Amount, Memo: cmd.Memo,
		}
	case prevHold && !nowHold && cmd.ToState == service.WithdrawalStatePaid:
		mutation = &service.WalletMutation{
			AgentID: w.AgentID, Currency: w.Currency, EntryType: "payout",
			BusinessKey: businessKey, ReferenceID: &w.ID,
			HeldDelta: -w.Amount, PaidDelta: w.Amount, Memo: cmd.Memo,
		}
	case prevHold && !nowHold:
		mutation = &service.WalletMutation{
			AgentID: w.AgentID, Currency: w.Currency, EntryType: "release",
			BusinessKey: businessKey, ReferenceID: &w.ID,
			AvailableDelta: w.Amount, HeldDelta: -w.Amount, Memo: cmd.Memo,
		}
	}
	if mutation != nil {
		if err := applyWalletMutationTx(ctx, tx, *mutation); err != nil {
			return nil, err
		}
	}
	// 更新状态
	extRef := cmd.ExternalRef
	if _, err := tx.ExecContext(ctx, `
UPDATE agent_withdrawals SET state = $2, external_ref = COALESCE(NULLIF($3,''), external_ref), updated_at = NOW()
 WHERE id = $1`, w.ID, cmd.ToState, extRef); err != nil {
		if isAgentUniqueViolation(err, "agent_withdrawals_external_ref_unique") {
			return nil, service.ErrWithdrawalDuplicateRef
		}
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO agent_withdrawal_events (withdrawal_id, from_state, to_state, actor, actor_role, memo)
VALUES ($1,$2,$3,$4,$5,$6)
`, w.ID, cmd.FromState, cmd.ToState, cmd.Actor, cmd.ActorRole, cmd.Memo); err != nil {
		return nil, err
	}
	w.State = cmd.ToState
	if extRef != "" {
		w.ExternalRef = extRef
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return w, nil
}

func (r *agentCommissionRepository) ListWithdrawalEvents(ctx context.Context, withdrawalID int64) ([]*service.WithdrawalEvent, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT id, withdrawal_id, from_state, to_state, actor, actor_role, memo, created_at
  FROM agent_withdrawal_events WHERE withdrawal_id = $1 ORDER BY id`, withdrawalID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]*service.WithdrawalEvent, 0)
	for rows.Next() {
		ev := &service.WithdrawalEvent{}
		if err := rows.Scan(&ev.ID, &ev.WithdrawalID, &ev.FromState, &ev.ToState,
			&ev.Actor, &ev.ActorRole, &ev.Memo, &ev.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (r *agentCommissionRepository) ListAgentCustomers(ctx context.Context, agentID int64, page, pageSize int) ([]*service.AgentCustomerSummary, int, error) {
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 20
	}
	if page <= 0 {
		page = 1
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT b.customer_user_id,
       COALESCE(u.email, ''),
       COALESCE(o.label, ''),
       b.bound_at,
        b.sale_rate_bp,
        b.base_rate_bp, b.source, b.ended_at,
        EXISTS (SELECT 1 FROM agent_customer_rate_changes c WHERE c.binding_id = b.id),
       COALESCE(SUM(e.charged_amount), 0)::double precision,
       COALESCE(SUM(e.commission), 0)::double precision
  FROM agent_bindings b
  JOIN agent_offers o ON o.id = b.offer_id
  LEFT JOIN users u ON u.id = b.customer_user_id
  LEFT JOIN agent_commission_events e ON e.agent_id = b.agent_id AND e.customer_user_id = b.customer_user_id
 WHERE b.agent_id = $1
 GROUP BY b.id, b.customer_user_id, u.email, o.label, b.bound_at, b.sale_rate_bp, b.base_rate_bp, b.source, b.ended_at
 ORDER BY b.customer_user_id
 LIMIT $2 OFFSET $3
`, agentID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]*service.AgentCustomerSummary, 0)
	for rows.Next() {
		cs := &service.AgentCustomerSummary{}
		if err := rows.Scan(&cs.CustomerUserID, &cs.MaskedEmail, &cs.OfferLabel,
			&cs.BoundAt, &cs.SaleRateBp, &cs.BaseRateBp, &cs.Source, &cs.EndedAt, &cs.CustomerRateManaged, &cs.ChargedTotal, &cs.CommissionTotal); err != nil {
			return nil, 0, err
		}
		cs.MaskedEmail = maskEmail(cs.MaskedEmail)
		out = append(out, cs)
	}
	var total int
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM agent_bindings WHERE agent_id = $1`, agentID).Scan(&total); err != nil {
		return nil, 0, err
	}
	return out, total, rows.Err()
}

// ============================= Helpers =======================================

func isHoldStateString(state string) bool {
	_, ok := service.WithdrawalHoldStates[state]
	return ok
}

// isAgentUniqueViolation 判定 Postgres 23505 错误是否匹配某个唯一索引/约束名。
// name 支持 constraint 名和索引名；空串则匹配任意 unique_violation。
func isAgentUniqueViolation(err error, name string) bool {
	var pe *pq.Error
	if !errors.As(err, &pe) {
		return false
	}
	if pe.Code != "23505" {
		return false
	}
	if name == "" {
		return true
	}
	return pe.Constraint == name || strings.Contains(pe.Message, name)
}

// maskEmail 保留邮箱首字母与域名。生产可换成更严格的脱敏。
func maskEmail(email string) string {
	if email == "" {
		return ""
	}
	at := strings.IndexByte(email, '@')
	if at < 0 {
		if len(email) <= 2 {
			return "***"
		}
		return email[:1] + "***" + email[len(email)-1:]
	}
	local := email[:at]
	domain := email[at:]
	if len(local) <= 2 {
		return "***" + domain
	}
	return local[:1] + "***" + local[len(local)-1:] + domain
}
