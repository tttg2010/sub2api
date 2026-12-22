-- V1.2 Agent commission system (usmanta v2 代理商)
-- 相互独立于 user_affiliates 旧返利：代理按真实付费用量差价结算。
-- 所有金额以 NUMERIC(20,8) 存储，折扣率以基点（bp，1bp=0.01%）存储。

-- 1) 代理档案
CREATE TABLE IF NOT EXISTS agents (
    id                  BIGSERIAL PRIMARY KEY,
    user_id             BIGINT NOT NULL UNIQUE,
    name                VARCHAR(80) NOT NULL,
    status              VARCHAR(16) NOT NULL DEFAULT 'active',  -- active/paused/terminated
    contract_version    VARCHAR(40) NOT NULL DEFAULT 'v1',
    allow_min_rate_bp   INTEGER NOT NULL DEFAULT 3000,
    allow_max_rate_bp   INTEGER NOT NULL DEFAULT 10000,
    default_sale_rate_bp INTEGER NOT NULL DEFAULT 3500,
    contact             VARCHAR(255) NOT NULL DEFAULT '',
    payout_account      VARCHAR(500) NOT NULL DEFAULT '',  -- 脱敏备注
    payout_verified     BOOLEAN NOT NULL DEFAULT FALSE,
    notes               TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT agents_user_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE RESTRICT,
    CONSTRAINT agents_status_chk CHECK (status IN ('active','paused','terminated')),
    CONSTRAINT agents_rate_bounds_chk CHECK (
        allow_min_rate_bp >= 0 AND allow_max_rate_bp >= allow_min_rate_bp
        AND allow_max_rate_bp <= 100000
        AND default_sale_rate_bp BETWEEN allow_min_rate_bp AND allow_max_rate_bp
    )
);
CREATE INDEX IF NOT EXISTS agents_status_idx ON agents(status);

-- 2) 报价方案（offer），一个代理可以同时持有多条
CREATE TABLE IF NOT EXISTS agent_offers (
    id              BIGSERIAL PRIMARY KEY,
    agent_id        BIGINT NOT NULL,
    label           VARCHAR(80) NOT NULL,
    sale_rate_bp    INTEGER NOT NULL,
    base_rate_bp    INTEGER NOT NULL,          -- 快照代理底价；用于审计
    token_hash      CHAR(64) NOT NULL,         -- sha256(token)，令牌仅在创建返回一次
    status          VARCHAR(16) NOT NULL DEFAULT 'active',  -- active/revoked
    max_uses        INTEGER NOT NULL DEFAULT 0,  -- 0 表示不限
    used_count      INTEGER NOT NULL DEFAULT 0,
    expires_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT agent_offers_agent_fkey FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE,
    CONSTRAINT agent_offers_token_unique UNIQUE (token_hash),
    CONSTRAINT agent_offers_rates_chk CHECK (
        sale_rate_bp BETWEEN base_rate_bp AND 100000
        AND base_rate_bp >= 0
    ),
    CONSTRAINT agent_offers_status_chk CHECK (status IN ('active','revoked')),
    CONSTRAINT agent_offers_uses_chk CHECK (max_uses >= 0 AND used_count >= 0 AND (max_uses = 0 OR used_count <= max_uses))
);
CREATE INDEX IF NOT EXISTS agent_offers_agent_status_idx ON agent_offers(agent_id, status);

