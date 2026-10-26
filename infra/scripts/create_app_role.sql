-- create_app_role.sql — least-privilege application DB role.
-- The API must connect as NOSUPERUSER + NOBYPASSRLS: superuser and BYPASSRLS roles
-- ignore Row-Level Security even under FORCE, so tenant isolation would not be enforced.
-- Run as the DB owner (villasync) AFTER `migrate`, so table-specific grants apply cleanly.
-- Idempotent: safe to re-run.
-- psql vars: app_user (identifier), app_pw (literal), db_name (identifier).

SELECT format('CREATE ROLE %I LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE', :'app_user')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'app_user')
\gexec

ALTER ROLE :"app_user" WITH LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE PASSWORD :'app_pw';

GRANT CONNECT ON DATABASE :"db_name" TO :"app_user";
GRANT USAGE ON SCHEMA public TO :"app_user";

-- Reset over-broad legacy grants first; re-grant exact per-table DML verbs.
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM :"app_user";

GRANT SELECT ON TABLE hosts, payos_channels TO :"app_user";
GRANT SELECT, INSERT, UPDATE ON TABLE
    properties,
    bookings,
    hold_locks,
    host_bank_accounts,
    property_pricing,
    host_members,
    truststay_badges,
    web_sessions,
    webhook_events
TO :"app_user";
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE
    ctv_invites,
    property_rate_overrides
TO :"app_user";

GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO :"app_user";

ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE ON TABLES TO :"app_user";
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO :"app_user";
