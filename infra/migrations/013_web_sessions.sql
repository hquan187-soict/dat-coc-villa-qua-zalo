-- 013_web_sessions.sql (Week 5 TASK 6, V4a/W5)
-- Host admin web sessions: a rotating refresh token (only its SHA-256 is stored). A token is
-- looked up before any host is known, so NO RLS (same model as payos_channels). chain_id groups
-- one login's rotation chain: reusing a rotated/revoked token revokes the whole chain.

BEGIN;

CREATE TABLE IF NOT EXISTS web_sessions (
    id           BIGSERIAL   PRIMARY KEY,
    host_id      BIGINT      NOT NULL REFERENCES hosts(id),
    user_id      TEXT        NOT NULL CHECK (user_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    token_sha256 BYTEA       NOT NULL UNIQUE CHECK (octet_length(token_sha256) = 32),
    chain_id     BYTEA       NOT NULL CHECK (octet_length(chain_id) = 16),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at   TIMESTAMPTZ NOT NULL,
    rotated_at   TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);

CREATE INDEX idx_web_sessions_chain ON web_sessions (chain_id);

COMMIT;
