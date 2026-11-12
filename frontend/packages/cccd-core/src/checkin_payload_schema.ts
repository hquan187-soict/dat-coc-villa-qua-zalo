/**
 * Check-in payload boundary — Zero-Image: the API receives decoded TEXT fields only. No image,
 * no pixel buffer, no raw QR string ever crosses it. Strict object: any extra key fails validation.
 *
 * Besides {idNumber, fullName} the payload carries the four fields the ASM report needs and the
 * CCCD QR already contains (Luật Cư trú 68/2020 Điều 30, columns 3, 4, 8 and 10). They are
 * optional and all-or-none: a scan sends all four; manual entry sends all four when the person
 * typed them (manual_entry_payload.ts) and none otherwise.
 */
import { z } from "zod";
import {
  CccdValidationError,
  validateBirthYear,
  validateGenderMatch,
  validateIDNumber,
  type CCCDData,
} from "./cccd_qr_decoder";

const MAX_FULL_NAME_LENGTH = 100;
const MAX_ADDRESS_LENGTH = 300;
/** DDMMYYYY, exactly as the CCCD QR prints it; the server re-checks it is a calendar day. */
const QR_DATE_PATTERN = /^\d{8}$/;

function isValidCccd(idNumber: string): boolean {
  try {
    validateIDNumber(idNumber);
    return true;
  } catch (e: unknown) {
    if (e instanceof CccdValidationError) return false;
    throw e;
  }
}

export const checkinPayloadSchema = z
  .strictObject({
    idNumber: z.string().refine(isValidCccd, "invalid_cccd"),
    fullName: z
      .string()
      .trim()
      .min(1, "invalid_full_name")
      .max(MAX_FULL_NAME_LENGTH, "invalid_full_name")
      .refine((name) => !/\p{Cc}/u.test(name), "invalid_full_name"),
    dateOfBirth: z.string().regex(QR_DATE_PATTERN, "invalid_profile").optional(),
    gender: z.enum(["Nam", "Nữ"], "invalid_profile").optional(),
    permanentAddress: z
      .string()
      .trim()
      .min(1, "invalid_profile")
      .max(MAX_ADDRESS_LENGTH, "invalid_profile")
      .refine((a) => !/\p{Cc}/u.test(a), "invalid_profile")
      .optional(),
    issueDate: z.string().regex(QR_DATE_PATTERN, "invalid_profile").optional(),
  })
  // All four or none: a half-filled profile would export a half-filled ASM row.
  .refine((p) => {
    const present = [p.dateOfBirth, p.gender, p.permanentAddress, p.issueDate].filter((v) => v !== undefined);
    if (present.length === 0) return true;
    if (present.length !== 4) return false;
    try {
      validateBirthYear(p.idNumber, p.dateOfBirth!);
      validateGenderMatch(p.idNumber, p.gender!);
      return true;
    } catch {
      return false;
    }
  }, "invalid_profile");

export type CheckinPayload = z.infer<typeof checkinPayloadSchema>;

/**
 * Builds the payload from a decoded QR. The image and the raw QR string stay behind; only these
 * six text fields travel. A decoded object missing the profile fields (manual entry) yields a
 * two-field payload.
 */
export function buildCheckinPayload(decoded: CCCDData): CheckinPayload {
  const { idNumber, fullName, dateOfBirth, gender, permanentAddress, issueDate } = decoded;
  const profile =
    dateOfBirth && gender && permanentAddress && issueDate
      ? { dateOfBirth, gender, permanentAddress, issueDate }
      : {};
  return checkinPayloadSchema.parse({ idNumber, fullName, ...profile });
}
