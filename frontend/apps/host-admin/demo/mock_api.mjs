// Mock of the Go API for the 8 admin screens: synthetic data, no real token, no real person.
// Run: node frontend/apps/host-admin/demo/mock_api.mjs (MOCK_PORT defaults to 8181, loopback only)
// Scenario switch: POST /__scenario/<full|empty|error>. /auth/session/refresh always answers, so
// the admin signs itself in without a JWT.
import http from "node:http";

const PORT = Number(process.env.MOCK_PORT ?? 8181);
const BADGE_ORIGIN = process.env.MOCK_BADGE_ORIGIN ?? "https://villasync.example";
let scenario = "full";

const vnDay = (offset = 0) => new Date(Date.now() + 7 * 3600_000 + offset * 86_400_000).toISOString().slice(0, 10);
const at = (day, hhmm) => `${day}T${hhmm}:00+07:00`;

let properties = [
  { id: 1, name: "Villa Hồ Tràm Sunrise", roomCount: 6, allowedRooms: [0, 1, 2, 3, 4, 5], address: "Tổ 3, ấp Hồ Tràm, xã Phước Thuận, Xuyên Mộc, Bà Rịa - Vũng Tàu" },
  { id: 2, name: "Villa Long Hải Biển Xanh", roomCount: 4, allowedRooms: [0, 1, 2, 3], address: "27 đường ven biển, thị trấn Long Hải, Long Điền, Bà Rịa - Vũng Tàu" },
  { id: 3, name: "Homestay Đà Lạt Thông Reo", roomCount: 3, allowedRooms: [0, 1, 2], address: "" },
  { id: 4, name: "Villa Phước Hải 2", roomCount: 5, allowedRooms: [0, 1, 2, 3, 4], address: "Khu phố Hải Tân, thị trấn Phước Hải, Đất Đỏ, Bà Rịa - Vũng Tàu" },
];

const checkedIn = new Map(); // bookingId -> ISO instant
function arrivalsFor(date) {
  const t = vnDay(0), y = vnDay(-1), m = vnDay(1);
  const row = (bookingId, propertyId, rooms, nights, guestName, done) => ({
    bookingId, propertyId, propertyName: properties.find((p) => p.id === propertyId)?.name ?? "", rooms,
    checkIn: date, checkOut: new Date(Date.parse(`${date}T00:00:00Z`) + nights * 86_400_000).toISOString().slice(0, 10),
    guestName, checkedInAt: checkedIn.get(bookingId) ?? done,
  });
  if (date === t) return [
    row(1041, 1, [0, 1, 2], 2, "Nguyễn Hoàng Minh", at(t, "13:42")),
    row(1042, 2, [0], 1, "Trần Thị Thu Hà", at(t, "14:05")),
    row(1043, 1, [4, 5], 3, "Lê Quốc Bảo", null),
    row(1044, 4, [1, 2], 2, "Phạm Ngọc Ánh", at(t, "15:20")),
    row(1045, 3, [0, 1, 2], 1, "Đỗ Gia Huy", null),
  ];
  if (date === y) return [
    row(1038, 2, [1, 2], 2, "Vũ Thanh Tùng", at(y, "14:31")),
    row(1039, 4, [0], 1, "Bùi Thị Mai", at(y, "16:02")),
  ];
  if (date === m) return [
    row(1046, 1, [3], 2, "Hoàng Đức Long", null),
    row(1047, 2, [3], 1, "Đặng Thuỳ Linh", null),
    row(1048, 4, [3, 4], 2, "Ngô Văn Sơn", null),
  ];
  return [];
}

function send(res, status, body) {
  res.writeHead(status, { "Content-Type": "application/json" });
  res.end(body === undefined ? "" : JSON.stringify(body));
}

function readJson(req) {
  return new Promise((resolve, reject) => {
    let raw = "";
    req.on("data", (c) => { raw += c; });
    req.on("end", () => { try { resolve(raw ? JSON.parse(raw) : {}); } catch (e) { reject(e); } });
    req.on("error", reject);
  });
}

