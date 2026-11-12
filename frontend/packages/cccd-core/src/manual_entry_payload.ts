/**
 * Manual check-in entry (no camera, no QR): the CTV or Host reads the card and types the fields.
 * Same zero-image boundary as a scan: text only, validated here, then by checkinPayloadSchema, then
 * by the server.
 *
 * Besides name + number the form may carry the four ASM fields a scan would have read (Luật Cư trú
 * 68/2020 Điều 30, columns 3, 4, 8, 10). They stay all-or-none, like the payload: a half-filled
 * profile is refused here with a code the form can explain, instead of a generic schema error.
 */
import { CccdValidationError, validateBirthYear, validateIDNumber } from "./cccd_qr_decoder";
import { checkinPayloadSchema, type CheckinPayload } from "./checkin_payload_schema";

export interface ManualEntry {
  idNumber: string;
  fullName: string;
  /** DDMMYYYY as typed; separators such as "/" are ignored. */
  dateOfBirth?: string;
  /** "Nam" or "Nữ". */
  gender?: string;
  permanentAddress?: string;
  /** DDMMYYYY as typed; separators such as "/" are ignored. */
  issueDate?: string;
}

export type ManualEntryErrorCode =
  | "cccd"
  | "full_name"
  | "profile_incomplete"
  | "date_of_birth"
  | "birth_year"
  | "issue_date"
  | "gender"
  | "address";

// Fixed Vietnamese texts shown as-is by both apps. Never interpolate what the user typed: an error
// that reaches a log must not carry a CCCD number, a name or an address.
const MESSAGES: Record<ManualEntryErrorCode, string> = {
  cccd: "Số CCCD không hợp lệ. Kiểm tra lại đủ 12 số trên thẻ.",
  full_name: "Họ tên không hợp lệ.",
  profile_incomplete: "Điền đủ cả 4 mục: ngày sinh, giới tính, địa chỉ thường trú, ngày cấp. Hoặc để trống cả 4.",
  date_of_birth: "Ngày sinh không hợp lệ. Nhập ngày/tháng/năm, ví dụ 15/08/2005.",
  birth_year: "Năm sinh không khớp số CCCD. Kiểm tra lại số CCCD và ngày sinh.",
  issue_date: "Ngày cấp không hợp lệ. Nhập ngày/tháng/năm trên thẻ, ví dụ 01/01/2021.",
  gender: "Chọn giới tính Nam hoặc Nữ.",
  address: "Địa chỉ thường trú không hợp lệ (tối đa 300 ký tự).",
};

export class ManualEntryError extends Error {
  readonly code: ManualEntryErrorCode;

  constructor(code: ManualEntryErrorCode) {
    super(MESSAGES[code]);
    this.name = "ManualEntryError";
    this.code = code;
  }
}

const DATE_DIGITS = 8;

function digitsOf(typed: string): string {
  return typed.replace(/\D/g, "");
}

/** Shows what was typed as dd/mm/yyyy while typing: digits only, at most eight. */
export function formatDateDigits(typed: string): string {
  const d = digitsOf(typed).slice(0, DATE_DIGITS);
  if (d.length <= 2) return d;
  if (d.length <= 4) return `${d.slice(0, 2)}/${d.slice(2)}`;
  return `${d.slice(0, 2)}/${d.slice(2, 4)}/${d.slice(4)}`;
}

/** Position 4 of the number encodes century + gender: 0 and 2 = Nam, 1 and 3 = Nữ. */
export function genderFromIdNumber(idNumber: string): "Nam" | "Nữ" | undefined {
  if (!/^\d{12}$/.test(idNumber)) return undefined;
  const code = Number(idNumber.charAt(3));
  if (code > 3) return undefined;
  return code % 2 === 0 ? "Nam" : "Nữ";
}

/** DDMMYYYY -> a sortable number (YYYYMMDD), or null when it is not a real calendar day. */
function calendarDay(ddmmyyyy: string): number | null {
  if (ddmmyyyy.length !== DATE_DIGITS) return null;
  const day = Number(ddmmyyyy.slice(0, 2));
  const month = Number(ddmmyyyy.slice(2, 4));
  const year = Number(ddmmyyyy.slice(4));
  const date = new Date(Date.UTC(year, month - 1, day));
  const real = date.getUTCFullYear() === year && date.getUTCMonth() === month - 1 && date.getUTCDate() === day;
  return real && year >= 1900 ? year * 10_000 + month * 100 + day : null;
}

function isoToDayNum(iso: string | undefined): number | null {
  if (!iso || !/^\d{4}-\d{2}-\d{2}$/.test(iso)) return null;
  return Number(iso.slice(0, 4)) * 10_000 + Number(iso.slice(5, 7)) * 100 + Number(iso.slice(8, 10));
}

function profileOf(idNumber: string, entry: ManualEntry, todayIso?: string): Partial<CheckinPayload> {
  const dateOfBirth = digitsOf(entry.dateOfBirth ?? "");
  const issueDate = digitsOf(entry.issueDate ?? "");
  const gender = (entry.gender ?? "").trim();
  const permanentAddress = (entry.permanentAddress ?? "").trim();
  const filled = [dateOfBirth, issueDate, gender, permanentAddress].filter((v) => v !== "").length;
  if (filled === 0) return {};
  if (filled < 4) throw new ManualEntryError("profile_incomplete");

  const maxDay = isoToDayNum(todayIso);
  const born = calendarDay(dateOfBirth);
  if (born === null || (maxDay !== null && born > maxDay)) throw new ManualEntryError("date_of_birth");
  try {
    validateBirthYear(idNumber, dateOfBirth);
  } catch (e: unknown) {
    if (e instanceof CccdValidationError) throw new ManualEntryError("birth_year");
    throw e;
  }
  const issued = calendarDay(issueDate);
  if (issued === null || issued < born || (maxDay !== null && issued > maxDay)) throw new ManualEntryError("issue_date");
  const expectedGender = genderFromIdNumber(idNumber);
  if ((gender !== "Nam" && gender !== "Nữ") || (expectedGender && gender !== expectedGender)) {
    throw new ManualEntryError("gender");
  }
  return { dateOfBirth, gender, permanentAddress, issueDate };
}

/** Validates a typed entry and returns the payload to submit. Throws ManualEntryError. */
export function buildManualCheckinPayload(entry: ManualEntry, todayIso?: string): CheckinPayload {
  const idNumber = entry.idNumber.replace(/[\s-]/g, "");
  try {
    validateIDNumber(idNumber);
  } catch (e: unknown) {
    if (e instanceof CccdValidationError) throw new ManualEntryError("cccd");
    throw e;
  }
  const profile = profileOf(idNumber, entry, todayIso);
  const parsed = checkinPayloadSchema.safeParse({ idNumber, fullName: entry.fullName, ...profile });
  if (parsed.success) return parsed.data;
  const field = parsed.error.issues[0]?.path[0];
  if (field === "fullName") throw new ManualEntryError("full_name");
  if (field === "idNumber") throw new ManualEntryError("cccd");
  throw new ManualEntryError("address"); // every other profile field was checked above
}
