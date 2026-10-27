-- 012_bookings_checkin.sql (Week 5 TASK 4, V8/C2/C3)
-- Check-in audit: when and by whom a guest's CCCD was recorded. Nullable, no CHECK on existing
-- rows, so the FORCE RLS bookings table needs no validation pass. checked_in_by = JWT sub (no FK,
-- like hold_locks.created_by in 008). Arrivals index: own tenant (RLS) + today's confirmed stays.

BEGIN;

ALTER TABLE bookings
    ADD COLUMN checked_in_at TIMESTAMPTZ,
    ADD COLUMN checked_in_by TEXT CHECK (checked_in_by ~ '^[A-Za-z0-9_-]{1,64}$');

CREATE INDEX idx_bookings_host_checkin ON bookings (host_id, check_in) WHERE status = 'CONFIRMED';

COMMIT;
