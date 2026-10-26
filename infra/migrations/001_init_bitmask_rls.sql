-- 001_init_bitmask_rls.sql
-- Initialize core tables with 64-bit bitmask inventory and Row-Level Security

BEGIN;

-- Hosts (villa owners)
CREATE TABLE IF NOT EXISTS hosts (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL,
    email       TEXT UNIQUE NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Properties with 64-bit bitmask for room inventory
CREATE TABLE IF NOT EXISTS properties (
    id              BIGSERIAL PRIMARY KEY,
    host_id         BIGINT NOT NULL REFERENCES hosts(id),
    name            TEXT NOT NULL,
    room_count      SMALLINT NOT NULL CHECK (room_count BETWEEN 1 AND 64),
    allowed_mask    BIGINT NOT NULL DEFAULT 0,
    occupied_mask   BIGINT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_properties_host_id ON properties(host_id);

-- Enable Row-Level Security
ALTER TABLE properties ENABLE ROW LEVEL SECURITY;

CREATE POLICY properties_host_isolation ON properties
    USING (host_id = current_setting('app.current_host_id')::BIGINT);

-- Bookings
CREATE TABLE IF NOT EXISTS bookings (
    id              BIGSERIAL PRIMARY KEY,
    property_id     BIGINT NOT NULL REFERENCES properties(id),
    host_id         BIGINT NOT NULL REFERENCES hosts(id),
    guest_name      TEXT NOT NULL,
    id_number_enc   BYTEA,
    id_number_hmac  BYTEA,
    check_in        DATE NOT NULL,
    check_out       DATE NOT NULL,
    room_mask       BIGINT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'PENDING',
    deposit_amount  BIGINT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (check_out > check_in)
);

ALTER TABLE bookings ENABLE ROW LEVEL SECURITY;

CREATE POLICY bookings_host_isolation ON bookings
    USING (host_id = current_setting('app.current_host_id')::BIGINT);

-- Hold locks for Dual-TTL
CREATE TABLE IF NOT EXISTS hold_locks (
    id              BIGSERIAL PRIMARY KEY,
    property_id     BIGINT NOT NULL REFERENCES properties(id),
    room_mask       BIGINT NOT NULL,
    check_in        DATE NOT NULL,
    check_out       DATE NOT NULL,
    soft_expires_at TIMESTAMPTZ NOT NULL,
    hard_expires_at TIMESTAMPTZ NOT NULL,
    status          TEXT NOT NULL DEFAULT 'ACTIVE',
    idempotency_key TEXT UNIQUE NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Webhook events for idempotency
CREATE TABLE IF NOT EXISTS webhook_events (
    id              BIGSERIAL PRIMARY KEY,
    provider        TEXT NOT NULL,
    event_id        TEXT UNIQUE NOT NULL,
    payload_hash    TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'RECEIVED',
    processed_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

COMMIT;
