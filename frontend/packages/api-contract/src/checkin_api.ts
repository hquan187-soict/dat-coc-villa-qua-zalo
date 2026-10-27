/**
 * Check-in (Week 5 TASK 4): arrivals roster and the zero-image submit (only {idNumber, fullName}
 * ever leaves the device). CCCD validity is enforced by @villasync/cccd-core before any request.
 */
import { z } from "zod";
import { buildCheckinPayload, type CCCDData } from "@villasync/cccd-core";
import { assertPositiveId, requestJson, type ApiClient } from "./http_client";

const DAY_PATTERN = /^\d{4}-\d{2}-\d{2}$/;

export const arrivalSchema = z.object({
  bookingId: z.number().int().positive(),
  propertyId: z.number().int().positive(),
  propertyName: z.string().max(200),
  rooms: z.array(z.number().int().min(0).max(63)),
  checkIn: z.string().regex(DAY_PATTERN),
  checkOut: z.string().regex(DAY_PATTERN),
  guestName: z.string().max(200),
  checkedInAt: z.iso.datetime({ offset: true }).nullable(),
});
export type Arrival = z.infer<typeof arrivalSchema>;

export async function listArrivals(client: ApiClient, date?: string): Promise<Arrival[]> {
  let path = "/api/bookings/arrivals";
  if (date !== undefined) {
    if (!DAY_PATTERN.test(date)) throw new RangeError("date must be YYYY-MM-DD");
    path += `?date=${date}`;
  }
  const out = await requestJson(client, { method: "GET", path }, z.object({ arrivals: z.array(arrivalSchema) }));
  return out.data.arrivals;
}

/** Submits {idNumber, fullName}. The CCCD/name are re-validated here; nothing else is sent. */
export async function submitCheckin(client: ApiClient, bookingId: number, idNumber: string, fullName: string): Promise<void> {
  assertPositiveId(bookingId, "bookingId");
  const payload = buildCheckinPayload({ idNumber, fullName } as CCCDData); // throws on invalid CCCD/name
  await requestJson(client, { method: "POST", path: `/api/bookings/${bookingId}/checkin`, body: payload }, z.null());
}
