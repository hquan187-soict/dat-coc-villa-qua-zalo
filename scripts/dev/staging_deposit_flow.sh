#!/bin/zsh
# The core flow end to end on LOCAL STAGING, driven through the real API + the simulated webhook:
# hold -> VietQR (the amount the Mini App shows) -> signed PayOS webhook -> booking, for the full,
# duplicate, partial, overpaid, late and race cases. Reads Redis and Postgres between steps.
#   zsh scripts/dev/staging_deposit_flow.sh <property-id>
# Needs: staging up (api, postgres, redis), a verified bank account on the Host, and
#   zsh scripts/dev/payossim.sh setup <host-id>   (once).
# The hold API is what the Mini App calls; the on-phone screens (QR, countdown) need separate device testing.
set -u
HERE="${0:A:h}"
export DEV_REPO="${HERE:h:h}"
REPO="$DEV_REPO"
PID="${1:?usage: staging_deposit_flow.sh <property-id>}"
API="${API_URL:-http://127.0.0.1:8080}"
HID="${STAGING_HOST_ID:-1}"
ENV_NAME="${REDIS_KEY_ENV:-staging}"
source "$HERE/dev_token.sh"
mint_dev_token "host_$HID" "$HID" host || exit 2
TOKEN="$DEV_TOKEN"

OUT=$(mktemp -d); trap 'rm -rf "$OUT"' EXIT
FAIL=0
pass() { echo "PASS $1${2:+ — $2}"; }
fail() { echo "FAIL $1${2:+ — $2}"; FAIL=$((FAIL + 1)); }
ok()   { [ "$1" = "$2" ] && pass "$3" "$2" || fail "$3" "want $2, got $1"; }

q() { docker exec villasync-postgres psql -U villasync -d villasync -At -c "$1"; }
REDIS_PW=$(docker inspect villasync-api --format '{{range .Config.Env}}{{println .}}{{end}}' | sed -n 's|^REDIS_URL=redis://:\(.*\)@redis:6379/0$|\1|p')
redis() { docker exec -e REDISCLI_AUTH="$REDIS_PW" villasync-redis redis-cli "$@"; }

# Far-future nights, local to this run, so the calendar's existing bookings never collide.
day() { TZ=Asia/Ho_Chi_Minh date -v+"$1"d +%Y-%m-%d; }
night_key() { echo "${ENV_NAME}:villasync:hold_lock:${PID}_$(echo "$1" | tr -d -)"; }

# create_hold <room> <checkInDay> <nights> <idempotency-key> -> writes $OUT/hold.json, sets HTTP
create_hold() {
  local room="$1" ci; ci=$(day "$2"); local co; co=$(day "$(( $2 + $3 ))") key="$4"
  HTTP=$(curl -s -o "$OUT/hold.json" -w '%{http_code}' -X POST "$API/api/holds" \
    -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -H "Idempotency-Key: $key" \
    -d "{\"propertyId\":$PID,\"rooms\":[$room],\"checkIn\":\"$ci\",\"checkOut\":\"$co\",\"guestName\":\"Khach $key\"}")
  CHECKIN="$ci"
}
jget() { python3 -c "import json,sys;print(json.load(open('$OUT/hold.json')).get('$1',''))"; }
ACCT=$(q "SELECT account_no FROM host_bank_accounts WHERE host_id=$HID AND verified_at IS NOT NULL AND revoked_at IS NULL ORDER BY id LIMIT 1")
# pay <amount> <ref> [extra payossim args...] -> writes $OUT/sim.txt
pay() {
  local amt="$1" ref="$2"; shift 2
  zsh "$HERE/payossim.sh" -amount "$amt" -account "$ACCT" -description "CK $ref gui coc" "$@" > "$OUT/sim.txt" 2>&1
  SIM_STATUS=$(sed -n 's/^http_status=//p' "$OUT/sim.txt")
  SIM_RESP=$(sed -n 's/^response=//p' "$OUT/sim.txt")
}
bookings() { q "SELECT count(*) FROM bookings"; }
hold_field() { q "SELECT $2 FROM hold_locks WHERE id=$1"; }

echo "== property $PID, host $HID, env $ENV_NAME =="
ok "$(q "SELECT rolname||'|'||rolsuper::int||'|'||rolbypassrls::int FROM pg_roles WHERE rolname='villasync_app'")" "villasync_app|0|0" "app role non-super, non-bypass"

