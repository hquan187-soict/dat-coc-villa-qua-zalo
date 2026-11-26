#!/usr/bin/env bash
# Local dev bring-up: Postgres + Redis (Docker, loopback-bound) -> migrate -> app-role -> run API.
# Secrets are generated once into backend/.env.dev (gitignored). NOT for prod.
#
#   bash scripts/dev_up.sh        # start everything, run API in foreground (Ctrl-C to stop API)
#   bash scripts/dev_up.sh down   # stop + remove the dev containers
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ENVF="$ROOT/backend/.env.dev"
JWTKEY="$ROOT/backend/.env.dev.jwtkey"
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"

if [ "${1:-}" = "down" ]; then
  docker rm -f vs-pg vs-redis 2>/dev/null || true
  echo "dev containers removed."
  exit 0
fi

command -v go >/dev/null || { echo "go not on PATH. Add: export PATH=\"\$HOME/.local/go/bin:\$PATH\""; exit 1; }
command -v docker >/dev/null || { echo "docker not found."; exit 1; }

# 1) Postgres + Redis on loopback ONLY (reused if already up).
docker inspect vs-pg >/dev/null 2>&1 || docker run -d --name vs-pg \
  -e POSTGRES_PASSWORD=pw -e POSTGRES_DB=villasync -e POSTGRES_USER=villasync \
  -p 127.0.0.1:5432:5432 postgres:16-alpine >/dev/null
docker inspect vs-redis >/dev/null 2>&1 || docker run -d --name vs-redis \
  -p 127.0.0.1:6379:6379 redis:7-alpine redis-server --requirepass pw --appendonly yes --maxmemory 256mb --maxmemory-policy noeviction >/dev/null

echo "waiting for postgres..."
until docker exec vs-pg pg_isready -U villasync >/dev/null 2>&1; do sleep 1; done

# 2) Secrets: generated once. API connects as villasync_app (NOSUPERUSER + NOBYPASSRLS).
if [ ! -f "$ENVF" ]; then
  echo "generating dev secrets -> $ENVF"
  JWT_PUB="$(cd "$ROOT/backend" && go run ./cmd/devtoken -gen-key "$JWTKEY" -kid dev1 | tail -1)"
  cat > "$ENVF" <<EOF
APP_ENV=dev
LISTEN_ADDR=:8080
METRICS_ADDR=127.0.0.1:9091
DATABASE_URL=postgres://villasync_app:app_pw@127.0.0.1:5432/villasync?sslmode=disable
REDIS_URL=redis://:pw@127.0.0.1:6379/0
AUTH_JWT_PUBLIC_KEYS=$JWT_PUB
CCCD_ENC_KEY=$(head -c 32 /dev/urandom | base64)
CCCD_HMAC_KEY=$(head -c 32 /dev/urandom | base64)
PAYMENT_KEY_ENC_KEY=$(head -c 32 /dev/urandom | base64)
EOF
fi
set -a; . "$ENVF"; set +a

# 3) Apply migrations as owner, then ensure villasync_app exists with RLS-enforced grants.
OWNER_DSN="postgres://villasync:pw@127.0.0.1:5432/villasync?sslmode=disable"
(cd "$ROOT/backend" && DATABASE_URL="$OWNER_DSN" go run ./cmd/migrate up -dir ../infra/migrations)
docker exec -i vs-pg psql -v ON_ERROR_STOP=1 -U villasync -d villasync \
  -v app_user=villasync_app -v app_pw=app_pw -v db_name=villasync < "$ROOT/infra/scripts/create_app_role.sql" >/dev/null

# Ensure legacy .env.dev files that still used the superuser switch to villasync_app in-process.
export DATABASE_URL="postgres://villasync_app:app_pw@127.0.0.1:5432/villasync?sslmode=disable"

# 4) Run the API (foreground). healthz: curl localhost:8080/healthz
echo "API starting on $LISTEN_ADDR  (health: curl localhost:8080/healthz)"
cd "$ROOT/backend" && exec go run ./cmd/api
