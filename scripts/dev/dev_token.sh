# Sourced by the staging scripts (zsh). Defines mint_dev_token, which puts a 15-minute dev JWT in
# $DEV_TOKEN. The signing key is read from the running api container into a local variable and is
# never printed; neither is the token.
#   source scripts/dev/dev_token.sh && mint_dev_token host_1 1 host
# Container name: API_CONTAINER (default villasync-api).

mint_dev_token() { # subject host-id role
  local sub="$1" hid="$2" role="$3" repo pair
  repo="${DEV_REPO:?DEV_REPO must point at the repo root}"
  export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"
  pair=$(docker inspect "${API_CONTAINER:-villasync-api}" --format '{{range .Config.Env}}{{println .}}{{end}}' | sed -n 's/^AUTH_JWT_SIGNING_KEY=//p')
  if [ -z "$pair" ]; then
    echo "signing key not set on the api container: cannot mint a dev token" >&2
    return 2
  fi
  DEV_TOKEN=$(cd "$repo/backend" && DEVTOKEN_PRIVATE_KEY="${pair#*:}" go run ./cmd/devtoken -kid "${pair%%:*}" -sub "$sub" -hid "$hid" -role "$role" 2>/dev/null | tail -1)
  pair=""
  if [ -z "$DEV_TOKEN" ]; then
    echo "devtoken produced nothing" >&2
    return 2
  fi
  echo "token minted: yes (sub=$sub host=$hid role=$role, length ${#DEV_TOKEN})"
}
