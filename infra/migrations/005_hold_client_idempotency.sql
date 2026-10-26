-- 005_hold_client_idempotency.sql
-- Idempotency-Key for POST /api/holds: a client retry returns the same hold instead of
-- colliding with its own Redis lock. Keys are scoped per Host and never expire.
-- request_hash = SHA-256 of the normalized payload: same key + other payload -> 422.

BEGIN;

ALTER TABLE hold_locks
    ADD COLUMN client_idempotency_key TEXT
        CHECK (client_idempotency_key ~ '^[A-Za-z0-9_-]{8,64}$'),
    ADD COLUMN request_hash BYTEA
        CHECK (octet_length(request_hash) = 32),
    ADD CONSTRAINT hold_locks_client_key_with_hash
        CHECK ((client_idempotency_key IS NULL) = (request_hash IS NULL));

CREATE UNIQUE INDEX hold_locks_host_client_key
    ON hold_locks (host_id, client_idempotency_key)
    WHERE client_idempotency_key IS NOT NULL;

COMMIT;
