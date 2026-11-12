import { describe, expect, it } from "vitest";
import { ApiError, createApiClient } from "./http_client";
import { exchangeZaloToken, logoutSession, refreshSession } from "./auth_api";
import { callAt, jsonResponse, queuedFetch } from "./contract_test_fetch";

const ZALO_TOKEN = "zalo-at-gia-khong-phai-token-that"; // giả; token Zalo = ASCII in được
const SESSION = {
  kind: "session", token: "eyJhbGciOiJFZERTQSJ9.e30.sig", expiresAt: "2026-10-27T10:15:00Z",
  serverTime: "2026-10-27T10:00:00.250Z", hostId: 7, role: "ctv",
};

// A logged-in client: the exchange must still never send its bearer token.
function client(fetchFn: ReturnType<typeof queuedFetch>) {
  return createApiClient({ fetchFn, baseUrl: "https://api.example.vn", getToken: () => "old-jwt" });
}

describe("exchangeZaloToken", () => {
  it("POST /auth/zalo/exchange chỉ gửi accessToken, không Authorization; parse session + serverTime", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, SESSION));
    const out = await exchangeZaloToken(client(fetchFn), ZALO_TOKEN);
    const [url, init] = callAt(fetchFn, 0);
    expect(url).toBe("https://api.example.vn/auth/zalo/exchange");
    expect(init.method).toBe("POST");
    expect(JSON.parse(String(init.body))).toEqual({ accessToken: ZALO_TOKEN });
    expect(new Headers(init.headers).has("Authorization")).toBe(false);
    expect(out.data).toEqual(SESSION);
    expect(out.serverTimeMs).toBe(Date.parse(SESSION.serverTime));
  });

  it("gửi hostId khi người dùng đã chọn host", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, SESSION));
    await exchangeZaloToken(client(fetchFn), ZALO_TOKEN, 7);
    expect(JSON.parse(String(callAt(fetchFn, 0)[1].body))).toEqual({ accessToken: ZALO_TOKEN, hostId: 7 });
  });

  it("choose_host -> danh sách host", async () => {
    const hosts = [{ hostId: 7, hostName: "Villa A", role: "ctv" }, { hostId: 9, hostName: "Villa B", role: "host" }];
    const fetchFn = queuedFetch(jsonResponse(200, { kind: "choose_host", hosts }));
    const out = await exchangeZaloToken(client(fetchFn), ZALO_TOKEN);
    expect(out.data).toEqual({ kind: "choose_host", hosts });
  });

  it.each([
    ["role lạ", { ...SESSION, role: "admin" }],
    ["hostId 0", { ...SESSION, hostId: 0 }],
    ["token rỗng", { ...SESSION, token: "" }],
    ["expiresAt không phải ISO", { ...SESSION, expiresAt: "mai" }],
    ["kind lạ", { kind: "other" }],
    ["choose_host rỗng", { kind: "choose_host", hosts: [] }],
  ])("body sai hợp đồng (%s) -> ApiError bad_response", async (_name, body) => {
    const fetchFn = queuedFetch(jsonResponse(200, body));
    await expect(exchangeZaloToken(client(fetchFn), ZALO_TOKEN)).rejects.toMatchObject({ status: 200, code: "bad_response" });
  });

  it("403 not_member -> ApiError mã cố định", async () => {
    const fetchFn = queuedFetch(jsonResponse(403, { error: "not_member" }));
    const err = await exchangeZaloToken(client(fetchFn), ZALO_TOKEN).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 403, code: "not_member" });
  });

  it.each([[""], ["có khoảng trắng"], ["a".repeat(2049)]])("accessToken sai (%#) -> không gọi fetch", async (tok) => {
    const fetchFn = queuedFetch();
    await expect(exchangeZaloToken(client(fetchFn), tok)).rejects.toThrow(RangeError);
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("hostId không hợp lệ -> không gọi fetch", async () => {
    const fetchFn = queuedFetch();
    await expect(exchangeZaloToken(client(fetchFn), ZALO_TOKEN, 0)).rejects.toThrow(RangeError);
    expect(fetchFn).not.toHaveBeenCalled();
  });
});

describe("refreshSession / logoutSession", () => {
  const SESSION = {
    kind: "session", token: "eyJhbGciOiJFZERTQSJ9.e30.sig", expiresAt: "2026-10-28T10:15:00Z",
    serverTime: "2026-10-28T10:00:00Z", hostId: 7, role: "host",
  };
  function client(fetchFn: ReturnType<typeof queuedFetch>) {
    return createApiClient({ fetchFn, baseUrl: "", getToken: () => "old-jwt" });
  }

  it("refreshSession POST với cookie (credentials include), không Bearer", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, SESSION));
    const out = await refreshSession(client(fetchFn));
    const [url, init] = callAt(fetchFn, 0);
    expect(url).toBe("/auth/session/refresh");
    expect(init.method).toBe("POST");
    expect(init.credentials).toBe("include");
    expect(new Headers(init.headers).has("Authorization")).toBe(false);
    expect(out.data).toEqual(SESSION);
  });

  it("choose_host không hợp lệ cho refresh -> bad_response", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { kind: "choose_host", hosts: [] }));
    await expect(refreshSession(client(fetchFn))).rejects.toMatchObject({ code: "bad_response" });
  });

  it("logoutSession POST 204 với cookie", async () => {
    const fetchFn = queuedFetch(new Response(null, { status: 204 }));
    await expect(logoutSession(client(fetchFn))).resolves.toBeUndefined();
    expect(callAt(fetchFn, 0)[1].credentials).toBe("include");
  });
});
