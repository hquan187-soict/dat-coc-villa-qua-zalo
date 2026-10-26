-- Scope membership lookups by user before selecting a host.
-- Zalo login must find a user's memberships before any host is known. Instead of a
-- SECURITY DEFINER function (owner is NOBYPASSRLS + FORCE RLS -> it would still be filtered),
-- a second permissive SELECT policy lets a txn that set app.current_user_id (tenant.WithUserTx,
-- value = Zalo id proven by Graph `me`) read that user's own rows. Same trust model as
-- app.current_host_id. UPDATE/DELETE/INSERT still pass only host_members_host_isolation;
-- WithUserTx sets host 0, which owns nothing. Unset GUC -> NULL / '' -> matches no user_id
-- (CHECK requires 1..64 chars).

BEGIN;

CREATE POLICY host_members_self_lookup ON host_members
    FOR SELECT
    USING (user_id = current_setting('app.current_user_id', true));

COMMIT;
