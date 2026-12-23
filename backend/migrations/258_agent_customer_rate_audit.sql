-- Additive audit only. Never rewrite usage, commission events, offers or base snapshots.
CREATE TABLE IF NOT EXISTS agent_customer_rate_changes (
    id BIGSERIAL PRIMARY KEY,
    binding_id BIGINT NOT NULL REFERENCES agent_bindings(id) ON DELETE RESTRICT,
    agent_id BIGINT NOT NULL REFERENCES agents(id) ON DELETE RESTRICT,
    customer_user_id BIGINT NOT NULL,
    actor_user_id BIGINT NOT NULL,
    old_sale_rate_bp INTEGER NOT NULL,
    new_sale_rate_bp INTEGER NOT NULL CHECK (new_sale_rate_bp BETWEEN 1 AND 10000),
    effective_min_rate_bp INTEGER NOT NULL,
    effective_max_rate_bp INTEGER NOT NULL,
    global_base_rate_bp INTEGER NOT NULL,
    binding_base_rate_bp INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS agent_customer_rate_changes_binding_idx
    ON agent_customer_rate_changes(binding_id, id);
