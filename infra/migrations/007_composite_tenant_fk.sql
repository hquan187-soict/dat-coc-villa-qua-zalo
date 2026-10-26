-- 007_composite_tenant_fk.sql
-- RLS WITH CHECK only proves host_id is the caller. A single-column FK on property_id lets host A
-- write bookings/holds that point at host B's property (and hide them from B's RLS view), or link
-- A's hold to B's booking. Composite FKs pin the parent row to the SAME host_id.
-- FKs are added validated: any existing cross-host row aborts the whole migration.

BEGIN;

-- Validating a new FK runs a join over child + parent AS THE OWNER, which FORCE RLS would
-- filter (and app.current_host_id is unset here -> error). Setting a host would validate only
-- that host's rows. So lift FORCE for this txn only: the DDL holds ACCESS EXCLUSIVE locks until
-- COMMIT, and FORCE is restored below, so no other session ever sees it lifted.
ALTER TABLE properties NO FORCE ROW LEVEL SECURITY;
ALTER TABLE bookings NO FORCE ROW LEVEL SECURITY;
ALTER TABLE hold_locks NO FORCE ROW LEVEL SECURITY;

ALTER TABLE bookings ADD CONSTRAINT bookings_id_host_id_key UNIQUE (id, host_id);

ALTER TABLE bookings
    ADD CONSTRAINT bookings_property_host_fkey
        FOREIGN KEY (property_id, host_id) REFERENCES properties (id, host_id);

ALTER TABLE hold_locks
    ADD CONSTRAINT hold_locks_property_host_fkey
        FOREIGN KEY (property_id, host_id) REFERENCES properties (id, host_id),
    -- MATCH SIMPLE (default): a NULL booking_id (hold not confirmed yet) skips the check.
    ADD CONSTRAINT hold_locks_booking_host_fkey
        FOREIGN KEY (booking_id, host_id) REFERENCES bookings (id, host_id);

-- Drop the now-redundant single-column FKs by catalog lookup (auto-generated names are not
-- guessed). Identifiers come from pg_catalog and are quoted with %I.
DO $$
DECLARE
    fk RECORD;
BEGIN
    FOR fk IN
        SELECT c.conname, c.conrelid::regclass::text AS tbl
        FROM pg_constraint c
        WHERE c.contype = 'f'
          AND cardinality(c.conkey) = 1
          AND c.conrelid IN ('bookings'::regclass, 'hold_locks'::regclass)
          AND c.confrelid IN ('properties'::regclass, 'bookings'::regclass)
    LOOP
        EXECUTE format('ALTER TABLE %I DROP CONSTRAINT %I', fk.tbl, fk.conname);
    END LOOP;
END
$$;

ALTER TABLE properties FORCE ROW LEVEL SECURITY;
ALTER TABLE bookings FORCE ROW LEVEL SECURITY;
ALTER TABLE hold_locks FORCE ROW LEVEL SECURITY;

COMMIT;