-- 3) 客户归属绑定
CREATE TABLE IF NOT EXISTS agent_bindings (
    id              BIGSERIAL PRIMARY KEY,
    customer_user_id BIGINT NOT NULL UNIQUE,
    agent_id        BIGINT NOT NULL,
    offer_id        BIGINT NOT NULL,
    sale_rate_bp    INTEGER NOT NULL,
    base_rate_bp    INTEGER NOT NULL,
    bound_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ended_at        TIMESTAMPTZ,
    source          VARCHAR(16) NOT NULL DEFAULT 'register',  -- register/manual
    CONSTRAINT agent_bindings_customer_fkey FOREIGN KEY (customer_user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT agent_bindings_agent_fkey FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE RESTRICT,
    CONSTRAINT agent_bindings_offer_fkey FOREIGN KEY (offer_id) REFERENCES agent_offers(id) ON DELETE RESTRICT,
    CONSTRAINT agent_bindings_rates_chk CHECK (sale_rate_bp >= base_rate_bp AND base_rate_bp >= 0)
);
CREATE INDEX IF NOT EXISTS agent_bindings_agent_idx ON agent_bindings(agent_id);

-- 4) 佣金事件：逐笔付费用量产生的计提/冲正记录
CREATE TABLE IF NOT EXISTS agent_commission_events (
    id              BIGSERIAL PRIMARY KEY,
    agent_id        BIGINT NOT NULL,
    customer_user_id BIGINT NOT NULL,
    binding_id      BIGINT,
    source_kind     VARCHAR(16) NOT NULL,     -- usage/reversal/adjustment
    source_key      VARCHAR(160) NOT NULL,    -- 幂等键：如 usage:{request_id}:{api_key_id}
    service_day     DATE NOT NULL,            -- Asia/Shanghai 业务日
    currency        VARCHAR(8) NOT NULL DEFAULT 'USD',
    list_amount     NUMERIC(20,8) NOT NULL DEFAULT 0,  -- 原价
    charged_amount  NUMERIC(20,8) NOT NULL DEFAULT 0,  -- 客户实扣
    base_amount     NUMERIC(20,8) NOT NULL DEFAULT 0,  -- 平台保留 = list * base_rate
    commission      NUMERIC(20,8) NOT NULL,            -- 可为负（冲正）
    sale_rate_bp    INTEGER NOT NULL,
    base_rate_bp    INTEGER NOT NULL,
    eligibility     VARCHAR(16) NOT NULL DEFAULT 'eligible',  -- eligible/held/excluded
    hold_reason     VARCHAR(80) NOT NULL DEFAULT '',
    posted_statement_id BIGINT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT agent_commission_events_agent_fkey FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE RESTRICT,
    CONSTRAINT agent_commission_events_source_unique UNIQUE (source_kind, source_key)
);
CREATE INDEX IF NOT EXISTS agent_commission_events_pending_idx
    ON agent_commission_events(service_day, agent_id)
    WHERE posted_statement_id IS NULL;
CREATE INDEX IF NOT EXISTS agent_commission_events_agent_day_idx
    ON agent_commission_events(agent_id, service_day);

-- 5) 日结单
CREATE TABLE IF NOT EXISTS agent_daily_statements (
    id              BIGSERIAL PRIMARY KEY,
    agent_id        BIGINT NOT NULL,
    service_day     DATE NOT NULL,
    currency        VARCHAR(8) NOT NULL DEFAULT 'USD',
    revision        INTEGER NOT NULL DEFAULT 1,
    event_count     INTEGER NOT NULL DEFAULT 0,
    gross_charged   NUMERIC(20,8) NOT NULL DEFAULT 0,
    base_total      NUMERIC(20,8) NOT NULL DEFAULT 0,
    commission_total NUMERIC(20,8) NOT NULL DEFAULT 0,
    adjustment_total NUMERIC(20,8) NOT NULL DEFAULT 0,
    net_total       NUMERIC(20,8) NOT NULL DEFAULT 0,
    status          VARCHAR(16) NOT NULL DEFAULT 'posted',  -- posted/voided
    posted_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT agent_daily_statements_agent_fkey FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE RESTRICT,
    CONSTRAINT agent_daily_statements_unique UNIQUE (agent_id, service_day, currency, revision)
);
CREATE INDEX IF NOT EXISTS agent_daily_statements_day_idx ON agent_daily_statements(service_day);

-- 6) 佣金钱包流水（只追加）
CREATE TABLE IF NOT EXISTS agent_wallet_entries (
    id              BIGSERIAL PRIMARY KEY,
    agent_id        BIGINT NOT NULL,
    currency        VARCHAR(8) NOT NULL DEFAULT 'USD',
    entry_type      VARCHAR(24) NOT NULL,     -- accrual/reversal/hold/release/payout
    business_key    VARCHAR(160) NOT NULL,    -- 幂等键
    reference_id    BIGINT,                   -- 关联结算单、提现单等
    available_delta NUMERIC(20,8) NOT NULL DEFAULT 0,
    held_delta      NUMERIC(20,8) NOT NULL DEFAULT 0,
    paid_delta      NUMERIC(20,8) NOT NULL DEFAULT 0,
    available_after NUMERIC(20,8) NOT NULL DEFAULT 0,
    held_after      NUMERIC(20,8) NOT NULL DEFAULT 0,
    paid_after      NUMERIC(20,8) NOT NULL DEFAULT 0,
    memo            VARCHAR(255) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT agent_wallet_entries_agent_fkey FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE RESTRICT,
    CONSTRAINT agent_wallet_entries_business_unique UNIQUE (agent_id, currency, business_key)
);
CREATE INDEX IF NOT EXISTS agent_wallet_entries_agent_time_idx
    ON agent_wallet_entries(agent_id, created_at DESC);

