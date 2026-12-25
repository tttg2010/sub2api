-- Append-only account outcomes, independent of account credentials and gateway traffic.
CREATE TABLE IF NOT EXISTS oauth_renewal_cycles (
    id UUID PRIMARY KEY,
    started_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    deadline_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'running',
    total_accounts INTEGER NOT NULL,
    oauth_accounts INTEGER NOT NULL,
    error_accounts INTEGER NOT NULL,
    worker TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS oauth_renewal_cycles_time_idx ON oauth_renewal_cycles(started_at DESC, id);
CREATE TABLE IF NOT EXISTS oauth_renewal_entries (
    cycle_id UUID NOT NULL REFERENCES oauth_renewal_cycles(id) ON DELETE CASCADE,
    account_id BIGINT NOT NULL,
    account_name TEXT NOT NULL,
    platform TEXT NOT NULL,
    status TEXT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    old_expires_at TIMESTAMPTZ,
    new_expires_at TIMESTAMPTZ,
    reason TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (cycle_id, account_id)
);
CREATE INDEX IF NOT EXISTS oauth_renewal_entries_time_idx ON oauth_renewal_entries(started_at DESC);
CREATE INDEX IF NOT EXISTS oauth_renewal_entries_account_idx ON oauth_renewal_entries(account_id, started_at DESC);
