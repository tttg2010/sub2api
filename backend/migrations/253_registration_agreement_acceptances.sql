-- Immutable registration-agreement acceptance audit records.
CREATE TABLE IF NOT EXISTS registration_agreement_acceptances (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    agreement_revision VARCHAR(128) NOT NULL,
    accepted_at TIMESTAMPTZ NOT NULL,
    ip_address VARCHAR(64) NOT NULL DEFAULT '',
    user_agent VARCHAR(1024) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT registration_agreement_acceptances_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX IF NOT EXISTS registration_agreement_acceptances_user_revision_key
    ON registration_agreement_acceptances (user_id, agreement_revision);
CREATE INDEX IF NOT EXISTS registration_agreement_acceptances_revision_idx
    ON registration_agreement_acceptances (agreement_revision);
CREATE INDEX IF NOT EXISTS registration_agreement_acceptances_created_at_idx
    ON registration_agreement_acceptances (created_at);
