import { describe, expect, it } from "vitest";
import { createApiClient } from "./http_client";
import { listArrivals, submitCheckin } from "./checkin_api";
import { callAt, jsonResponse, queuedFetch } from "./contract_test_fetch";

const ARRIVAL = {
  bookingId: 740, propertyId: 11, propertyName: "Villa Sương", rooms: [0, 2],
  checkIn: "2026-11-05", checkOut: "2026-11-06", guestName: "Nguyễn Văn A", checkedInAt: null,
};

function client(fetchFn: ReturnType<typeof queuedFetch>) {
  return createApiClient({ fetchFn, baseUrl: "", getToken: () => "jwt" });
}

describe("listArrivals", () => {
  it("GET mặc định hôm nay (không query); parse danh sách", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { arrivals: [ARRIVAL, { ...ARRIVAL, bookingId: 741, checkedInAt: "2026-11-05T07:00:00Z" }] }));
    const out = await listArrivals(client(fetchFn));
    expect(callAt(fetchFn, 0)[0]).toBe("/api/bookings/arrivals");
    expect(out.map((a) => a.bookingId)).toEqual([740, 741]);
    expect(out[1]?.checkedInAt).toBe("2026-11-05T07:00:00Z");
  });

  it("có date -> gửi qua query, validate định dạng ngày", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { arrivals: [] }));
    await listArrivals(client(fetchFn), "2026-11-05");
    expect(callAt(fetchFn, 0)[0]).toBe("/api/bookings/arrivals?date=2026-11-05");
    const none = queuedFetch();
    await expect(listArrivals(client(none), "05/11/2026")).rejects.toThrow();
    expect(none).not.toHaveBeenCalled();
  });

  it("thiếu trường -> bad_response", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { arrivals: [{ bookingId: 740 }] }));
    await expect(listArrivals(client(fetchFn))).rejects.toMatchObject({ code: "bad_response" });
  });
});

describe("submitCheckin", () => {
  it("POST /api/bookings/{id}/checkin với đúng {idNumber, fullName}, 204", async () => {
    const fetchFn = queuedFetch(new Response(null, { status: 204 }));
    await submitCheckin(client(fetchFn), 740, { idNumber: "001099012345", fullName: "  Nguyễn Văn A " });
    const [url, init] = callAt(fetchFn, 0);
    expect([url, init.method]).toEqual(["/api/bookings/740/checkin", "POST"]);
    expect(JSON.parse(String(init.body))).toEqual({ idNumber: "001099012345", fullName: "Nguyễn Văn A" });
  });

  it("CCCD sai -> RangeError/validation, không gọi fetch", async () => {
    const fetchFn = queuedFetch();
    await expect(submitCheckin(client(fetchFn), 740, { idNumber: "123", fullName: "A" })).rejects.toThrow();
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("bookingId sai -> không gọi fetch", async () => {
    const fetchFn = queuedFetch();
    await expect(submitCheckin(client(fetchFn), 0, { idNumber: "001099012345", fullName: "A" })).rejects.toThrow(RangeError);
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("409 already_checked_in -> ApiError giữ mã", async () => {
    const fetchFn = queuedFetch(jsonResponse(409, { error: "already_checked_in" }));
    await expect(submitCheckin(client(fetchFn), 740, { idNumber: "001099012345", fullName: "A" })).rejects.toMatchObject({ status: 409, code: "already_checked_in" });
  });
});
