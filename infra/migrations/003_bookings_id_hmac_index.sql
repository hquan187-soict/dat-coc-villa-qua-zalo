-- 003_bookings_id_hmac_index.sql
-- Blind-index lookup for returning guests: WHERE id_number_hmac = $1 (+ RLS host_id predicate).
-- Composite (host_id, id_number_hmac) serves the tenant-scoped equality; partial skips rows without CCCD.

BEGIN;

CREATE INDEX IF NOT EXISTS idx_bookings_host_id_number_hmac
    ON bookings (host_id, id_number_hmac)
    WHERE id_number_hmac IS NOT NULL;

COMMIT;
