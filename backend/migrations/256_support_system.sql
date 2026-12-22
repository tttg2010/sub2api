-- 在线反馈与客服。只新增表，旧版本二进制回滚后不受影响。
CREATE TABLE IF NOT EXISTS support_feedback (
    id               BIGSERIAL PRIMARY KEY,
    user_id          BIGINT NOT NULL,
    type             VARCHAR(20) NOT NULL,
    title            VARCHAR(160) NOT NULL,
    content          TEXT NOT NULL,
    attachments      JSONB NOT NULL DEFAULT '[]',
    meta             JSONB NOT NULL DEFAULT '{}',
    status           VARCHAR(20) NOT NULL DEFAULT 'pending',
    priority         VARCHAR(20) NOT NULL DEFAULT 'normal',
    assignee_id      BIGINT,
    internal_notes   TEXT NOT NULL DEFAULT '',
    has_new_user_reply  BOOLEAN NOT NULL DEFAULT TRUE,
    has_new_staff_reply BOOLEAN NOT NULL DEFAULT FALSE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_support_feedback_user ON support_feedback (user_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_support_feedback_status ON support_feedback (status, updated_at DESC);

CREATE TABLE IF NOT EXISTS support_feedback_replies (
    id          BIGSERIAL PRIMARY KEY,
    feedback_id BIGINT NOT NULL REFERENCES support_feedback(id) ON DELETE CASCADE,
    staff_id    BIGINT NOT NULL,
    content_md  TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_support_replies_feedback ON support_feedback_replies (feedback_id, id);

CREATE TABLE IF NOT EXISTS support_sessions (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT NOT NULL,
    state           VARCHAR(20) NOT NULL DEFAULT 'waiting',
    assignee_id     BIGINT,
    unread_staff    INT NOT NULL DEFAULT 0,
    last_preview    VARCHAR(200) NOT NULL DEFAULT '',
    close_reason    VARCHAR(64) NOT NULL DEFAULT '',
    started_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_message_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ended_at        TIMESTAMPTZ
);
-- 每个用户同时只有一个未结束会话
CREATE UNIQUE INDEX IF NOT EXISTS uq_support_sessions_open ON support_sessions (user_id) WHERE state <> 'closed';

CREATE TABLE IF NOT EXISTS support_messages (
    id             BIGSERIAL PRIMARY KEY,
    session_id     BIGINT NOT NULL REFERENCES support_sessions(id) ON DELETE CASCADE,
    sender         VARCHAR(10) NOT NULL,
    staff_id       BIGINT,
    kind           VARCHAR(10) NOT NULL DEFAULT 'text',
    content        TEXT NOT NULL DEFAULT '',
    attachment_url VARCHAR(200) NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_support_messages_session ON support_messages (session_id, id);

CREATE TABLE IF NOT EXISTS support_files (
    token      VARCHAR(64) PRIMARY KEY,
    user_id    BIGINT NOT NULL,
    mime       VARCHAR(40) NOT NULL,
    size       INT NOT NULL,
    data       BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_support_files_user ON support_files (user_id, created_at);
