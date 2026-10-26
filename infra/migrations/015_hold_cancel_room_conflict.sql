-- 015_hold_cancel_room_conflict.sql
-- Adds early hold cancellation ('CANCELLED' on hold_locks.status) and paid-but-unbooked
-- conflict visibility ('ROOM_UNAVAILABLE' on hold_locks.payment_flag) so Deposit Report
-- surfaces deposits needing manual refund when a concurrent booking took the room.

BEGIN;

ALTER TABLE hold_locks NO FORCE ROW LEVEL SECURITY;

ALTER TABLE hold_locks DROP CONSTRAINT IF EXISTS hold_locks_status_check;
ALTER TABLE hold_locks
    ADD CONSTRAINT hold_locks_status_check
        CHECK (status IN ('ACTIVE', 'CONFIRMED', 'EXPIRED', 'CANCELLED'));

DO $$
DECLARE
    chk RECORD;
BEGIN
    FOR chk IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY(c.conkey)
        WHERE c.contype = 'c'
          AND c.conrelid = 'hold_locks'::regclass
          AND a.attname = 'payment_flag'
    LOOP
        EXECUTE format('ALTER TABLE hold_locks DROP CONSTRAINT %I', chk.conname);
    END LOOP;
END
$$;

ALTER TABLE hold_locks
    ADD CONSTRAINT hold_locks_payment_flag_check
        CHECK (payment_flag IN ('LATE_PAYMENT', 'OVERPAID', 'ROOM_UNAVAILABLE'));

ALTER TABLE hold_locks FORCE ROW LEVEL SECURITY;

COMMIT;
