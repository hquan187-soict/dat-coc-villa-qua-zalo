/**
 * Host admin contracts (RoleHost only server-side). Input schemas mirror the DB CHECKs and the
 * pricing handler: rate 1..1e9 VND, deposit 1..100 %, overrides 1..90 distinct nights within
 * [today, today+730] (Vietnam calendar). Bad input is rejected before any request is sent.
 */
import { z } from "zod";
import { assertPositiveId, requestJson, type ApiClient } from "./http_client";
import { daySchema, holdStateSchema, paymentFlagSchema } from "./hold_schemas";

export const MAX_RATE = 1_000_000_000;
export const MAX_OVERRIDES = 90;
export const OVERRIDE_HORIZON_DAYS = 730;

const rate = z.number().int("rate_integer").min(1, "rate_range").max(MAX_RATE, "rate_range");

export const pricingInputSchema = z.strictObject({
  weekdayRate: rate,
  weekendRate: rate,
  depositPercent: z.number().int("percent_integer").min(1, "percent_range").max(100, "percent_range"),
});

export type PricingInput = z.infer<typeof pricingInputSchema>;

function plusDays(day: string, days: number): string {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/** today = Vietnam calendar day (YYYY-MM-DD) the server will also use. */
export function overridesInputSchema(today: string) {
  const last = plusDays(today, OVERRIDE_HORIZON_DAYS);
  return z.strictObject({
    overrides: z
      .array(z.strictObject({ night: daySchema.refine((n) => n >= today && n <= last, "night_range"), rate }))
      .min(1, "no_overrides")
      .max(MAX_OVERRIDES, "too_many_overrides")
      .refine((o) => new Set(o.map((x) => x.night)).size === o.length, "duplicate_night"),
  });
}

export type OverridesInput = z.infer<ReturnType<typeof overridesInputSchema>>;

const isoTime = z.iso.datetime({ offset: true });

export const pricingSchema = z.object({
  weekdayRate: z.number().int(),
  weekendRate: z.number().int(),
  depositPercent: z.number().int(),
  updatedAt: isoTime,
});

export const pricingViewSchema = z.object({
  pricing: pricingSchema.nullable(),
  overrides: z.array(z.object({ night: daySchema, rate: z.number().int() })),
});

export type PricingView = z.infer<typeof pricingViewSchema>;

export const ctvSchema = z.object({
  userId: z.string(),
  displayName: z.string(),
  role: z.enum(["host", "ctv"]),
  createdAt: isoTime,
  revokedAt: isoTime.nullable(),
});

export type Ctv = z.infer<typeof ctvSchema>;

export const depositRowSchema = z.object({
  holdId: z.number().int().positive(),
  paymentRef: z.string(),
  propertyId: z.number().int().positive(),
  propertyName: z.string(),
  checkIn: daySchema,
  checkOut: daySchema,
  rooms: z.array(z.number().int().min(0).max(63)),
  requiredAmount: z.number().int(),
  receivedAmount: z.number().int(),
  totalAmount: z.number().int(),
  status: holdStateSchema,
  paymentFlag: paymentFlagSchema.nullable(),
  bookingId: z.number().int().positive().nullable(),
  createdBy: z.string().nullable(),
  createdAt: isoTime,
});

export type DepositRow = z.infer<typeof depositRowSchema>;

export const depositPageSchema = z.object({ items: z.array(depositRowSchema), nextCursor: z.string().nullable() });

export type DepositPage = z.infer<typeof depositPageSchema>;

export async function getPricing(client: ApiClient, propertyId: number): Promise<PricingView> {
  assertPositiveId(propertyId, "propertyId");
  return (await requestJson(client, { method: "GET", path: `/api/properties/${propertyId}/pricing` }, pricingViewSchema)).data;
}

export async function putPricing(client: ApiClient, propertyId: number, input: unknown) {
  assertPositiveId(propertyId, "propertyId");
  const body = pricingInputSchema.parse(input);
  return (await requestJson(client, { method: "PUT", path: `/api/properties/${propertyId}/pricing`, body }, pricingSchema)).data;
}

/** Returns how many nights were upserted. */
export async function putRateOverrides(client: ApiClient, propertyId: number, input: unknown, today: string): Promise<number> {
  assertPositiveId(propertyId, "propertyId");
  const body = overridesInputSchema(today).parse(input);
  const out = await requestJson(client, { method: "PUT", path: `/api/properties/${propertyId}/rate-overrides`, body }, z.object({ upserted: z.number().int() }));
  return out.data.upserted;
}

export async function deleteRateOverride(client: ApiClient, propertyId: number, night: string): Promise<void> {
  assertPositiveId(propertyId, "propertyId");
  await requestJson(client, { method: "DELETE", path: `/api/properties/${propertyId}/rate-overrides/${daySchema.parse(night)}` }, z.null());
}

export async function listCtvs(client: ApiClient): Promise<Ctv[]> {
  return (await requestJson(client, { method: "GET", path: "/api/ctvs" }, z.object({ ctvs: z.array(ctvSchema) }))).data.ctvs;
}

export interface DepositQuery {
  from?: string;
  to?: string;
  /** Filter holds covering one stay night (check_in <= stay < check_out), independent of created_at. */
  stay?: string;
  propertyId?: number;
  limit?: number;
  cursor?: string;
  signal?: AbortSignal;
}

/** from/to = Vietnam days, both inclusive (server: ≤ 366 days, limit 1..200), or stay = one stay night. */
export async function getDepositReport(client: ApiClient, q: DepositQuery): Promise<DepositPage> {
  const params = new URLSearchParams();
  if (q.stay !== undefined) {
    params.set("stay", daySchema.parse(q.stay));
  } else {
    if (q.from === undefined || q.to === undefined) throw new RangeError("from and to are required when stay is unset");
    params.set("from", daySchema.parse(q.from));
    params.set("to", daySchema.parse(q.to));
  }
  if (q.propertyId !== undefined) {
    assertPositiveId(q.propertyId, "propertyId");
    params.set("propertyId", String(q.propertyId));
  }
  if (q.limit !== undefined) params.set("limit", String(z.number().int().min(1).max(200).parse(q.limit)));
  if (q.cursor) params.set("cursor", q.cursor);
  return (await requestJson(client, { method: "GET", path: `/api/reports/deposits?${params.toString()}`, signal: q.signal }, depositPageSchema)).data;
}
