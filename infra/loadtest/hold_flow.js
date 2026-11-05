// VillaSync "giữ căn" load test. N virtual users reserve a hold then poll its QR
// status, the hot path that takes a Redis dual-TTL lock + a Postgres commit under RLS.
//
//   k6 run -e BASE_URL=http://127.0.0.1:8080 -e TOKEN=<ctv-jwt> -e PROPERTY_ID=1 \
//           -e ROOM_COUNT=4 -e VUS=20 -e DURATION=30s infra/loadtest/hold_flow.js
//
// TOKEN + PROPERTY_ID come from a seeded CTV + property. The CI network blocks Zalo, so
// this runs against the home-lab stack, not in CI.
//
// The seed must also give the Host a VERIFIED bank account: POST /api/holds answers 409
// no_verified_bank_account otherwise, and the run would measure a rejection path, not the hold.
import http from "k6/http";
import { check, sleep } from "k6";
import { Trend } from "k6/metrics";

const BASE_URL = __ENV.BASE_URL || "http://127.0.0.1:8080";
const TOKEN = __ENV.TOKEN || "";
const PROPERTY_ID = Number(__ENV.PROPERTY_ID || "1");
// Rooms the seeded property actually allows (allowed_mask). Asking for a room outside it is a
// 409 rooms_unavailable, which measures validation instead of the lock + commit path.
const ROOM_COUNT = Math.max(1, Number(__ENV.ROOM_COUNT || "4"));

const reserveLatency = new Trend("hold_reserve_ms", true);

// 409 is a NORMAL outcome here: two VUs racing for the same room is exactly what the dual-TTL lock
// is for. Left at k6's default (2xx/3xx = pass) every legitimate conflict would count towards
// http_req_failed and the error threshold would report congestion that does not exist.
http.setResponseCallback(http.expectedStatuses(200, 201, 409));

export const options = {
  vus: Number(__ENV.VUS || "20"),
  duration: __ENV.DURATION || "30s",
  thresholds: {
    http_req_duration: ["p(95)<500"], // 95th percentile under 500ms
    http_req_failed: ["rate<0.01"], // under 1% unexpected statuses (409 is expected, see above)
  },
};

function day(offset) {
  const d = new Date(Date.now() + offset * 86400000);
  return d.toISOString().slice(0, 10);
}

export default function () {
  const headers = {
    "Content-Type": "application/json",
    Authorization: `Bearer ${TOKEN}`,
    // Distinct key per press (one hold per key); unique across VU+iter to measure throughput.
    "Idempotency-Key": `k6-${__VU}-${__ITER}-${Date.now()}`,
  };
  // Spread check-in dates across VUs so most iterations reserve different nights (throughput, not
  // pure lock contention). A small overlap still exercises the Lua check-and-set path.
  const checkIn = day(30 + (__VU % 14));
  const body = JSON.stringify({
    propertyId: PROPERTY_ID,
    rooms: [__VU % ROOM_COUNT],
    checkIn,
    checkOut: day(31 + (__VU % 14)),
    guestName: `Khach Tai ${__VU}`,
  });

  const res = http.post(`${BASE_URL}/api/holds`, body, { headers });
  reserveLatency.add(res.timings.duration);
  const reserved = check(res, {
    "reserve 201/409": (r) => r.status === 201 || r.status === 200 || r.status === 409,
  });
  // A 409 carrying this code means the seed is wrong, not that the system is under contention.
  check(res, {
    "bank account verified in seed": (r) => r.status !== 409 || !String(r.body).includes("no_verified_bank_account"),
    "pricing configured in seed": (r) => r.status !== 409 || !String(r.body).includes("pricing_not_configured"),
  });

  if (reserved && res.status < 300) {
    const holdId = res.json("holdId");
    if (holdId) {
      const poll = http.get(`${BASE_URL}/api/holds/${holdId}`, { headers });
      check(poll, { "status 200": (r) => r.status === 200 });
    }
  }
  sleep(1);
}
