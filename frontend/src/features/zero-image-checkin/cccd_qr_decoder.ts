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

export function decodeCCCDQR(rawQR: string): CCCDData {
  const fields = rawQR.split("|");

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

export function validateIDNumber(idNumber: string): void {
  if (idNumber.length !== 12) {
    throw new Error(`ID number must be 12 digits, got ${idNumber.length}`);
  }

  if (!/^\d{12}$/.test(idNumber)) {
    throw new Error("ID number must contain only digits");
  }

  const provinceCode = parseInt(idNumber.slice(0, 3), 10);
  if (provinceCode < PROVINCE_CODE_MIN || provinceCode > PROVINCE_CODE_MAX) {
    throw new Error(
      `Invalid province code: ${provinceCode} (valid: ${PROVINCE_CODE_MIN}-${PROVINCE_CODE_MAX})`
    );
  }

  const genderCenturyCode = parseInt(idNumber[3], 10);
  if (![0, 1, 2, 3].includes(genderCenturyCode)) {
    throw new Error(
      `Invalid gender/century code: ${genderCenturyCode} (valid: 0=Nam 20th, 1=Nu 20th, 2=Nam 21st, 3=Nu 21st)`
    );
  }
}

export function isCanCuoc2024(fields: string[]): boolean {
  return fields.length > 7;
}