http.createServer(async (req, res) => {
  const url = new URL(req.url ?? "/", "http://mock");
  const key = `${req.method} ${url.pathname}`;
  try {
    if (key.startsWith("POST /__scenario/")) { scenario = url.pathname.split("/").pop(); return send(res, 200, { scenario }); }
    if (key === "POST /auth/session/refresh") {
      const now = new Date();
      return send(res, 200, { kind: "session", token: "mock-design-session", expiresAt: new Date(now.getTime() + 900_000).toISOString(), serverTime: now.toISOString(), hostId: 1, role: "host" });
    }
    if (key === "GET /api/me") return send(res, 200, { sub: "host_1", hostId: 1, role: "host" });
    if (scenario === "error" && req.method === "GET") return send(res, 500, { error: "internal" });
    if (key === "GET /api/properties") return send(res, 200, { properties: scenario === "empty" ? [] : properties });
    if (key === "POST /api/properties") {
      const b = await readJson(req);
      const p = { id: properties.length + 1, name: b.name, roomCount: b.roomCount, allowedRooms: Array.from({ length: b.roomCount }, (_, i) => i), address: b.address ?? "" };
      properties = [...properties, p];
      return send(res, 201, p);
    }
    const put = /^PUT \/api\/properties\/(\d+)$/.exec(key);
    if (put) {
      const b = await readJson(req);
      properties = properties.map((p) => (p.id === Number(put[1]) ? { ...p, name: b.name, address: b.address ?? "", allowedRooms: Array.isArray(b.allowedRooms) ? b.allowedRooms : p.allowedRooms } : p));
      return send(res, 200, properties.find((p) => p.id === Number(put[1])));
    }
    if (/^DELETE \/api\/holds\/\d+$/.test(key)) { res.writeHead(204); return res.end(); }
    if (key === "GET /api/bookings/arrivals") return send(res, 200, { arrivals: scenario === "empty" ? [] : arrivalsFor(url.searchParams.get("date") ?? vnDay(0)) });
    const ci = /^POST \/api\/bookings\/(\d+)\/checkin$/.exec(key);
    if (ci) { await readJson(req); checkedIn.set(Number(ci[1]), new Date().toISOString()); res.writeHead(204); return res.end(); }
    // ---- the six older admin screens ----
    const av = /^GET \/api\/properties\/(\d+)\/availability$/.exec(key);
    if (av) {
      const p = properties.find((x) => x.id === Number(av[1]));
      const from = url.searchParams.get("from"), to = url.searchParams.get("to");
      const nights = [];
      for (let t = Date.parse(`${from}T00:00:00Z`), i = 0; t < Date.parse(`${to}T00:00:00Z`); t += 86_400_000, i += 1) {
        const dow = new Date(t).getUTCDay();
        const weekend = dow === 5 || dow === 6;
        nights.push({ night: new Date(t).toISOString().slice(0, 10), bookedRooms: i < 2 ? [0, 1, 2] : weekend ? [0, 1, 2, 3] : i === 8 ? [4] : [], heldRooms: i === 3 ? [1] : [] });
      }
      return send(res, 200, { propertyId: p.id, from, to, allowedRooms: p.allowedRooms.filter((r) => r !== 5), nights: scenario === "empty" ? nights.map((n) => ({ ...n, bookedRooms: [], heldRooms: [] })) : nights });
    }
    if (key === "GET /api/reports/deposits") {
      const t = vnDay(0), dep = (n) => vnDay(n);
      const row = (holdId, ref, pid, nights, rooms, total, received, status, flag, bookingId, by, at_) => ({
        holdId, paymentRef: ref, propertyId: pid, propertyName: properties.find((p) => p.id === pid).name, checkIn: dep(3), checkOut: dep(3 + nights), rooms,
        requiredAmount: Math.round(total * 0.3), receivedAmount: received, totalAmount: total, status, paymentFlag: flag, bookingId, createdBy: by, createdAt: at_ });
      const items = [
        row(318, "VS7K2M9QPA", 1, 2, [0, 1], 9_600_000, 2_880_000, "CONFIRMED", null, 1041, "ctv_lan", at(t, "09:12")),
        row(317, "VS3D8HN4TZ", 2, 1, [0], 2_200_000, 0, "ACTIVE", null, null, "ctv_minh", at(t, "08:47")),
        row(316, "VS9QW5RB2C", 1, 3, [4, 5], 14_400_000, 4_320_000, "LATE_PAYMENT", "LATE_PAYMENT", null, "ctv_lan", at(dep(-1), "23:41")),
        row(315, "VS1ZQJRNKM", 4, 2, [1, 2], 7_800_000, 2_840_000, "CONFIRMED", "OVERPAID", 1044, "ctv_hoa", at(dep(-1), "16:05")),
        row(314, "VS5T6YHB8N", 3, 1, [0, 1, 2], 4_500_000, 0, "EXPIRED", null, null, "ctv_minh", at(dep(-2), "21:30")),
        row(313, "VS2C4VX7LD", 2, 2, [1, 2], 8_800_000, 2_640_000, "CONFIRMED", null, 1038, null, at(dep(-3), "10:18")),
      ];
      const stay = url.searchParams.get("stay");
      const pidFilter = Number(url.searchParams.get("propertyId") ?? 0);
      const filtered = items.filter((it) => (!pidFilter || it.propertyId === pidFilter) && (!stay || (it.checkIn <= stay && it.checkOut > stay)));
      return send(res, 200, { items: scenario === "empty" ? [] : filtered, nextCursor: null });
    }
    if (key === "GET /api/ctvs") return send(res, 200, { ctvs: scenario === "empty" ? [] : [
      { userId: "4836109300000000101", displayName: "Lan (lễ tân Hồ Tràm)", role: "ctv", createdAt: at(vnDay(-40), "09:00"), revokedAt: null },
      { userId: "4836109300000000102", displayName: "Minh", role: "ctv", createdAt: at(vnDay(-21), "14:20"), revokedAt: null },
      { userId: "4836109300000000103", displayName: "Hoa (Phước Hải)", role: "ctv", createdAt: at(vnDay(-9), "19:45"), revokedAt: null },
      { userId: "4836109300000000104", displayName: "Tuấn", role: "ctv", createdAt: at(vnDay(-60), "08:10"), revokedAt: at(vnDay(-12), "11:00") },
    ] });
    if (key === "GET /api/invites") return send(res, 200, { invites: scenario === "empty" ? [] : [
      { id: "a3".repeat(28) + "89abcdef", createdBy: "host_1", createdAt: at(vnDay(0), "08:05"), expiresAt: at(vnDay(2), "08:05") },
      { id: "5c".repeat(28) + "0412fe9a", createdBy: "host_1", createdAt: at(vnDay(-1), "17:30"), expiresAt: at(vnDay(1), "17:30") },
    ] });
    if (key === "POST /api/ctv-invites") return send(res, 201, { code: "VI-7K2M9-QPA4T", expiresAt: at(vnDay(2), "09:00") });
    if (key === "GET /api/bank-accounts") return send(res, 200, { accounts: scenario === "empty" ? [] : [
      { id: 1, bankBin: "970436", accountNo: "0011001234567", accountName: "NGUYEN VAN CHU", status: "verified", verifiedAt: at(vnDay(-30), "10:02"), verifyExpiresAt: null, createdAt: at(vnDay(-30), "09:40") },
      { id: 2, bankBin: "970422", accountNo: "0680123456789", accountName: "NGUYEN VAN CHU", status: "pending", verifiedAt: null, verifyExpiresAt: null, createdAt: at(vnDay(-1), "15:12") },
      { id: 3, bankBin: "970415", accountNo: "102870001234", accountName: "CONG TY VILLA HO TRAM", status: "revoked", verifiedAt: at(vnDay(-200), "10:00"), verifyExpiresAt: null, createdAt: at(vnDay(-200), "09:00") },
    ] });
    if (/^POST \/api\/bank-accounts\/\d+\/verify-code$/.test(key)) return send(res, 200, { code: "VF7K2M9QPA", amount: 2000, expiresAt: at(vnDay(0), "23:59"), qr: "00020101021238570010A000000727012700069704220113068012345678902080QRIBFTTA5303704540420005802VN62140810VF7K2M9QPA6304ABCD" });
    const badge = /^(POST|DELETE) \/api\/properties\/(\d+)\/truststay-badge$/.exec(key);
    if (badge) {
      if (badge[1] === "DELETE") { res.writeHead(204); return res.end(); }
      if (Number(badge[2]) === 3) return send(res, 409, { error: "no_verified_bank_account" });
      const token = "b" + String(badge[2]).padStart(3, "0") + "Qm7xK2pV9sT4wY8z.A1cD6eF3gH5jL0nR";
      return send(res, 200, { url: `${BADGE_ORIGIN}/v/${token}`, token });
    }
    const pr = /^GET \/api\/properties\/(\d+)\/pricing$/.exec(key);
    if (pr) {
      if (Number(pr[1]) === 3 || scenario === "empty") return send(res, 200, { pricing: null, overrides: [] });
      return send(res, 200, { pricing: { weekdayRate: 1_200_000, weekendRate: 1_600_000, depositPercent: 30, updatedAt: at(vnDay(-3), "10:15") },
        overrides: [{ night: vnDay(18), rate: 2_400_000 }, { night: vnDay(19), rate: 2_400_000 }, { night: vnDay(49), rate: 3_200_000 }] });
    }
    if (/^PUT \/api\/properties\/\d+\/pricing$/.test(key)) { const b = await readJson(req); return send(res, 200, { ...b, updatedAt: new Date().toISOString() }); }
    return send(res, 404, { error: "not_found" });
  } catch (e) {
    console.error("mock error:", e instanceof Error ? e.name : "unknown");
    return send(res, 500, { error: "mock_failure" });
  }
}).listen(PORT, "127.0.0.1", () => console.log(`mock api on ${PORT}`));
