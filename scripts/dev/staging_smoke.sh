#!/bin/zsh
# Staging smoke: authenticated calls against the local stack with a dev token minted in this shell.
#   zsh scripts/dev/staging_smoke.sh              8 read routes, prints HTTP codes
#   SMOKE_HOLD=1 zsh scripts/dev/staging_smoke.sh also creates one hold (a real Redis lock, 18 min)
# Address: API_URL (default http://127.0.0.1:8080). Host: SMOKE_HOST_ID (default 1).
set -u
HERE="${0:A:h}"
export DEV_REPO="${HERE:h:h}"
API="${API_URL:-http://127.0.0.1:8080}"
HID="${SMOKE_HOST_ID:-1}"
source "$HERE/dev_token.sh"
mint_dev_token "host_$HID" "$HID" host || exit 2
TOKEN="$DEV_TOKEN"

OUT=$(mktemp -d)
trap 'rm -rf "$OUT"' EXIT
FAILED=0
call() { # method path [json-body] [idempotency-key]
  local m="$1" p="$2" b="${3:-}" k="${4:-}"
  local args=(-s -o "$OUT/body" -w '%{http_code}' -X "$m" -H "Authorization: Bearer $TOKEN")
  [ -n "$b" ] && args+=(-H 'Content-Type: application/json' -d "$b")
  [ -n "$k" ] && args+=(-H "Idempotency-Key: $k")
  CODE=$(curl "${args[@]}" "$API$p")
  echo "$m $p -> $CODE"
  case "$CODE" in 2*) ;; *) FAILED=$((FAILED + 1)) ;; esac
}
show() { # python snippet working on d (the JSON body); only field names and counts are printed
  python3 -c "
import json,sys
try: d=json.load(open('$OUT/body'))
except Exception: print('  (body is not JSON)'); sys.exit()
$1"
}
TODAY=$(TZ=Asia/Ho_Chi_Minh date +%Y-%m-%d)
MONTH_START="${TODAY%-*}-01"

call GET /api/me;         show "print('  role=',d.get('role'),'hostId=',d.get('hostId'))"
call GET /api/properties; show "
items=d.get('properties') or []
print('  count=',len(items))
open('$OUT/pid','w').write(str(items[0]['id']) if items else '')"
PID=$(cat "$OUT/pid" 2>/dev/null)
call GET /api/bank-accounts; show "
items=d.get('accounts') or []
v=[a for a in items if a.get('status')=='verified']
print('  count=',len(items),'verified=',len(v))
open('$OUT/bid','w').write(str((v or [{}])[0].get('id','')))"
BID=$(cat "$OUT/bid" 2>/dev/null)
call GET "/api/bookings/arrivals?date=$TODAY";                   show "print('  arrivals=',len(d.get('arrivals') or []))"
call GET "/api/reports/deposits?from=$MONTH_START&to=$TODAY";    show "print('  rows=',len(d.get('items') or []))"
call GET /api/ctvs;                                               show "print('  ctvs=',len(d.get('ctvs') or []))"
call GET "/api/checkins/export?from=$TODAY&to=$TODAY";            echo "  (xlsx bytes: $(wc -c < "$OUT/body" | tr -d ' '))"
if [ -n "$PID" ]; then
  call GET "/api/properties/$PID/pricing"; show "print('  pricing set=', bool(d.get('pricing')))"
fi

if [ "${SMOKE_HOLD:-0}" = "1" ] && [ -n "$PID" ]; then
  NIGHT=$(TZ=Asia/Ho_Chi_Minh date -v+120d +%Y-%m-%d)
  NEXT=$(TZ=Asia/Ho_Chi_Minh date -v+121d +%Y-%m-%d)
  KEY="smoke-$(date +%s)"
  BODY="{\"propertyId\":$PID,\"rooms\":[0],\"checkIn\":\"$NIGHT\",\"checkOut\":\"$NEXT\",\"guestName\":\"Khach Smoke\",\"bankAccountId\":${BID:-0}}"
  FIELDS="('holdId','status','error','softExpiresAt','requiredAmount')"
  call POST /api/holds "$BODY" "$KEY"; show "print('  ', {k:d[k] for k in d if k in $FIELDS})
open('$OUT/hid','w').write(str(d.get('holdId') or ''))"
  HOLD=$(cat "$OUT/hid" 2>/dev/null)
  call POST /api/holds "$BODY" "$KEY"; show "print('  replay ->', {k:d[k] for k in d if k in $FIELDS})"
  [ -n "$HOLD" ] && { call GET "/api/holds/$HOLD"; show "print('  ', {k:d[k] for k in d if k in $FIELDS})"; }
  echo "property=$PID night=$NIGHT hold=${HOLD:-none}"
fi
echo "non-2xx responses: $FAILED"
[ "$FAILED" -eq 0 ]
