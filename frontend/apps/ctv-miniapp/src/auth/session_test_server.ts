/**
 * Test double for the login flow: a Zalo port handing out numbered fake tokens and a FetchFn
 * that answers /auth/zalo/exchange and /auth/zalo/join from one queue (in call order) and /api/me
 * from the bearer it receives.
 */
import { vi } from "vitest";
import type { FetchFn } from "@villasync/api-contract";
import type { ZaloAuthPort } from "./zalo_session";

export type ExchangeReply = { status: number; body: unknown } | "network_error";

export function fakeZaloPort(): ZaloAuthPort & { calls: () => number } {
  let n = 0;
  return {
    getAccessToken: async () => `zalo-at-${++n}`,
    calls: () => n,
  };
}

export function sessionBody(token: string, serverTimeMs: number, hostId = 7, role: "host" | "ctv" = "ctv") {
  return {
    kind: "session", token, hostId, role,
    serverTime: new Date(serverTimeMs).toISOString(),
    expiresAt: new Date(Math.floor(serverTimeMs / 1000) * 1000 + 15 * 60_000).toISOString(),
  };
}

export function loginServer(...replies: ExchangeReply[]) {
  const exchangeBodies: unknown[] = [];
  const joinBodies: unknown[] = [];
  const bearers: string[] = [];
  const fetchFn = vi.fn<FetchFn>(async (url, init) => {
    const isJoin = url.endsWith("/auth/zalo/join");
    if (isJoin || url.endsWith("/auth/zalo/exchange")) {
      (isJoin ? joinBodies : exchangeBodies).push(JSON.parse(String(init.body)));
      const next = replies.shift();
      if (next === undefined) throw new Error("auth gọi quá số lần dự kiến");
      if (next === "network_error") throw new TypeError("Failed to fetch");
      return new Response(JSON.stringify(next.body), { status: next.status, headers: { "Content-Type": "application/json" } });
    }
    const auth = new Headers(init.headers).get("Authorization") ?? "";
    bearers.push(auth);
    return new Response(JSON.stringify({ sub: "5550001", hostId: 7, role: "ctv" }), { status: 200, headers: { "Content-Type": "application/json" } });
  });
  return { fetchFn, exchangeBodies, joinBodies, bearers, pending: () => replies.length };
}
