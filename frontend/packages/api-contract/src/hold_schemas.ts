/**
 * Hold contracts — mirror backend validation so bad input never leaves the device:
 * rooms = 1..64 distinct indexes 0..63 (no uint64 mask: JS loses precision > 2^53),
 * guestName = trimmed 1..100 chars without control chars (checkin.ValidateFullName),
 * no deposit field (the server quotes it), Idempotency-Key ^[A-Za-z0-9_-]{8,64}$.
 */
import { z } from "zod";

export const daySchema = z.string().regex(/^\d{4}-\d{2}-\d{2}$/).refine(isRealDay, "invalid_day");

function isRealDay(s: string): boolean {
  const d = new Date(`${s}T00:00:00Z`);
  return !Number.isNaN(d.getTime()) && d.toISOString().slice(0, 10) === s;
}

export const createHoldInputSchema = z
  .strictObject({
    propertyId: z.number().int().positive(),
    rooms: z
      .array(z.number().int().min(0).max(63))
      .min(1)
      .max(64)
      .refine((r) => new Set(r).size === r.length, "duplicate_room"),
    checkIn: daySchema,
    checkOut: daySchema,
    guestName: z
      .string()
      .trim()
      .min(1, "invalid_guest_name")
      .max(100, "invalid_guest_name")
      .refine((n) => !/\p{Cc}/u.test(n), "invalid_guest_name"),
  })
  .refine((v) => v.checkOut > v.checkIn, "invalid_dates");

export type CreateHoldInput = z.input<typeof createHoldInputSchema>;

export const idempotencyKeySchema = z.string().regex(/^[A-Za-z0-9_-]{8,64}$/);

const isoTime = z.iso.datetime({ offset: true });

export const holdQrSchema = z.object({
  holdId: z.number().int().positive(),
  paymentRef: z.string().regex(/^VS[0-9A-HJKMNP-TV-Z]{8}$/),
  amount: z.number().int().positive(),
  totalAmount: z.number().int().nonnegative().optional(),
  qr: z.string().min(1),
  softExpiresAt: isoTime,
  hardExpiresAt: isoTime,
});

export type HoldQr = z.infer<typeof holdQrSchema>;

export const holdStateSchema = z.enum(["ACTIVE", "CONFIRMED", "LATE_PAYMENT", "EXPIRED", "CANCELLED"]);

export type HoldState = z.infer<typeof holdStateSchema>;

export const paymentFlagSchema = z.enum(["LATE_PAYMENT", "OVERPAID", "ROOM_UNAVAILABLE"]);

export type PaymentFlag = z.infer<typeof paymentFlagSchema>;

export const holdStatusSchema = z.object({
  holdId: z.number().int().positive(),
  propertyId: z.number().int().positive(),
  rooms: z.array(z.number().int().min(0).max(63)),
  checkIn: daySchema,
  checkOut: daySchema,
  paymentRef: z.string(),
  status: holdStateSchema,
  paymentFlag: paymentFlagSchema.nullable(),
  requiredAmount: z.number().int(),
  receivedAmount: z.number().int(),
  remainingAmount: z.number().int().nonnegative(),
  totalAmount: z.number().int(),
  payable: z.boolean(),
  softExpiresAt: isoTime,
  hardExpiresAt: isoTime,
  bookingId: z.number().int().positive().nullable(),
  serverTime: isoTime,
});

export type HoldStatus = z.infer<typeof holdStatusSchema>;
