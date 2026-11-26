#!/bin/zsh
# Runs one browser scenario against staging with a host dev token in HOST_TOKEN (never printed).
#   zsh scripts/dev/staging_browser.sh staging_admin_tour.mjs [outDir]
#   PUBLIC_URL=https://<máy>.<tailnet>.ts.net zsh scripts/dev/staging_browser.sh staging_admin_tour.mjs
# Host: STAGING_HOST_ID (default 1). Each run opens the admin once: /auth allows 20 calls a minute.
set -u
HERE="${0:A:h}"
export DEV_REPO="${HERE:h:h}"
SCENARIO="${1:-}"
if [ -z "$SCENARIO" ] || [ ! -f "$HERE/$SCENARIO" ]; then
  echo "usage: staging_browser.sh <scenario.mjs> [outDir]   (scenarios: $(cd "$HERE" && ls staging_*.mjs | tr '\n' ' '))"
  exit 2
fi
shift
HID="${STAGING_HOST_ID:-1}"
source "$HERE/dev_token.sh"
mint_dev_token "host_$HID" "$HID" host || exit 2
HOST_TOKEN="$DEV_TOKEN" node "$HERE/$SCENARIO" "$@"
