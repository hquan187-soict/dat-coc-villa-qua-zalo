import { describe, expect, it } from "vitest";
import { ApiError, NetworkError, createApiClient } from "./http_client";
import { createHold, getHoldStatus, requestPaymentQr } from "./holds_api";
import { callAt, jsonResponse, queuedFetch } from "./contract_test_fetch";

const input = { propertyId: 11, rooms: [2, 0], checkIn: "2026-11-01", checkOut: "2026-11-03", guestName: " Nguyễn Văn A " }; // tổng hợp
const created = {
  holdId: 9, paymentRef: "VS7K3M9QX2", amount: 500000, totalAmount: 5000000,
  qr: "000201010212", softExpiresAt: "2026-10-27T03:15:00Z", hardExpiresAt: "2026-10-27T03:18:00Z",
};
const key = "4f9c2a7e-1b3d-4c5e-8f6a-7b8c9d0e1f2a";

function client(fetchFn: ReturnType<typeof queuedFetch>) {
  return createApiClient({ fetchFn, baseUrl: "https://api.test", getToken: () => "tok.en.x" });
}

describe("createHold", () => {
  it("POST JSON + Idempotency-Key + Bearer; 201 -> hold + giờ server từ header Date", async () => {
    const fetchFn = queuedFetch(jsonResponse(201, created, { Date: "Tue, 27 Oct 2026 03:00:00 GMT" }));
    const out = await createHold(client(fetchFn), input, key);

    const [url, init] = callAt(fetchFn, 0);
    const headers = new Headers(init.headers);
    expect(url).toBe("https://api.test/api/holds");
    expect(init.method).toBe("POST");
    expect(headers.get("Idempotency-Key")).toBe(key);
    expect(headers.get("Authorization")).toBe("Bearer tok.en.x");
    expect(JSON.parse(String(init.body))).toEqual({ ...input, guestName: "Nguyễn Văn A" });
    expect(out.data).toEqual(created);
    // Date has 1s resolution (truncated): true server time is in [D, D+1s) -> midpoint.
    expect(out.serverTimeMs).toBe(Date.parse("2026-10-27T03:00:00Z") + 500);
    expect(out.receivedAtMs).toBeGreaterThanOrEqual(out.sentAtMs);
  });

  it("201 có serverTime (ms) -> thắng header Date (chỉ chính xác tới giây)", async () => {
    const withTime = { ...created, serverTime: "2026-10-27T03:00:00.734Z" };
    const fetchFn = queuedFetch(jsonResponse(201, withTime, { Date: "Tue, 27 Oct 2026 03:00:00 GMT" }));
    const out = await createHold(client(fetchFn), input, key);
    expect(out.serverTimeMs).toBe(Date.parse("2026-10-27T03:00:00.734Z"));
  });

  it.each([
    ["phòng trùng", { ...input, rooms: [1, 1] }],
    ["phòng > 63", { ...input, rooms: [64] }],
    ["không phòng", { ...input, rooms: [] }],
    ["tên rỗng", { ...input, guestName: "   " }],
    ["tên > 100 ký tự", { ...input, guestName: "a".repeat(101) }],
    ["ngày sai", { ...input, checkIn: "2026-11-1" }],
    ["checkout <= checkin", { ...input, checkOut: "2026-11-01" }],
    ["field lạ depositAmount", { ...input, depositAmount: 1 }],
  ])("%s -> từ chối, KHÔNG gọi fetch", async (_name, bad) => {
    const fetchFn = queuedFetch();
    await expect(createHold(client(fetchFn), bad, key)).rejects.toThrow();
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("Idempotency-Key sai định dạng -> không gọi fetch", async () => {
    const fetchFn = queuedFetch();
    await expect(createHold(client(fetchFn), input, "short")).rejects.toThrow();
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("409 room_held -> ApiError có status + code", async () => {
    const fetchFn = queuedFetch(jsonResponse(409, { error: "room_held" }));
    const err = await createHold(client(fetchFn), input, key).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 409, code: "room_held" });
  });

  it("mất mạng (fetch reject) -> NetworkError (được phép retry cùng key)", async () => {
    const fetchFn = queuedFetch(new TypeError("Failed to fetch"));
    await expect(createHold(client(fetchFn), input, key)).rejects.toBeInstanceOf(NetworkError);
  });

  it("201 thiếu qr -> ApiError bad_response (không tin body server mù quáng)", async () => {
    const { qr: _drop, ...noQr } = created;
    const fetchFn = queuedFetch(jsonResponse(201, noQr));
    await expect(createHold(client(fetchFn), input, key)).rejects.toMatchObject({ code: "bad_response" });
  });
});

describe("getHoldStatus / requestPaymentQr", () => {
  const status = {
    holdId: 9, propertyId: 11, rooms: [0, 2], checkIn: "2026-11-01", checkOut: "2026-11-03",
    paymentRef: "VS7K3M9QX2", status: "ACTIVE", paymentFlag: null, requiredAmount: 500000,
    receivedAmount: 300000, remainingAmount: 200000, totalAmount: 5000000, payable: true,
    softExpiresAt: "2026-10-27T03:15:00Z", hardExpiresAt: "2026-10-27T03:18:00Z", bookingId: null,
    serverTime: "2026-10-27T03:05:00.250Z",
  };

  it("GET /api/holds/{id}; serverTime trong body thắng header Date", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, status, { Date: "Tue, 27 Oct 2026 09:00:00 GMT" }));
    const out = await getHoldStatus(client(fetchFn), 9);
    expect(callAt(fetchFn, 0)[0]).toBe("https://api.test/api/holds/9");
    expect(out.data.status).toBe("ACTIVE");
    expect(out.serverTimeMs).toBe(Date.parse("2026-10-27T03:05:00.250Z"));
  });

  it("status lạ -> bad_response", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { ...status, status: "PAID" }));
    await expect(getHoldStatus(client(fetchFn), 9)).rejects.toMatchObject({ code: "bad_response" });
  });

  it("POST /api/holds/{id}/payment-qr body {} -> QR phần còn lại", async () => {
    const qr = { holdId: 9, paymentRef: "VS7K3M9QX2", amount: 200000, qr: "0002", softExpiresAt: status.softExpiresAt, hardExpiresAt: status.hardExpiresAt };
    const fetchFn = queuedFetch(jsonResponse(200, qr));
    const out = await requestPaymentQr(client(fetchFn), 9);
    const [url, init] = callAt(fetchFn, 0);
    expect(url).toBe("https://api.test/api/holds/9/payment-qr");
    expect(init.method).toBe("POST");
    expect(JSON.parse(String(init.body))).toEqual({});
    expect(out.data.amount).toBe(200000);
  });

  it.each([0, -1, 1.5])("holdId %s không hợp lệ -> không gọi fetch", async (id) => {
    const fetchFn = queuedFetch();
    await expect(getHoldStatus(client(fetchFn), id)).rejects.toThrow();
    expect(fetchFn).not.toHaveBeenCalled();
  });
});
