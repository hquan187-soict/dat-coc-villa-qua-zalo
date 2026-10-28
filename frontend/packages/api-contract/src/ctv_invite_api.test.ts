import { describe, expect, it } from "vitest";
import { createApiClient } from "./http_client";
import { createCtvInvite, joinWithInvite, normalizeInviteCode, revokeCtv } from "./ctv_invite_api";
import { callAt, jsonResponse, queuedFetch } from "./contract_test_fetch";

const SESSION = {
  kind: "session", token: "eyJhbGciOiJFZERTQSJ9.e30.sig", expiresAt: "2026-10-27T10:15:00Z",
  serverTime: "2026-10-27T10:00:00Z", hostId: 7, role: "ctv",
};

function client(fetchFn: ReturnType<typeof queuedFetch>) {
  return createApiClient({ fetchFn, baseUrl: "", getToken: () => "host-jwt" });
}

describe("normalizeInviteCode (cùng luật với server)", () => {
  it.each([
    ["VI-ABCDE-12345", "VIABCDE12345"],
    [" vi abcde 12345 ", "VIABCDE12345"],
    ["VI-OOIIL-12345", "VI0011112345"],
    ["VS-ABCDE-12345", null],
    ["VI-ABCDU-12345", null],
    ["VI-ABCDE-1234", null],
    ["VI-ABCDÊ-12345", null],
  ])("%s -> %s", (input, want) => {
    expect(normalizeInviteCode(input)).toBe(want);
  });
});

describe("createCtvInvite", () => {
  it("POST /api/ctv-invites (Bearer Host), parse mã VI-XXXXX-XXXXX", async () => {
    const fetchFn = queuedFetch(jsonResponse(201, { code: "VI-ABCDE-12345", expiresAt: "2026-10-29T10:00:00Z" }));
    const out = await createCtvInvite(client(fetchFn));
    const [url, init] = callAt(fetchFn, 0);
    expect([url, init.method, new Headers(init.headers).get("Authorization")]).toEqual(["/api/ctv-invites", "POST", "Bearer host-jwt"]);
    expect(out).toEqual({ code: "VI-ABCDE-12345", expiresAt: "2026-10-29T10:00:00Z" });
  });

  it("mã sai dạng -> bad_response", async () => {
    const fetchFn = queuedFetch(jsonResponse(201, { code: "VI-ABCDE", expiresAt: "2026-10-29T10:00:00Z" }));
    await expect(createCtvInvite(client(fetchFn))).rejects.toMatchObject({ code: "bad_response" });
  });

  it("409 too_many_invites -> ApiError", async () => {
    const fetchFn = queuedFetch(jsonResponse(409, { error: "too_many_invites" }));
    await expect(createCtvInvite(client(fetchFn))).rejects.toMatchObject({ status: 409, code: "too_many_invites" });
  });
});

describe("revokeCtv", () => {
  it("DELETE /api/ctvs/{userId}, 204", async () => {
    const fetchFn = queuedFetch(new Response(null, { status: 204 }));
    await expect(revokeCtv(client(fetchFn), "5550001")).resolves.toBeUndefined();
    expect(callAt(fetchFn, 0)[0]).toBe("/api/ctvs/5550001");
    expect(callAt(fetchFn, 0)[1].method).toBe("DELETE");
  });

  it.each([["../x"], [""], ["a b"], ["x".repeat(65)]])("userId sai (%s) -> không gọi fetch", async (id) => {
    const fetchFn = queuedFetch();
    await expect(revokeCtv(client(fetchFn), id)).rejects.toThrow(RangeError);
    expect(fetchFn).not.toHaveBeenCalled();
  });
});

describe("joinWithInvite", () => {
  it("POST /auth/zalo/join không Bearer, gửi mã đã chuẩn hóa + tên đã trim -> session", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, SESSION));
    const out = await joinWithInvite(client(fetchFn), "zalo-at-1", " vi-abcde-12345 ", "  Lan ");
    const [url, init] = callAt(fetchFn, 0);
    expect(url).toBe("/auth/zalo/join");
    expect(new Headers(init.headers).has("Authorization")).toBe(false);
    expect(JSON.parse(String(init.body))).toEqual({ accessToken: "zalo-at-1", code: "VIABCDE12345", displayName: "Lan" });
    expect(out.data).toEqual(SESSION);
  });

  it("choose_host không hợp lệ cho join -> bad_response", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { kind: "choose_host", hosts: [] }));
    await expect(joinWithInvite(client(fetchFn), "zalo-at-1", "VIABCDE12345", "Lan")).rejects.toMatchObject({ code: "bad_response" });
  });

  it.each([
    ["mã sai", "VI-ABC", "Lan"],
    ["tên rỗng", "VIABCDE12345", "   "],
    ["tên > 80", "VIABCDE12345", "Ơ".repeat(81)],
  ])("%s -> RangeError, không gọi fetch", async (_n, code, name) => {
    const fetchFn = queuedFetch();
    await expect(joinWithInvite(client(fetchFn), "zalo-at-1", code, name)).rejects.toThrow(RangeError);
    expect(fetchFn).not.toHaveBeenCalled();
  });
});
