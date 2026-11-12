/**
 * CCCD/Can Cuoc QR Decoder — Zero-Image compliant.
 * Supports pre-07/2024 Chip CCCD and post-07/2024 Can Cuoc (Circular 16/2024/TT-BCA).
 * NEVER use .filter(Boolean) on pipe-split — preserves empty index [1] for legacy 9-digit CMND.
 */

export interface CCCDData {
  idNumber: string;
  legacyCmndNumber: string;
  fullName: string;
  dateOfBirth: string;
  gender: string;
  permanentAddress: string;
  issueDate: string;
  rawFieldCount: number;
}

const PROVINCE_CODE_MIN = 1;
const PROVINCE_CODE_MAX = 96;

export type CccdErrorCode = "length" | "non_digit" | "province" | "gender_century" | "birth_year";

// Fixed, digit-free messages: never interpolate CCCD digits (no PII if an error gets logged).
const CCCD_ERROR_MESSAGES: Record<CccdErrorCode, string> = {
  length: "Invalid CCCD: wrong length",
  non_digit: "Invalid CCCD: digits only",
  province: "Invalid CCCD: unknown province code",
  gender_century: "Invalid CCCD: unknown gender/century code",
  birth_year: "Invalid CCCD: birth year does not match date of birth",
};

export class CccdValidationError extends Error {
  readonly code: CccdErrorCode;

  constructor(code: CccdErrorCode) {
    super(CCCD_ERROR_MESSAGES[code]);
    this.name = "CccdValidationError";
    this.code = code;
  }
}

export function decodeCCCDQR(rawQR: string): CCCDData {
  const fields = rawQR.replace(/[\r\n]+$/, "").split("|");

  if (fields.length < 7) {
    throw new Error(
      `Invalid CCCD QR: expected >= 7 pipe-delimited fields, got ${fields.length}`
    );
  }

  const idNumber = fields[0] ?? "";
  const legacyCmndNumber = fields[1] ?? "";
  const fullName = fields[2] ?? "";
  const dateOfBirth = fields[3] ?? "";
  const gender = fields[4] ?? "";
  const permanentAddress = fields[5] ?? "";
  const issueDate = fields[6] ?? "";

  validateIDNumber(idNumber);
  validateBirthYear(idNumber, dateOfBirth);
  validateGenderMatch(idNumber, gender);

  return {
    idNumber,
    legacyCmndNumber,
    fullName,
    dateOfBirth,
    gender,
    permanentAddress,
    issueDate,
    rawFieldCount: fields.length,
  };
}

/** index 0..2 = province 001-096; index 3 = gender/century (0,2 = Nam; 1,3 = Nu). */
export function validateIDNumber(idNumber: string): void {
  if (idNumber.length !== 12) {
    throw new CccdValidationError("length");
  }

  if (!/^\d{12}$/.test(idNumber)) {
    throw new CccdValidationError("non_digit");
  }

  const provinceCode = Number(idNumber.slice(0, 3));
  if (provinceCode < PROVINCE_CODE_MIN || provinceCode > PROVINCE_CODE_MAX) {
    throw new CccdValidationError("province");
  }

  const genderCenturyCode = Number(idNumber.charAt(3));
  if (genderCenturyCode > 3) {
    throw new CccdValidationError("gender_century");
  }
}

/** index 3 gives the century (0,1 = 19xx; 2,3 = 20xx), index 4..5 the year; must match DOB DDMMYYYY. */
export function validateBirthYear(idNumber: string, dateOfBirth: string): void {
  if (!/^\d{8}$/.test(dateOfBirth)) {
    throw new CccdValidationError("birth_year");
  }
  const century = Number(idNumber.charAt(3)) <= 1 ? 1900 : 2000;
  const yearFromId = century + Number(idNumber.slice(4, 6));
  if (yearFromId !== Number(dateOfBirth.slice(4, 8))) {
    throw new CccdValidationError("birth_year");
  }
}

/** index 3 parity encodes gender (0,2 = Nam; 1,3 = Nữ). */
export function validateGenderMatch(idNumber: string, gender: string): void {
  if (gender !== "Nam" && gender !== "Nữ") return;
  const expected = Number(idNumber.charAt(3)) % 2 === 0 ? "Nam" : "Nữ";
  if (gender !== expected) {
    throw new CccdValidationError("gender_century");
  }
}
