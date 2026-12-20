#!/bin/sh
# Serve the admin production build with simulated Zalo sign-in, no Docker.
#   sh scripts/dev/mock_admin_serve.sh         build + start (mock API :8181, admin :3100)
#   sh scripts/dev/mock_admin_serve.sh stop    stop both
# Ports: MOCK_PORT (8181), MOCK_ADMIN_PORT (3100). Logs: scripts/dev/out/mock/.
set -e
HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$HERE/../.." && pwd)"
MOCK_PORT="${MOCK_PORT:-8181}"
ADMIN_PORT="${MOCK_ADMIN_PORT:-3100}"
LOG="$HERE/out/mock"
mkdir -p "$LOG"

stop_port() {
  for pid in $(lsof -nP -tiTCP:"$1" -sTCP:LISTEN 2>/dev/null); do
    kill "$pid" 2>/dev/null || true
  done
}

if [ "${1:-}" = "stop" ]; then
  stop_port "$ADMIN_PORT"
  stop_port "$MOCK_PORT"
  echo "stopped :$ADMIN_PORT and :$MOCK_PORT"
  exit 0
fi

stop_port "$ADMIN_PORT"
stop_port "$MOCK_PORT"
cd "$REPO/frontend/apps/host-admin"
(MOCK_PORT="$MOCK_PORT" nohup node demo/mock_api.mjs > "$LOG/mock_api.log" 2>&1 &)

API_ORIGIN="http://127.0.0.1:$MOCK_PORT" pnpm exec next build > "$LOG/next_build.log" 2>&1 || {
  echo "next build failed, see $LOG/next_build.log"
  exit 1
}
(API_ORIGIN="http://127.0.0.1:$MOCK_PORT" nohup pnpm exec next start -p "$ADMIN_PORT" > "$LOG/next_start.log" 2>&1 &)

i=0
while [ "$i" -lt 40 ]; do
  curl -s -o /dev/null "http://127.0.0.1:$ADMIN_PORT/properties" && break
  i=$((i + 1))
  perl -e 'select(undef,undef,undef,0.5)'
done
curl -s -o /dev/null -w "admin :$ADMIN_PORT -> %{http_code}\n" "http://127.0.0.1:$ADMIN_PORT/properties"
curl -s -o /dev/null -w "mock  :$MOCK_PORT -> %{http_code} (expected 401 before login)\n" "http://127.0.0.1:$MOCK_PORT/api/me"
