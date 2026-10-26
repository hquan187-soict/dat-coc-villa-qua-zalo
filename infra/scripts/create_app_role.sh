#!/usr/bin/env sh
# create_app_role.sh — create/update the NOSUPERUSER + NOBYPASSRLS API role.
# Run as the DB owner (villasync) AFTER migrations create the tables, so grants + default
# privileges cover every table. Idempotent. Never prints the password or the DSN.
#
# Env:
#   APP_DB_PASSWORD   (required) password for the application role
#   APP_DB_USER       (default villasync_app)
#   DATABASE_URL      owner connection string; else PG* env (PGHOST/PGUSER/PGPASSWORD/PGDATABASE)
set -eu

: "${APP_DB_PASSWORD:?APP_DB_PASSWORD required}"
APP_DB_USER="${APP_DB_USER:-villasync_app}"
DB_NAME="${PGDATABASE:-villasync}"
SQL_DIR="$(cd "$(dirname "$0")" && pwd)"

if [ -n "${DATABASE_URL:-}" ]; then
    set -- "$DATABASE_URL"
else
    set --
fi

psql "$@" -v ON_ERROR_STOP=1 \
    -v app_user="$APP_DB_USER" \
    -v app_pw="$APP_DB_PASSWORD" \
    -v db_name="$DB_NAME" \
    -f "$SQL_DIR/create_app_role.sql"

echo "app role ${APP_DB_USER} ready (NOSUPERUSER NOBYPASSRLS)"
