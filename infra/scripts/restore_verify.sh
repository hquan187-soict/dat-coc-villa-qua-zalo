#!/usr/bin/env bash
# VillaSync restore round-trip. Restores a dump into a throwaway database, then
# compares row counts of every public table against the live source. The temp database is always
# dropped (trap). Never prints DATABASE_URL.
#
# Two rules make the comparison trustworthy:
#  - pg_restore runs with --exit-on-error and its status is checked. A corrupt or partial dump
#    fails here, loudly, instead of being inferred from row counts later.
#  - the live counts are read AFTER the dump was taken, so a row written in between legitimately
#    makes source > restored. That direction is reported, not failed. Only a MISSING table or
#    restored > source means the dump does not match its source.
#
#   DATABASE_URL=postgres://... DUMP_FILE=/var/backups/villasync/villasync-....dump \
#     bash infra/scripts/restore_verify.sh
set -euo pipefail

: "${DATABASE_URL:?DATABASE_URL is required}"
: "${DUMP_FILE:?DUMP_FILE is required}"
[ -f "$DUMP_FILE" ] || { echo "dump not found: $DUMP_FILE" >&2; exit 1; }

# Optional integrity gate: verify the sidecar checksum before trusting the dump.
if [ -f "$DUMP_FILE.sha256" ]; then
  want="$(cat "$DUMP_FILE.sha256")"
  got="$(sha256sum "$DUMP_FILE" | awk '{print $1}')"
  [ "$want" = "$got" ] || { echo "checksum mismatch" >&2; exit 1; }
  echo "checksum ok"
fi

# Build the temp-DB DSN by swapping only the path (db name), keeping host/creds/params intact.
tmpdb="villasync_verify_$$_$(date +%s)"
base="${DATABASE_URL%%\?*}"                     # strip ?params
params=""; [ "$base" != "$DATABASE_URL" ] && params="?${DATABASE_URL#*\?}"
prefix="${base%/*}"                             # everything up to the last '/'
ADMIN_URL="$prefix/postgres$params"
TMP_URL="$prefix/$tmpdb$params"

restore_log="$(mktemp)"
cleanup() {
  psql --dbname="$ADMIN_URL" -qtAc "DROP DATABASE IF EXISTS \"$tmpdb\"" >/dev/null 2>&1 || true
  rm -f "$restore_log"
}
trap cleanup EXIT

psql --dbname="$ADMIN_URL" -qtAc "CREATE DATABASE \"$tmpdb\"" >/dev/null
if ! pg_restore --dbname="$TMP_URL" --no-owner --no-privileges --exit-on-error \
      "$DUMP_FILE" >"$restore_log" 2>&1; then
  echo "pg_restore failed; last lines of its output:" >&2
  tail -20 "$restore_log" >&2
  exit 1
fi
echo "pg_restore ok"

# Compare count(*) for every public table that exists in the source.
tables="$(psql --dbname="$DATABASE_URL" -qtAc \
  "SELECT tablename FROM pg_tables WHERE schemaname='public' ORDER BY tablename")"
[ -n "$tables" ] || { echo "source has no public tables (did migrate run?)" >&2; exit 1; }

fail=0
while IFS= read -r t; do
  [ -n "$t" ] || continue
  src="$(psql --dbname="$DATABASE_URL" -qtAc "SELECT count(*) FROM \"$t\"")"
  dst="$(psql --dbname="$TMP_URL" -qtAc "SELECT count(*) FROM \"$t\"" 2>/dev/null || echo "MISSING")"
  if [ "$dst" = "MISSING" ]; then
    printf 'FAIL  %-24s source=%s restored=MISSING (table absent from dump)\n' "$t" "$src"
    fail=1
  elif [ "$src" = "$dst" ]; then
    printf 'OK    %-24s %s rows\n' "$t" "$src"
  elif [ "$dst" -lt "$src" ]; then
    # Written after pg_dump took its snapshot: expected, not a restore defect.
    printf 'OK    %-24s %s rows (+%s written after the dump)\n' "$t" "$dst" "$((src - dst))"
  else
    printf 'FAIL  %-24s source=%s restored=%s (restored MORE than source)\n' "$t" "$src" "$dst"
    fail=1
  fi
done <<< "$tables"

[ "$fail" -eq 0 ] && echo "restore round-trip verified" || { echo "restore verify FAILED" >&2; exit 1; }
