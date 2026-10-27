-- 008_host_members_hold_creator.sql (Week 4, W0/W5/W5b/W6)
-- host_members: who may act inside a Host's tenant (listing now; token checks in Week 5).
-- hold_locks.created_by: JWT sub of the creator -> CTV sees only own holds, report attribution.
-- No FK from hold_locks.created_by: membership is not enforced yet, and hold_locks is FORCE RLS
-- (an FK would need the NO FORCE -> ADD FK -> FORCE dance of 007).

BEGIN;

CREATE TABLE IF NOT EXISTS host_members (
    host_id      BIGINT      NOT NULL REFERENCES hosts(id),
    user_id      TEXT        NOT NULL CHECK (user_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    display_name TEXT        NOT NULL CHECK (char_length(btrim(display_name)) BETWEEN 1 AND 80),
    role         TEXT        NOT NULL CHECK (role IN ('host', 'ctv')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at   TIMESTAMPTZ CHECK (revoked_at IS NULL OR revoked_at >= created_at),
    PRIMARY KEY (host_id, user_id)
);

ALTER TABLE host_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE host_members FORCE ROW LEVEL SECURITY;

CREATE POLICY host_members_host_isolation ON host_members
    USING (host_id = current_setting('app.current_host_id')::BIGINT);

-- Nullable, all-NULL on existing rows: the CHECK holds trivially (no RLS-filtered validation).
ALTER TABLE hold_locks
    ADD COLUMN created_by TEXT CHECK (created_by ~ '^[A-Za-z0-9_-]{1,64}$');

-- Deposit report keyset: WHERE host (RLS) ORDER BY created_at DESC, id DESC.
CREATE INDEX idx_hold_locks_host_created ON hold_locks (host_id, created_at DESC, id DESC);
-- Calendar: live holds and confirmed bookings overlapping a night range.
CREATE INDEX idx_hold_locks_property_active ON hold_locks (property_id, check_in, check_out) WHERE status = 'ACTIVE';
CREATE INDEX idx_bookings_property_confirmed ON bookings (property_id, check_in, check_out) WHERE status = 'CONFIRMED';

COMMIT;
