-- 010_ctv_invites.sql (Week 5 TASK 2, V3 + Y1-Y5)
-- One-time CTV invite codes: "VI" + 10 Crockford symbols (50 bits), stored ONLY as SHA-256,
-- valid 48h. FORCE RLS (Y3): the Host sees its own invites; a redeem txn
-- (tenant.WithRedeemTx) sees exactly the row whose hash it set in app.invite_code_sha256 —
-- before any host is known, without a table exempt from RLS. Unset GUC -> NULL/empty -> no row.
-- Numbered 010: 009 already shipped; TrustStay (07 §4) moves to 011.

BEGIN;

CREATE TABLE IF NOT EXISTS ctv_invites (
    code_sha256 BYTEA       PRIMARY KEY CHECK (octet_length(code_sha256) = 32),
    host_id     BIGINT      NOT NULL REFERENCES hosts(id),
    created_by  TEXT        NOT NULL CHECK (created_by ~ '^[A-Za-z0-9_-]{1,64}$'),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at  TIMESTAMPTZ NOT NULL CHECK (expires_at > created_at),
    used_by     TEXT        CHECK (used_by ~ '^[A-Za-z0-9_-]{1,64}$'),
    used_at     TIMESTAMPTZ,
    CHECK ((used_by IS NULL) = (used_at IS NULL))
);

-- Cap check (Y5): open invites of one host.
CREATE INDEX idx_ctv_invites_host_open ON ctv_invites (host_id, expires_at) WHERE used_at IS NULL;

ALTER TABLE ctv_invites ENABLE ROW LEVEL SECURITY;
ALTER TABLE ctv_invites FORCE ROW LEVEL SECURITY;

CREATE POLICY ctv_invites_host_isolation ON ctv_invites
    USING (host_id = current_setting('app.current_host_id')::BIGINT);

CREATE POLICY ctv_invites_redeem_select ON ctv_invites
    FOR SELECT
    USING (code_sha256 = decode(current_setting('app.invite_code_sha256', true), 'hex'));

CREATE POLICY ctv_invites_redeem_update ON ctv_invites
    FOR UPDATE
    USING (code_sha256 = decode(current_setting('app.invite_code_sha256', true), 'hex'));

COMMIT;