# ---- FULL: hold -> Redis lock -> exact deposit -> CONFIRMED booking ----
create_hold 0 120 1 "flow-full-$$"
ok "$HTTP" "201" "FULL: hold created"
REF=$(jget paymentRef); AMT=$(jget amount); HOLDID=$(jget holdId)
echo "   ref=$REF deposit=$AMT hold=$HOLDID checkIn=$CHECKIN"
KEY=$(night_key "$CHECKIN")
ok "$(redis EXISTS "$KEY")" "1" "FULL: Redis hold key exists"
TTL=$(redis TTL "$KEY"); [ "$TTL" -gt 900 ] && [ "$TTL" -le 1080 ] && pass "FULL: hard TTL in (900,1080]" "$TTL" || fail "FULL: hard TTL" "got $TTL"
B0=$(bookings)
pay "$AMT" "$REF"
ok "$SIM_STATUS" "200" "FULL: webhook accepted"
ok "$(hold_field "$HOLDID" status)" "CONFIRMED" "FULL: hold CONFIRMED"
ok "$(( $(bookings) - B0 ))" "1" "FULL: exactly one booking created"
ok "$(redis EXISTS "$KEY")" "0" "FULL: Redis lock released after confirm"
BID=$(hold_field "$HOLDID" booking_id)

# ---- DUPLICATE: same bank reference again -> no second booking ----
SIMREF=$(sed -n 's/^reference=//p' "$OUT/sim.txt" 2>/dev/null)
B1=$(bookings)
pay "$AMT" "$REF" -reference "$SIMREF"
echo "   duplicate response: $SIM_RESP"
echo "$SIM_RESP" | grep -q DUPLICATE && pass "DUP: reported DUPLICATE" || fail "DUP: status" "$SIM_RESP"
ok "$(( $(bookings) - B1 ))" "0" "DUP: no second booking (idempotent)"

# ---- PARTIAL: half the deposit -> PARTIAL_DEPOSIT_HOLD, remainder payable ----
create_hold 1 120 1 "flow-part-$$"
ok "$HTTP" "201" "PARTIAL: hold created"
REF=$(jget paymentRef); AMT=$(jget amount); HOLDID=$(jget holdId)
HALF=$(( AMT / 2 ))
pay "$HALF" "$REF"
ok "$(hold_field "$HOLDID" status)" "ACTIVE" "PARTIAL: hold stays ACTIVE (lock kept)"
ok "$(hold_field "$HOLDID" received_amount)" "$HALF" "PARTIAL: received accumulated"
echo "$SIM_RESP" | grep -q PARTIAL_DEPOSIT_HOLD && pass "PARTIAL: reported PARTIAL_DEPOSIT_HOLD" || fail "PARTIAL: status" "$SIM_RESP"
curl -s -o "$OUT/st.json" -w '%{http_code}' "$API/api/holds/$HOLDID" -H "Authorization: Bearer $TOKEN" >/dev/null
REMAIN=$(python3 -c "import json;print(json.load(open('$OUT/st.json'))['remainingAmount'])")
ok "$REMAIN" "$(( AMT - HALF ))" "PARTIAL: remaining = deposit - paid"

# ---- OVERPAID: more than the deposit -> CONFIRMED with OVERPAID flag ----
create_hold 2 120 1 "flow-over-$$"
REF=$(jget paymentRef); AMT=$(jget amount); HOLDID=$(jget holdId)
B2=$(bookings)
pay "$(( AMT + 50000 ))" "$REF"
ok "$(hold_field "$HOLDID" status)" "CONFIRMED" "OVER: hold CONFIRMED"
ok "$(hold_field "$HOLDID" payment_flag)" "OVERPAID" "OVER: flagged OVERPAID"
ok "$(( $(bookings) - B2 ))" "1" "OVER: booking created"

# ---- LATE: transfer dated past the hard TTL -> LATE_PAYMENT, no booking ----
create_hold 3 120 1 "flow-late-$$"
REF=$(jget paymentRef); AMT=$(jget amount); HOLDID=$(jget holdId)
B3=$(bookings)
pay "$AMT" "$REF" -at +25m
ok "$(hold_field "$HOLDID" status)" "ACTIVE" "LATE: hold not confirmed"
ok "$(hold_field "$HOLDID" payment_flag)" "LATE_PAYMENT" "LATE: flagged LATE_PAYMENT"
ok "$(( $(bookings) - B3 ))" "0" "LATE: no booking"

# ---- RACE: two holds, same free room+night, launched together -> one 201, one 409 ----
RCI=$(day 200); RCO=$(day 201)
body() { echo "{\"propertyId\":$PID,\"rooms\":[0],\"checkIn\":\"$RCI\",\"checkOut\":\"$RCO\",\"guestName\":\"Race $1\"}"; }
curl -s -o /dev/null -w '%{http_code}\n' -X POST "$API/api/holds" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -H "Idempotency-Key: race-a-$$" -d "$(body A)" > "$OUT/ra" &
curl -s -o /dev/null -w '%{http_code}\n' -X POST "$API/api/holds" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -H "Idempotency-Key: race-b-$$" -d "$(body B)" > "$OUT/rb" &
wait
CODES=$(cat "$OUT/ra" "$OUT/rb" | sort | tr '\n' ' ')
ok "$CODES" "201 409 " "RACE: exactly one winner (201) and one 409"

echo "== failures: $FAIL =="
[ "$FAIL" -eq 0 ]
