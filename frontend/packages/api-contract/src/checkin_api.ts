/**
 * Check-in: arrivals roster and the zero-image submit — decoded text fields only,
 * never an image or the raw QR. A scanned check-in also carries the four ASM profile
 * fields. CCCD validity is enforced by @villasync/cccd-core before any request.
 */
import { z } from "zod";
import { checkinPayloadSchema, type CheckinPayload } from "@villasync/cccd-core";
import { ApiError, NetworkError, assertPositiveId, requestJson, type ApiClient } from "./http_client";

// Manual-entry helpers for the forms that feed submitCheckin. Re-exported so a screen that
// only depends on this package builds its payload at the same boundary as the Mini App.
export {
  buildManualCheckinPayload,
  formatDateDigits,
  genderFromIdNumber,
  ManualEntryError,
  type ManualEntry,
} from "@villasync/cccd-core";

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

export async function listArrivals(client: ApiClient, date?: string, signal?: AbortSignal): Promise<Arrival[]> {
  let path = "/api/bookings/arrivals";
  if (date !== undefined) {
    if (!DAY_PATTERN.test(date)) throw new RangeError("date must be YYYY-MM-DD");
    path += `?date=${date}`;
  }
  const out = await requestJson(client, { method: "GET", path, signal }, z.object({ arrivals: z.array(arrivalSchema) }));
  return out.data.arrivals;
}

/**
 * Submits one check-in. Pass a payload built by buildCheckinPayload (a scan: name, CCCD and the
 * four profile fields) or just the name + CCCD (manual entry). Everything is re-validated here, so
 * a caller cannot smuggle an extra key past the boundary.
 */
export async function submitCheckin(
  client: ApiClient,
  bookingId: number,
  payload: CheckinPayload | { idNumber: string; fullName: string },
): Promise<void> {
  assertPositiveId(bookingId, "bookingId");
  const body = checkinPayloadSchema.parse(payload); // throws on invalid CCCD/name/profile
  await requestJson(client, { method: "POST", path: `/api/bookings/${bookingId}/checkin`, body }, z.null());
}

export interface AsmExport {
  blob: Blob;
  filename: string;
}

/**
 * GET /api/checkins/export?from&to (Host): the 15-column ASM Excel as a binary Blob (not JSON).
 * The response carries personal data (Luật Cư trú 68/2020/QH14 Điều 30) — callers warn the Host
 * before triggering it and never persist the Blob beyond the download.
 */
const exportErrorSchema = z.object({ error: z.string().regex(/^[a-z_]{1,40}$/) });

export async function exportCheckinsAsm(client: ApiClient, from: string, to: string): Promise<AsmExport> {
  if (!DAY_PATTERN.test(from) || !DAY_PATTERN.test(to)) throw new RangeError("from/to must be YYYY-MM-DD");
  const headers = new Headers();
  const token = client.getToken();
  if (token) headers.set("Authorization", `Bearer ${token}`);
  let res: Response;
  try {
    res = await client.fetchFn(`${client.baseUrl}/api/checkins/export?from=${from}&to=${to}`, { method: "GET", headers });
  } catch (e: unknown) {
    if (e instanceof TypeError) throw new NetworkError();
    throw e;
  }
  if (!res.ok) {
    let code = "export_failed";
    try {
      const parsed = exportErrorSchema.safeParse(JSON.parse(await res.text()));
      if (parsed.success) code = parsed.data.error;
    } catch {
      code = "export_failed";
    }
    throw new ApiError(res.status, code);
  }
  const blob = await res.blob();
  const match = /filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") ?? "");
  return { blob, filename: match?.[1] ?? `asm_${from}_${to}.xlsx` };
}
