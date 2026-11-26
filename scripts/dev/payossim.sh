#!/bin/zsh
# Simulated PayOS transfers for LOCAL STAGING ONLY (compose services hostctl + payossim, profile ops).
#   zsh scripts/dev/payossim.sh setup <host-id>     once: make a test checksum key + a webhook channel
#   zsh scripts/dev/payossim.sh -amount 360000 -description VS7K2M9QPA -account 0011001234567
#   zsh scripts/dev/payossim.sh -amount 360000 -description VS7K2M9QPA -at -30m -reference SIMABC
# The key and the channel token live in $PAYOS_SIM_DIR (default ~/.villasync, mode 600), outside the
# repo. Neither is printed: the token goes from its file straight into the -url argument.
set -u
HERE="${0:A:h}"
REPO="${HERE:h:h}"
DIR="${PAYOS_SIM_DIR:-$HOME/.villasync}"
KEY_FILE="$DIR/payos_sim_checksum.key"
PATH_FILE="$DIR/payos_sim_webhook_path"
dcl() { docker compose --env-file "$REPO/.env" -f "$REPO/infra/docker-compose.homelab.yml" -f "$REPO/infra/docker-compose.local.yml" "$@"; }

if [ "${1:-}" = "setup" ]; then
  HID="${2:-}"
  case "$HID" in ''|*[!0-9]*) echo "usage: payossim.sh setup <host-id>"; exit 2 ;; esac
  umask 077
  mkdir -p "$DIR"
  if [ ! -s "$KEY_FILE" ]; then
    openssl rand -hex 32 > "$KEY_FILE" || exit 1
    echo "test checksum key created: $KEY_FILE"
  else
    echo "test checksum key kept:    $KEY_FILE"
  fi
  OUT=$(dcl run --rm -T hostctl add-payos-channel -host-id "$HID" < "$KEY_FILE" 2>/dev/null)
  WEBHOOK_PATH=$(print -r -- "$OUT" | sed -n 's/^webhook_path=//p')
  if [ -z "$WEBHOOK_PATH" ]; then
    echo "hostctl did not create a channel. Run it without 2>/dev/null to see why:"
    echo "  dcl run --rm -T hostctl add-payos-channel -host-id $HID < $KEY_FILE"
    exit 1
  fi
  print -r -- "$WEBHOOK_PATH" > "$PATH_FILE"
  echo "channel created for host $HID; webhook path saved: $PATH_FILE (token length $(( ${#WEBHOOK_PATH} - 16 )))"
  exit 0
fi

if [ ! -s "$KEY_FILE" ] || [ ! -s "$PATH_FILE" ]; then
  echo "no test key or channel yet. Run: zsh scripts/dev/payossim.sh setup <host-id>"
  exit 2
fi
dcl run --rm -T payossim -url "http://api:8080$(< "$PATH_FILE")" "$@" < "$KEY_FILE" 2> >(grep -v '^ Container ' >&2)
