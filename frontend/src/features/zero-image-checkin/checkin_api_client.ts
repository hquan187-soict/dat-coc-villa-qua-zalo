/**
 * Check-in API client — sends {idNumber, fullName} as JSON, never an image.
 * Error responses are parsed as `unknown` and validated; nothing from the payload is echoed.
 */
import { z } from "zod";
import { checkinPayloadSchema, type CheckinPayload } from "./checkin_payload_schema";

export type FetchFn = (input: string, init: RequestInit) => Promise<Response>;

const errorBodySchema = z.object({ error: z.string().regex(/^[a-z_]{1,40}$/) });

export class CheckinApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string) {
    super(`Check-in failed: HTTP ${status} (${code})`);
    this.name = "CheckinApiError";
    this.status = status;
    this.code = code;
  }
}

export async function submitCheckin(
  fetchFn: FetchFn,
  bookingId: number,
  payload: CheckinPayload
): Promise<void> {
  if (!Number.isSafeInteger(bookingId) || bookingId <= 0) {
    throw new RangeError("bookingId must be a positive integer");
  }
  // Re-validate at the network boundary: strict schema drops nothing silently, it rejects.
  const body = checkinPayloadSchema.parse(payload);

  const res = await fetchFn(`/api/bookings/${bookingId}/checkin`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    credentials: "same-origin",
  });
  if (res.ok) return;
  throw new CheckinApiError(res.status, await readErrorCode(res));
}

async function readErrorCode(res: Response): Promise<string> {
  let parsed: unknown;
  try {
    parsed = JSON.parse(await res.text());
  } catch (e: unknown) {
    if (e instanceof SyntaxError) return "unknown";
    throw e;
  }
  const result = errorBodySchema.safeParse(parsed);
  return result.success ? result.data.error : "unknown";
}
