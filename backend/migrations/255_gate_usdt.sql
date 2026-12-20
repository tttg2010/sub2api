-- Gate account deposits are not gateway callbacks. Never round a TRC20
-- quote to payment_orders.pay_amount (two decimals), or reuse a quote.
CREATE TABLE IF NOT EXISTS gate_usdt_orders (
    trade_no       text PRIMARY KEY CHECK (trade_no ~ '^gu_[0-9a-f]{32}$'),
    user_id        bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    credit_usd     bigint NOT NULL CHECK (credit_usd BETWEEN 1 AND 100000),
    pay_micros     bigint NOT NULL UNIQUE,
    address        text NOT NULL CHECK (address ~ '^T[1-9A-HJ-NP-Za-km-z]{33}$'),
    tolerance      smallint NOT NULL CHECK (tolerance IN (0,100)),
    created_at     timestamptz NOT NULL,
    expires_at     timestamptz NOT NULL,
    tx_id          text UNIQUE CHECK (tx_id ~ '^[0-9a-f]{64}$'),
    paid_micros    bigint,
    paid_at        timestamptz,
    completed_at   timestamptz,
    review_tx_id   text CHECK (review_tx_id ~ '^[0-9a-f]{64}$'),
    review_reason  text,
    CHECK (pay_micros - credit_usd * 1000000 BETWEEN 1 AND 99999),
    CHECK (expires_at = created_at + interval '15 minutes'),
    CHECK ((review_tx_id IS NULL) = (review_reason IS NULL)),
    CHECK ((tx_id IS NULL AND paid_micros IS NULL AND paid_at IS NULL AND completed_at IS NULL)
        OR (tx_id IS NOT NULL AND paid_micros IS NOT NULL AND paid_at IS NOT NULL
            AND completed_at IS NOT NULL AND review_tx_id IS NULL
            AND paid_micros BETWEEN pay_micros AND pay_micros + tolerance
            AND paid_at >= created_at AND paid_at < expires_at))
);
CREATE INDEX IF NOT EXISTS gate_usdt_user_time ON gate_usdt_orders (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS gate_usdt_created ON gate_usdt_orders (created_at DESC);

-- Immutable receipt ledger for the pinned address, including unallocated
-- transfers. The primary key arbitrates all competing claims on a TxID.
CREATE TABLE IF NOT EXISTS gate_usdt_receipts (
    tx_id          text PRIMARY KEY CHECK (tx_id ~ '^[0-9a-f]{64}$'),
    address        text NOT NULL,
    paid_micros    bigint NOT NULL CHECK (paid_micros > 0),
    deposit_at     timestamptz NOT NULL,
    gate_status    text NOT NULL CHECK (gate_status IN ('DONE','DEP_CREDITED')),
    trade_no       text REFERENCES gate_usdt_orders(trade_no),
    outcome        text NOT NULL,
    recorded_at    timestamptz NOT NULL DEFAULT now(),
    CHECK (outcome <> 'COMPLETED' OR (trade_no IS NOT NULL AND gate_status = 'DONE'))
);
CREATE INDEX IF NOT EXISTS gate_usdt_receipt_review ON gate_usdt_receipts (recorded_at DESC) WHERE outcome <> 'COMPLETED';

-- Shared heartbeat: a web instance may accept orders only while the
-- independent scanner can read the account's private deposit history.
CREATE TABLE IF NOT EXISTS gate_usdt_scan_state (
    address         text PRIMARY KEY,
    last_success_at timestamptz NOT NULL
);
