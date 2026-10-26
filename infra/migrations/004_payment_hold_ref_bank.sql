-- 004_payment_hold_ref_bank.sql
-- Week 3 payments (non-custodial, Decree 52/2024): money goes Guest -> Host bank account;
-- the backend only reads signed PayOS webhooks and matches them to a hold by payment_ref.
-- hold_locks gains a tenant (host_id) so webhook processing runs under RLS.
-- NOT NULL columns assume hold_locks is empty at deploy (holds live <= 18'): drain first.

BEGIN;

ALTER TABLE hold_locks
    ADD COLUMN host_id         BIGINT NOT NULL REFERENCES hosts(id),
    ADD COLUMN guest_name      TEXT   NOT NULL,
    -- "VS" + 8 Crockford base32 (no I/L/O/U); printed into VietQR Tag 62.08.
    ADD COLUMN payment_ref     TEXT   NOT NULL UNIQUE
        CHECK (payment_ref ~ '^VS[0-9A-HJKMNP-TV-Z]{8}$'),
    ADD COLUMN required_amount BIGINT NOT NULL CHECK (required_amount > 0),
    ADD COLUMN received_amount BIGINT NOT NULL DEFAULT 0 CHECK (received_amount >= 0),
    -- Host settles flagged holds by hand; the system never refunds (holds no funds).
    ADD COLUMN payment_flag    TEXT CHECK (payment_flag IN ('LATE_PAYMENT', 'OVERPAID')),
    ADD COLUMN booking_id      BIGINT REFERENCES bookings(id);

ALTER TABLE hold_locks
    ADD CONSTRAINT hold_locks_status_check CHECK (status IN ('ACTIVE', 'CONFIRMED', 'EXPIRED'));

CREATE INDEX idx_hold_locks_host_id ON hold_locks(host_id);

ALTER TABLE hold_locks ENABLE ROW LEVEL SECURITY;
ALTER TABLE hold_locks FORCE ROW LEVEL SECURITY;

CREATE POLICY hold_locks_host_isolation ON hold_locks
    USING (host_id = current_setting('app.current_host_id')::BIGINT);

-- Host payout accounts. QR is built ONLY from a verified row, never from CTV input.
CREATE TABLE IF NOT EXISTS host_bank_accounts (
    id            BIGSERIAL PRIMARY KEY,
    host_id       BIGINT NOT NULL REFERENCES hosts(id),
    bank_bin      TEXT   NOT NULL CHECK (bank_bin ~ '^[0-9]{6}$'),
    account_no    TEXT   NOT NULL CHECK (account_no ~ '^[0-9A-Z]{1,19}$'),
    account_name  TEXT   NOT NULL,
    verified_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (host_id, bank_bin, account_no)
);

ALTER TABLE host_bank_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE host_bank_accounts FORCE ROW LEVEL SECURITY;

CREATE POLICY host_bank_accounts_host_isolation ON host_bank_accounts
    USING (host_id = current_setting('app.current_host_id')::BIGINT);

-- Per-Host PayOS channel = webhook URL token -> Host + checksum key. Looked up BEFORE any
-- tenant scope exists, so no RLS: rows hold only SHA-256(token) and an AES-256-GCM blob.
CREATE TABLE IF NOT EXISTS payos_channels (
    token_sha256     BYTEA PRIMARY KEY CHECK (octet_length(token_sha256) = 32),
    host_id          BIGINT NOT NULL REFERENCES hosts(id),
    checksum_key_enc BYTEA  NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at       TIMESTAMPTZ
);

CREATE INDEX idx_payos_channels_host_id ON payos_channels(host_id);

COMMIT;
