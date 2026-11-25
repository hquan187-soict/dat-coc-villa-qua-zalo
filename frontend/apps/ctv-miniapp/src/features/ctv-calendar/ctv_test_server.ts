/**
 * Scripted fake API for component tests: routes FetchFn calls by "METHOD path", records every
 * request (headers included) — no network.
 */
import { vi } from "vitest";
import { createApiClient, type FetchFn } from "@villasync/api-contract";

export type Handler = (init: RequestInit) => Response | Error;

export const T0 = Date.parse("2026-11-01T02:00:00Z"); // server time at hold creation (09:00 VN)
export const iso = (ms: number) => new Date(ms).toISOString();

export function json(status: number, body: unknown, headers: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json", ...headers } });
}

export function fakeServer(routes: Record<string, Handler[]>) {
  const calls: { route: string; init: RequestInit }[] = [];
  const fetchFn = vi.fn<FetchFn>(async (url, init) => {
    const route = `${init.method ?? "GET"} ${url.replace(/\?.*$/, "")}`;
    calls.push({ route, init });
    const queue = routes[route];
    const next = queue && queue.length > 1 ? queue.shift() : queue?.[0];
    if (!next) throw new Error(`route chưa khai báo: ${route}`);
    const out = next(init);
    if (out instanceof Error) throw out;
    return out;
  });
  const api = createApiClient({ fetchFn, baseUrl: "", getToken: () => "dev.token.x" });
  const count = (route: string) => calls.filter((c) => c.route === route).length;
  const header = (route: string, name: string) =>
    calls.filter((c) => c.route === route).map((c) => new Headers(c.init.headers).get(name));
  return { api, calls, count, header };
}

export const property = { id: 11, name: "Villa Sóc Sơn", roomCount: 3, allowedRooms: [0, 1, 2], address: "Sóc Sơn, Hà Nội" };

export const availability = {
  propertyId: 11, from: "2026-11-01", to: "2026-11-15", allowedRooms: [0, 1, 2],
  nights: Array.from({ length: 14 }, (_, i) => ({
    night: `2026-11-${String(i + 1).padStart(2, "0")}`,
    bookedRooms: i === 0 ? [0] : [],
    heldRooms: i === 1 ? [1] : [],
  })),
};

export const created = {
  holdId: 9, paymentRef: "VS7K3M9QX2", amount: 500000, totalAmount: 5000000, qr: "00020101021238570010A000000727",
  softExpiresAt: iso(T0 + 15 * 60_000), hardExpiresAt: iso(T0 + 18 * 60_000), serverTime: iso(T0),
};

export function holdStatus(serverMs: number, over: Record<string, unknown> = {}) {
  return {
    holdId: 9, propertyId: 11, rooms: [2], checkIn: "2026-11-03", checkOut: "2026-11-05", paymentRef: created.paymentRef,
    status: "ACTIVE", paymentFlag: null, requiredAmount: 500000, receivedAmount: 0, remainingAmount: 500000,
    totalAmount: 5000000, payable: serverMs < T0 + 15 * 60_000, softExpiresAt: created.softExpiresAt,
    hardExpiresAt: created.hardExpiresAt, bookingId: null, serverTime: iso(serverMs), ...over,
  };
}
