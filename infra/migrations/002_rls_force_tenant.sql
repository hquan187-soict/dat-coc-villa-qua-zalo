-- 002_rls_force_tenant.sql
-- ENABLE alone exempts the table owner from RLS. FORCE applies the host_id policies
-- to the owner too, so an app connecting as the owning role is still tenant-isolated.
-- Superusers and BYPASSRLS roles always bypass RLS: the app role must be neither.

BEGIN;

ALTER TABLE properties FORCE ROW LEVEL SECURITY;
ALTER TABLE bookings FORCE ROW LEVEL SECURITY;

COMMIT;
