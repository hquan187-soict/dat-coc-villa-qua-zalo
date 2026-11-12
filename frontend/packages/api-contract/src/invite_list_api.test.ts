import { describe, expect, it } from "vitest";
import { createApiClient } from "./http_client";
import { cancelInvite, listPendingInvites } from "./ctv_invite_api";
import { callAt, jsonResponse, queuedFetch } from "./contract_test_fetch";

function client(fetchFn: ReturnType<typeof queuedFetch>) {
  return createApiClient({ fetchFn, baseUrl: "", getToken: () => "host-jwt" });
}

const HASH = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";

describe("listPendingInvites", () => {
  it("GET /api/invites (Bearer Host) -> invites by hash, no raw code", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, {
      invites: [{ id: HASH, createdBy: "host_1", createdAt: "2026-10-30T09:00:00Z", expiresAt: "2026-11-01T09:00:00Z" }],
    }));
    const out = await listPendingInvites(client(fetchFn));
    const [url, init] = callAt(fetchFn, 0);
    expect([url, init.method, new Headers(init.headers).get("Authorization")]).toEqual(["/api/invites", "GET", "Bearer host-jwt"]);
    expect(out).toHaveLength(1);
    expect(out[0]?.id).toBe(HASH);
  });

  it("a non-hash id in the body -> bad_response (never trust a raw code)", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, {
      invites: [{ id: "VI-ABCDE-12345", createdBy: "host_1", createdAt: "2026-10-30T09:00:00Z", expiresAt: "2026-11-01T09:00:00Z" }],
    }));
    await expect(listPendingInvites(client(fetchFn))).rejects.toMatchObject({ code: "bad_response" });
  });
});

describe("cancelInvite", () => {
  it("DELETE /api/invites/{hash} -> 204", async () => {
    const fetchFn = queuedFetch(new Response(null, { status: 204 }));
    await cancelInvite(client(fetchFn), HASH);
    const [url, init] = callAt(fetchFn, 0);
    expect([url, init.method]).toEqual([`/api/invites/${HASH}`, "DELETE"]);
  });

  it("rejects a malformed id before any request", async () => {
    const fetchFn = queuedFetch();
    await expect(cancelInvite(client(fetchFn), "not-a-hash")).rejects.toBeInstanceOf(RangeError);
    expect(fetchFn).not.toHaveBeenCalled();
  });
});
