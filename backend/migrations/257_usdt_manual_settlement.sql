-- Let an administrator settle an underpaid, overpaid or late USDT order against
-- a recorded on-chain receipt. Automatic credits keep their original bounds.
ALTER TABLE gate_usdt_orders ADD COLUMN IF NOT EXISTS settled_by bigint;
ALTER TABLE gate_usdt_orders ADD COLUMN IF NOT EXISTS settled_micros bigint;

DO $$
DECLARE c text;
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint
        WHERE conrelid = 'gate_usdt_orders'::regclass AND conname = 'gate_usdt_orders_settlement') THEN
        RETURN;
    END IF;
    -- 255 left this constraint unnamed, so find it by its definition.
    FOR c IN SELECT conname FROM pg_constraint
        WHERE conrelid = 'gate_usdt_orders'::regclass AND contype = 'c'
          AND pg_get_constraintdef(oid) LIKE '%paid_at < expires_at%'
    LOOP
        EXECUTE format('ALTER TABLE gate_usdt_orders DROP CONSTRAINT %I', c);
    END LOOP;
    ALTER TABLE gate_usdt_orders ADD CONSTRAINT gate_usdt_orders_settlement CHECK (
        (tx_id IS NULL AND paid_micros IS NULL AND paid_at IS NULL AND completed_at IS NULL
            AND settled_by IS NULL AND settled_micros IS NULL)
        OR (tx_id IS NOT NULL AND paid_micros IS NOT NULL AND paid_at IS NOT NULL
            AND completed_at IS NOT NULL AND review_tx_id IS NULL AND paid_at >= created_at
            AND ((settled_by IS NULL AND settled_micros IS NULL
                    AND paid_micros BETWEEN pay_micros AND pay_micros + tolerance
                    AND paid_at < expires_at)
                OR (settled_by IS NOT NULL AND settled_micros IS NOT NULL AND settled_micros > 0)))
    );
END $$;
