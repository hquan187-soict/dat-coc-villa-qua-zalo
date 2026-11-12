import { describe, expect, it } from "vitest";
import { createApiClient } from "./http_client";
import {
  deleteRateOverride,
  getDepositReport,
  getPricing,
  listCtvs,
  overridesInputSchema,
  pricingInputSchema,
  putPricing,
  putRateOverrides,
} from "./admin_api";
import { callAt, jsonResponse, queuedFetch } from "./contract_test_fetch";

const client = (fetchFn: ReturnType<typeof queuedFetch>) => createApiClient({ fetchFn, baseUrl: "", getToken: () => "t" });

describe("pricingInputSchema = DB CHECK của property_pricing", () => {
  it.each([
    ["giá 0", { weekdayRate: 0, weekendRate: 1, depositPercent: 10 }],
    ["giá > 1e9", { weekdayRate: 1, weekendRate: 1_000_000_001, depositPercent: 10 }],
    ["giá lẻ", { weekdayRate: 1.5, weekendRate: 1, depositPercent: 10 }],
    ["% = 0", { weekdayRate: 1, weekendRate: 1, depositPercent: 0 }],
    ["% = 101", { weekdayRate: 1, weekendRate: 1, depositPercent: 101 }],
    ["field lạ", { weekdayRate: 1, weekendRate: 1, depositPercent: 10, hostId: 2 }],
  ])("%s -> từ chối", (_n, v) => {
    expect(pricingInputSchema.safeParse(v).success).toBe(false);
  });

  it("biên hợp lệ 1 / 1e9 / 1..100", () => {
    expect(pricingInputSchema.safeParse({ weekdayRate: 1, weekendRate: 1_000_000_000, depositPercent: 100 }).success).toBe(true);
  });
});

describe("overridesInputSchema", () => {
  const today = "2026-10-27";
  const ok = (night: string, rate = 2_000_000) => ({ night, rate });
  it.each([
    ["rỗng", []],
    ["> 90 đêm", Array.from({ length: 91 }, (_, i) => ok(`2027-0${1 + Math.floor(i / 28)}-${String(1 + (i % 28)).padStart(2, "0")}`))],
    ["đêm quá khứ", [ok("2026-10-26")]],
    ["quá 730 ngày", [ok("2028-10-27")]],
    ["trùng đêm", [ok("2026-11-01"), ok("2026-11-01", 1)]],
    ["giá 0", [ok("2026-11-01", 0)]],
  ])("%s -> từ chối", (_n, overrides) => {
    expect(overridesInputSchema(today).safeParse({ overrides }).success).toBe(false);
  });

  it("hôm nay..+730 hợp lệ", () => {
    expect(overridesInputSchema(today).safeParse({ overrides: [ok(today), ok("2028-10-26")] }).success).toBe(true);
  });
});

describe("pricing API", () => {
  it("getPricing chưa cài giá -> pricing null", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { pricing: null, overrides: [] }));
    await expect(getPricing(client(fetchFn), 11)).resolves.toEqual({ pricing: null, overrides: [] });
    expect(callAt(fetchFn, 0)[0]).toBe("/api/properties/11/pricing");
  });

  it("putPricing PUT body hợp lệ; input sai -> không gọi fetch", async () => {
    const saved = { weekdayRate: 1_500_000, weekendRate: 2_000_000, depositPercent: 30, updatedAt: "2026-10-27T02:00:00Z" };
    const fetchFn = queuedFetch(jsonResponse(200, saved));
    await putPricing(client(fetchFn), 11, { weekdayRate: 1_500_000, weekendRate: 2_000_000, depositPercent: 30 });
    const [url, init] = callAt(fetchFn, 0);
    expect([url, init.method]).toEqual(["/api/properties/11/pricing", "PUT"]);
    await expect(putPricing(client(fetchFn), 11, { weekdayRate: 0, weekendRate: 1, depositPercent: 1 })).rejects.toThrow();
    expect(fetchFn).toHaveBeenCalledTimes(1);
  });

  it("putRateOverrides + deleteRateOverride (204 không body)", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { upserted: 1 }), new Response(null, { status: 204 }));
    await expect(putRateOverrides(client(fetchFn), 11, { overrides: [{ night: "2026-11-01", rate: 3_000_000 }] }, "2026-10-27")).resolves.toBe(1);
    await expect(deleteRateOverride(client(fetchFn), 11, "2026-11-01")).resolves.toBeUndefined();
    expect(callAt(fetchFn, 1)).toEqual(["/api/properties/11/rate-overrides/2026-11-01", expect.objectContaining({ method: "DELETE" })]);
  });
});

describe("listCtvs / getDepositReport", () => {
  it("listCtvs parse revokedAt null|time", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { ctvs: [{ userId: "ctv_1", displayName: "Lan", role: "ctv", createdAt: "2026-10-01T00:00:00Z", revokedAt: null }] }));
    const out = await listCtvs(client(fetchFn));
    expect(out[0]?.displayName).toBe("Lan");
  });

  it("getDepositReport gửi from/to/limit/cursor; parse cờ + nextCursor", async () => {
    const item = {
      holdId: 9, paymentRef: "VS7K3M9QX2", propertyId: 11, propertyName: "Villa", checkIn: "2026-11-01", checkOut: "2026-11-03",
      rooms: [0], requiredAmount: 500000, receivedAmount: 600000, totalAmount: 5000000, status: "CONFIRMED",
      paymentFlag: "OVERPAID", bookingId: 77, createdBy: "ctv_1", createdAt: "2026-10-27T02:15:00Z",
    };
    const fetchFn = queuedFetch(jsonResponse(200, { items: [item], nextCursor: "abc" }));
    const out = await getDepositReport(client(fetchFn), { from: "2026-10-01", to: "2026-10-27", limit: 50, cursor: "xyz" });
    expect(callAt(fetchFn, 0)[0]).toBe("/api/reports/deposits?from=2026-10-01&to=2026-10-27&limit=50&cursor=xyz");
    expect(out.items[0]?.paymentFlag).toBe("OVERPAID");
    expect(out.nextCursor).toBe("abc");
  });
});
