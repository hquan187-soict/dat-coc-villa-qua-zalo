import { assertPositiveId, requestJson, type ApiClient, type Timed } from "./http_client";
import {
  createHoldInputSchema,
  holdQrSchema,
  holdStatusSchema,
  idempotencyKeySchema,
  type HoldQr,
  type HoldStatus,
} from "./hold_schemas";

/**
 * POST /api/holds. The caller owns the Idempotency-Key: one key per "Giữ căn" press, reused on
 * every retry of that press, so a lost response can never create a second hold.
 */
export async function createHold(client: ApiClient, input: unknown, idempotencyKey: string): Promise<Timed<HoldQr>> {
  const body = createHoldInputSchema.parse(input);
  const key = idempotencyKeySchema.parse(idempotencyKey);
  return requestJson(client, { method: "POST", path: "/api/holds", body, headers: { "Idempotency-Key": key } }, holdQrSchema);
}

/** GET /api/holds/{id} — polled every 5s by the QR screen (W3). */
export async function getHoldStatus(client: ApiClient, holdId: number): Promise<Timed<HoldStatus>> {
  assertPositiveId(holdId, "holdId");
  return requestJson(client, { method: "GET", path: `/api/holds/${holdId}` }, holdStatusSchema);
}

/** POST /api/holds/{id}/payment-qr — QR for what is still owed (remainder after a partial deposit). */
export async function requestPaymentQr(client: ApiClient, holdId: number): Promise<Timed<HoldQr>> {
  assertPositiveId(holdId, "holdId");
  return requestJson(client, { method: "POST", path: `/api/holds/${holdId}/payment-qr`, body: {} }, holdQrSchema);
}
