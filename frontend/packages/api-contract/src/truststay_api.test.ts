import { describe, expect, it } from "vitest";
import { createApiClient } from "./http_client";
import { fetchPublicCheck, getHoldTicket, issueBadge, revokeBadge } from "./truststay_api";
import { callAt, jsonResponse, queuedFetch } from "./contract_test_fetch";

const TOKEN = "eyJ2IjoxfQ.c2lnbmF0dXJl";
const LINK = { url: `https://verify.villasync.vn/v/${TOKEN}`, token: TOKEN, createdAt: "2026-10-27T03:00:00Z" };
const REPORT = {
  status: "valid", kind: "hold", propertyName: "Villa Sương", hostName: "Chủ nhà Sương", checkedAt: "2026-10-27T03:00:00Z",
  banks: [{ bin: "970436", bankName: "Vietcombank", bankFullName: "Ngân hàng TMCP Ngoại Thương Việt Nam", accountNo: "0011001234567", accountName: "NGUYEN VAN CHU", verifiedAt: "2026-10-27T02:00:00Z" }],
  hold: { paymentRef: "VS1ZQJRNKM", amount: 1350000, payBefore: "2026-10-27T03:15:00Z" },
};

function client(fetchFn: ReturnType<typeof queuedFetch>) {
  return createApiClient({ fetchFn, baseUrl: "", getToken: () => "jwt" });
}

describe("TrustStay links", () => {
  it("issueBadge POST, revokeBadge DELETE, getHoldTicket GET", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, LINK), new Response(null, { status: 204 }), jsonResponse(200, { ...LINK, createdAt: undefined, expiresAt: "2026-10-27T03:18:00Z" }));
    await expect(issueBadge(client(fetchFn), 11)).resolves.toMatchObject({ token: TOKEN });
    await revokeBadge(client(fetchFn), 11);
    await expect(getHoldTicket(client(fetchFn), 9)).resolves.toMatchObject({ url: LINK.url });
    expect([0, 1, 2].map((i) => `${callAt(fetchFn, i)[1].method} ${callAt(fetchFn, i)[0]}`)).toEqual([
      "POST /api/properties/11/truststay-badge", "DELETE /api/properties/11/truststay-badge", "GET /api/holds/9/truststay",
    ]);
  });

  it("http chỉ chấp nhận cho máy dev loopback", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { ...LINK, url: `http://127.0.0.1:3000/v/${TOKEN}` }));
    await expect(issueBadge(client(fetchFn), 11)).resolves.toMatchObject({ token: TOKEN });
  });

  it("url không trỏ tới /v/{token} trên https -> bad_response", async () => {
    for (const url of ["http://verify.villasync.vn/v/" + TOKEN, "https://evil.example/v/other", "javascript:alert(1)"]) {
      const fetchFn = queuedFetch(jsonResponse(200, { ...LINK, url }));
      await expect(issueBadge(client(fetchFn), 11)).rejects.toMatchObject({ code: "bad_response" });
    }
  });
});

describe("fetchPublicCheck (Next SSR)", () => {
  it("gọi API origin + chuyển CF-Connecting-IP, không Bearer, parse báo cáo", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, REPORT));
    const out = await fetchPublicCheck(fetchFn, "http://127.0.0.1:8080", TOKEN, "203.0.113.9");
    const [url, init] = callAt(fetchFn, 0);
    const h = new Headers(init.headers);
    expect(url).toBe(`http://127.0.0.1:8080/public/truststay/${TOKEN}`);
    expect([h.get("CF-Connecting-IP"), h.has("Authorization")]).toEqual(["203.0.113.9", false]);
    expect(out).toEqual({ kind: "report", report: REPORT });
  });

  it.each([
    [404, { error: "not_found" }, "not_found"],
    [429, { error: "rate_limited" }, "rate_limited"],
    [503, { error: "rate_limit_unavailable" }, "unavailable"],
    [200, { ...REPORT, status: "maybe" }, "unavailable"],
  ])("HTTP %i -> %s", async (status, body, kind) => {
    const fetchFn = queuedFetch(jsonResponse(status, body));
    await expect(fetchPublicCheck(fetchFn, "http://api", TOKEN, null)).resolves.toEqual({ kind });
  });

  it("mất mạng -> unavailable", async () => {
    const fetchFn = queuedFetch(new TypeError("fetch failed"));
    await expect(fetchPublicCheck(fetchFn, "http://api", TOKEN, null)).resolves.toEqual({ kind: "unavailable" });
  });

  it.each([["a/b.c"], ["../x"], ["no-dot"], ["a.b.c"], ["x".repeat(600) + ".y"]])("token sai dạng (%s) -> not_found, không gọi API", async (tok) => {
    const fetchFn = queuedFetch();
    await expect(fetchPublicCheck(fetchFn, "http://api", tok, null)).resolves.toEqual({ kind: "not_found" });
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("IP không hợp lệ thì không chuyển tiếp", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, REPORT));
    await fetchPublicCheck(fetchFn, "http://api", TOKEN, "1.2.3.4\r\nX-Evil: 1");
    expect(new Headers(callAt(fetchFn, 0)[1].headers).has("CF-Connecting-IP")).toBe(false);
  });
});
