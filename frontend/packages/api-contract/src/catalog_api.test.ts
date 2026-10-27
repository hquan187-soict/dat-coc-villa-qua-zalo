import { describe, expect, it } from "vitest";
import { createApiClient } from "./http_client";
import { getAvailability, getMe, listProperties } from "./catalog_api";
import { callAt, jsonResponse, queuedFetch } from "./contract_test_fetch";

function client(fetchFn: ReturnType<typeof queuedFetch>) {
  return createApiClient({ fetchFn, baseUrl: "", getToken: () => "t" });
}

describe("catalog", () => {
  it("listProperties parse mảng property", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { properties: [{ id: 11, name: "Villa Sóc Sơn", roomCount: 4, allowedRooms: [0, 1, 2, 3] }] }));
    const out = await listProperties(client(fetchFn));
    expect(callAt(fetchFn, 0)[0]).toBe("/api/properties");
    expect(out).toEqual([{ id: 11, name: "Villa Sóc Sơn", roomCount: 4, allowedRooms: [0, 1, 2, 3] }]);
  });

  it("getAvailability gửi from/to qua query, parse từng đêm", async () => {
    const body = {
      propertyId: 11, from: "2026-11-01", to: "2026-11-03", allowedRooms: [0, 1],
      nights: [{ night: "2026-11-01", bookedRooms: [0], heldRooms: [] }, { night: "2026-11-02", bookedRooms: [], heldRooms: [1] }],
    };
    const fetchFn = queuedFetch(jsonResponse(200, body));
    const out = await getAvailability(client(fetchFn), 11, "2026-11-01", "2026-11-03");
    expect(callAt(fetchFn, 0)[0]).toBe("/api/properties/11/availability?from=2026-11-01&to=2026-11-03");
    expect(out.nights[1]?.heldRooms).toEqual([1]);
  });

  it("getAvailability ngày sai -> không gọi fetch", async () => {
    const fetchFn = queuedFetch();
    await expect(getAvailability(client(fetchFn), 11, "2026-11-01", "x")).rejects.toThrow();
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("getMe trả role", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { sub: "ctv_1", hostId: 1, role: "ctv" }));
    await expect(getMe(client(fetchFn))).resolves.toEqual({ sub: "ctv_1", hostId: 1, role: "ctv" });
  });

  it("không có token -> không gửi Authorization", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { properties: [] }));
    await listProperties(createApiClient({ fetchFn, baseUrl: "", getToken: () => null }));
    expect(new Headers(callAt(fetchFn, 0)[1].headers).has("Authorization")).toBe(false);
  });
});
