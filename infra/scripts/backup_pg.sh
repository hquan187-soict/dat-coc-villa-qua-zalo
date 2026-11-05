#!/usr/bin/env bash
# VillaSync Postgres backup. pg_dump -Fc (compressed, custom) -> timestamped
# file + sha256 -> optional Cloudflare R2 via rclone -> prune local copies past retention.
# Never prints DATABASE_URL or R2 credentials. A backup that never restores is not a backup, so a
# matching restore_verify.sh run is the real proof of success.
#
#   DATABASE_URL=postgres://... BACKUP_DIR=/var/backups/villasync R2_REMOTE=r2:villasync/pg \
#     bash infra/scripts/backup_pg.sh
set -euo pipefail

: "${DATABASE_URL:?DATABASE_URL is required}"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/villasync}"
R2_REMOTE="${R2_REMOTE:-}"          # unset -> local-only
RETAIN_DAYS="${RETAIN_DAYS:-7}"     # local prune window; R2 lifecycle keeps the weekly tier (3-2-1)

# Without a connect timeout pg_dump waits indefinitely on a wedged server; the unit would sit in
# "activating" until TimeoutStartSec kills it, with no useful message.
export PGCONNECT_TIMEOUT="${PGCONNECT_TIMEOUT:-15}"

mkdir -p "$BACKUP_DIR"
ts="$(date -u +%Y%m%dT%H%M%SZ)"     # UTC ISO-8601, sortable
dump="$BACKUP_DIR/villasync-$ts.dump"

cleanup() { [ -n "${partial:-}" ] && rm -f "$partial" || true; }
trap cleanup EXIT

partial="$dump.partial"
# --dbname keeps the password out of argv-visible flags; -Fc is already compressed.
pg_dump --dbname="$DATABASE_URL" --format=custom --no-owner --no-privileges --file="$partial"
mv "$partial" "$dump" # atomic publish: a reader never sees a half-written dump
partial=""
sha256sum "$dump" | awk '{print $1}' > "$dump.sha256"

size="$(du -h "$dump" | cut -f1)"
echo "backup ok: $(basename "$dump") ($size)"

if [ -n "$R2_REMOTE" ]; then
  command -v rclone >/dev/null || { echo "rclone not found but R2_REMOTE set" >&2; exit 1; }
  rclone copy "$dump" "$R2_REMOTE/" --quiet
  rclone copy "$dump.sha256" "$R2_REMOTE/" --quiet
  echo "uploaded to R2 remote"
else
  echo "R2_REMOTE unset -> local-only"
fi

# Prune local dumps + sidecars older than the retention window.
find "$BACKUP_DIR" -maxdepth 1 -name 'villasync-*.dump' -mtime "+$RETAIN_DAYS" -print -delete
find "$BACKUP_DIR" -maxdepth 1 -name 'villasync-*.dump.sha256' -mtime "+$RETAIN_DAYS" -delete
echo "prune done (kept <= ${RETAIN_DAYS}d locally)"
