-- 011_truststay.sql (Week 5 TASK 3, V5/V6 + Z3/Z4/Z10)
-- host_bank_accounts: STK verification by a 2,000đ transfer carrying "VF"+8 (only its SHA-256
-- is stored, 24h), and revocation (a revoked STK leaves every QR, badge and ticket).
-- truststay_badges: one active badge per property, revocable; tokens carry the badge id.
-- New columns are nullable without defaults and no CHECK is added to existing rows, so the
-- FORCE RLS table needs no validation pass. The new table is empty when its composite FK is
-- created, then FORCE RLS is enabled (rule of 007 for FKs on FORCE RLS tables).

BEGIN;

ALTER TABLE host_bank_accounts
    ADD COLUMN verify_code_sha256 BYTEA CHECK (verify_code_sha256 IS NULL OR octet_length(verify_code_sha256) = 32),
    ADD COLUMN verify_expires_at  TIMESTAMPTZ,
    ADD COLUMN revoked_at         TIMESTAMPTZ,
    ADD CONSTRAINT host_bank_accounts_verify_pair CHECK ((verify_code_sha256 IS NULL) = (verify_expires_at IS NULL));

-- Webhook lookup of a pending code (inside the channel host's RLS scope).
CREATE UNIQUE INDEX uq_host_bank_accounts_verify_code ON host_bank_accounts (verify_code_sha256)
    WHERE verify_code_sha256 IS NOT NULL;

CREATE TABLE IF NOT EXISTS truststay_badges (
    id          BIGSERIAL   PRIMARY KEY,
    host_id     BIGINT      NOT NULL REFERENCES hosts(id),
    property_id BIGINT      NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at  TIMESTAMPTZ CHECK (revoked_at IS NULL OR revoked_at >= created_at),
    FOREIGN KEY (property_id, host_id) REFERENCES properties (id, host_id)
);

CREATE UNIQUE INDEX uq_truststay_badges_active ON truststay_badges (property_id) WHERE revoked_at IS NULL;

ALTER TABLE truststay_badges ENABLE ROW LEVEL SECURITY;
ALTER TABLE truststay_badges FORCE ROW LEVEL SECURITY;

CREATE POLICY truststay_badges_host_isolation ON truststay_badges
    USING (host_id = current_setting('app.current_host_id')::BIGINT);

COMMIT;