-- 代理钱包聚合（以流水为真相，这张表只做快照便于读取）
CREATE TABLE IF NOT EXISTS agent_wallet_balances (
    agent_id        BIGINT NOT NULL,
    currency        VARCHAR(8) NOT NULL DEFAULT 'USD',
    available       NUMERIC(20,8) NOT NULL DEFAULT 0,
    held            NUMERIC(20,8) NOT NULL DEFAULT 0,
    paid            NUMERIC(20,8) NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (agent_id, currency),
    CONSTRAINT agent_wallet_balances_agent_fkey FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE,
    CONSTRAINT agent_wallet_balances_nonneg_chk CHECK (available >= 0 AND held >= 0 AND paid >= 0)
);

-- 7) 提现工单（微信受理）
CREATE TABLE IF NOT EXISTS agent_withdrawals (
    id              BIGSERIAL PRIMARY KEY,
    ticket          VARCHAR(40) NOT NULL UNIQUE,  -- 客服登记内部编号，防重
    agent_id        BIGINT NOT NULL,
    currency        VARCHAR(8) NOT NULL DEFAULT 'USD',
    amount          NUMERIC(20,8) NOT NULL,
    state           VARCHAR(16) NOT NULL,     -- 待审核/待补件/暂缓/驳回/已撤回/批准待付/付款中/结果未知/已支付/确认未付
    external_ref    VARCHAR(80) NOT NULL DEFAULT '',  -- 已支付时的外部凭证号
    payout_memo     VARCHAR(500) NOT NULL DEFAULT '',
    created_by      VARCHAR(80) NOT NULL DEFAULT '',  -- 客服记录
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT agent_withdrawals_agent_fkey FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE RESTRICT,
    CONSTRAINT agent_withdrawals_amount_chk CHECK (amount > 0)
);
CREATE INDEX IF NOT EXISTS agent_withdrawals_agent_state_idx ON agent_withdrawals(agent_id, state);
CREATE INDEX IF NOT EXISTS agent_withdrawals_state_idx ON agent_withdrawals(state);

-- 已支付工单的外部凭证号唯一
CREATE UNIQUE INDEX IF NOT EXISTS agent_withdrawals_external_ref_unique
    ON agent_withdrawals(external_ref)
    WHERE external_ref <> '' AND state = '已支付';

-- 提现工单的状态变更事件（审计）
CREATE TABLE IF NOT EXISTS agent_withdrawal_events (
    id              BIGSERIAL PRIMARY KEY,
    withdrawal_id   BIGINT NOT NULL,
    from_state      VARCHAR(16) NOT NULL DEFAULT '',
    to_state        VARCHAR(16) NOT NULL,
    actor           VARCHAR(80) NOT NULL DEFAULT '',
    actor_role      VARCHAR(16) NOT NULL DEFAULT '',
    memo            VARCHAR(500) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT agent_withdrawal_events_fkey FOREIGN KEY (withdrawal_id) REFERENCES agent_withdrawals(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS agent_withdrawal_events_withdrawal_idx
    ON agent_withdrawal_events(withdrawal_id, created_at);

-- 8) 注册意向：收到邀请令牌后到真正注册之间的短期状态
CREATE TABLE IF NOT EXISTS agent_signup_intents (
    id              BIGSERIAL PRIMARY KEY,
    token_hash      CHAR(64) NOT NULL,
    offer_id        BIGINT NOT NULL,
    agent_id        BIGINT NOT NULL,
    intent_key      CHAR(64) NOT NULL UNIQUE,
    sale_rate_bp    INTEGER NOT NULL,
    base_rate_bp    INTEGER NOT NULL,
    status          VARCHAR(16) NOT NULL DEFAULT 'pending',  -- pending/consumed/expired
    consumed_user_id BIGINT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at      TIMESTAMPTZ NOT NULL,
    CONSTRAINT agent_signup_intents_offer_fkey FOREIGN KEY (offer_id) REFERENCES agent_offers(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS agent_signup_intents_token_idx ON agent_signup_intents(token_hash);
