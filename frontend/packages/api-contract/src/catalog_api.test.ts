import { describe, expect, it } from "vitest";
import { createApiClient } from "./http_client";
import { createProperty, getAvailability, getMe, listProperties, updateProperty } from "./catalog_api";
import { callAt, jsonResponse, queuedFetch } from "./contract_test_fetch";

function client(fetchFn: ReturnType<typeof queuedFetch>) {
  return createApiClient({ fetchFn, baseUrl: "", getToken: () => "t" });
}

describe("catalog", () => {
  it("listProperties parse mảng property", async () => {
    const property = { id: 11, name: "Villa Sóc Sơn", roomCount: 4, allowedRooms: [0, 1, 2, 3], address: "Sóc Sơn, Hà Nội" };
    const fetchFn = queuedFetch(jsonResponse(200, { properties: [property] }));
    const out = await listProperties(client(fetchFn));
    expect(callAt(fetchFn, 0)[0]).toBe("/api/properties");
    expect(out).toEqual([property]);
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

  const created = { id: 42, name: "Villa Ba Vì", roomCount: 4, allowedRooms: [0, 1, 2, 3], address: "Ba Vì, Hà Nội" };

  it("createProperty POST /api/properties, trim tên + địa chỉ", async () => {
    const fetchFn = queuedFetch(jsonResponse(201, created));
    const out = await createProperty(client(fetchFn), { name: "  Villa Ba Vì ", roomCount: 4, address: " Ba Vì, Hà Nội " });
    const [url, init] = callAt(fetchFn, 0);
    expect([url, init.method]).toEqual(["/api/properties", "POST"]);
    expect(JSON.parse(String(init.body))).toEqual({ name: "Villa Ba Vì", roomCount: 4, address: "Ba Vì, Hà Nội" });
    expect(out).toEqual(created);
  });

  it("createProperty không có address -> gửi chuỗi rỗng (ô ASM 11 để trống)", async () => {
    const fetchFn = queuedFetch(jsonResponse(201, { ...created, address: "" }));
    await createProperty(client(fetchFn), { name: "Villa", roomCount: 2 });
    expect(JSON.parse(String(callAt(fetchFn, 0)[1].body))).toEqual({ name: "Villa", roomCount: 2, address: "" });
  });

  it.each([
    ["tên rỗng", { name: "   ", roomCount: 4 }],
    ["tên > 120", { name: "a".repeat(121), roomCount: 4 }],
    ["0 phòng", { name: "Villa", roomCount: 0 }],
    ["65 phòng", { name: "Villa", roomCount: 65 }],
    ["phòng không nguyên", { name: "Villa", roomCount: 2.5 }],
    ["địa chỉ > 300", { name: "Villa", roomCount: 4, address: "đ".repeat(301) }],
  ])("createProperty từ chối %s, không gọi fetch", async (_name, input) => {
    const fetchFn = queuedFetch();
    await expect(createProperty(client(fetchFn), input as never)).rejects.toThrow();
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("updateProperty PUT /api/properties/{id}, không gửi roomCount", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, created));
    await updateProperty(client(fetchFn), 42, { name: "Villa Ba Vì", address: "Ba Vì, Hà Nội" });
    const [url, init] = callAt(fetchFn, 0);
    expect([url, init.method]).toEqual(["/api/properties/42", "PUT"]);
    expect(JSON.parse(String(init.body))).toEqual({ name: "Villa Ba Vì", address: "Ba Vì, Hà Nội" });
  });

  it("updateProperty id sai -> RangeError, không gọi fetch", async () => {
    const fetchFn = queuedFetch();
    await expect(updateProperty(client(fetchFn), 0, { name: "X" })).rejects.toThrow(RangeError);
    expect(fetchFn).not.toHaveBeenCalled();
  });
});
