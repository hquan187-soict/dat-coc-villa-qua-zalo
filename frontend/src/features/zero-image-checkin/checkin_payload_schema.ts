/**
 * Check-in payload boundary — Zero-Image: the API receives ONLY {idNumber, fullName}.
 * Strict object: any extra key (image, pixels, DOB, address...) fails validation.
 */
import { z } from "zod";
import { CccdValidationError, validateIDNumber, type CCCDData } from "./cccd_qr_decoder";

const MAX_FULL_NAME_LENGTH = 100;

function isValidCccd(idNumber: string): boolean {
  try {
    validateIDNumber(idNumber);
    return true;
  } catch (e: unknown) {
    if (e instanceof CccdValidationError) return false;
    throw e;
  }
}

export const checkinPayloadSchema = z.strictObject({
  idNumber: z.string().refine(isValidCccd, "invalid_cccd"),
  fullName: z
    .string()
    .trim()
    .min(1, "invalid_full_name")
    .max(MAX_FULL_NAME_LENGTH, "invalid_full_name")
    .refine((name) => !/\p{Cc}/u.test(name), "invalid_full_name"),
});

export type CheckinPayload = z.infer<typeof checkinPayloadSchema>;

/** Picks the two allowed fields from the decoded QR; DOB/address/gender never leave the device. */
export function buildCheckinPayload(decoded: CCCDData): CheckinPayload {
  return checkinPayloadSchema.parse({ idNumber: decoded.idNumber, fullName: decoded.fullName });
}
