-- Administrator settlements of underpaid, overpaid or late USDT orders. They
-- live in their own table because gate_usdt_orders only accepts completions
-- within the automatic matching bounds. Both keys prevent a second credit.
CREATE TABLE IF NOT EXISTS gate_usdt_settlements (
    trade_no        text PRIMARY KEY REFERENCES gate_usdt_orders(trade_no),
    tx_id           text NOT NULL UNIQUE REFERENCES gate_usdt_receipts(tx_id),
    paid_micros     bigint NOT NULL CHECK (paid_micros > 0),
    credited_micros bigint NOT NULL CHECK (credited_micros > 0),
    paid_at         timestamptz NOT NULL,
    settled_by      bigint NOT NULL,
    settled_at      timestamptz NOT NULL DEFAULT now()
);
