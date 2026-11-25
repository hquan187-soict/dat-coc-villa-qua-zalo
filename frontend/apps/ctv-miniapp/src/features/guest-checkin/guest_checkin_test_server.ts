/** Scripted fake API for the check-in tests: arrivals, check-in, and the errors they return. */
import { vi } from "vitest";
import { createApiClient, type FetchFn } from "@villasync/api-contract";

const ARRIVAL = {
  bookingId: 740, propertyId: 11, propertyName: "Villa Sương", rooms: [1],
  checkIn: "2026-11-05", checkOut: "2026-11-06", guestName: "Khách chưa check-in", checkedInAt: null,
};

// A fake API: GET arrivals returns a queue of lists (one per reload); POST checkin records + 204.
export function checkinServer(...arrivalsByLoad: unknown[][]) {
  const checkins: Array<{ bookingId: string; body: unknown }> = [];
  let load = 0;
  const fetchFn = vi.fn<FetchFn>(async (url, init) => {
    if (url.startsWith("/api/bookings/arrivals")) {
      const list = arrivalsByLoad[Math.min(load++, arrivalsByLoad.length - 1)] ?? [ARRIVAL];
      return new Response(JSON.stringify({ arrivals: list }), { status: 200, headers: { "Content-Type": "application/json" } });
    }
    const m = url.match(/\/api\/bookings\/(\d+)\/checkin/);
    if (m) {
      checkins.push({ bookingId: m[1] ?? "", body: JSON.parse(String(init.body)) });
      return new Response(null, { status: 204 });
    }
    throw new Error(`unexpected ${url}`);
  });
  const api = createApiClient({ fetchFn, baseUrl: "", getToken: () => "jwt" });
  return { api, fetchFn, checkins };
}

export const sampleArrival = ARRIVAL;
