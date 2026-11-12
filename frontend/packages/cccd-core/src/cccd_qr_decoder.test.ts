import { describe, expect, it } from "vitest";
import {
  CccdValidationError,
  decodeCCCDQR,
  validateIDNumber,
  type CccdErrorCode,
} from "./cccd_qr_decoder";

// Dữ liệu tổng hợp, không phải người thật.
const LEGACY_EMPTY_CMND_QR = "001099012345||Nguyễn Văn A|01011999|Nam|Hà Nội|01012021";
const WITH_CMND_QR = "001099012345|123456789|Nguyễn Văn A|01011999|Nam|Hà Nội|01012021";

function catchValidation(fn: () => unknown): CccdValidationError {
  try {
    fn();
  } catch (e: unknown) {
    if (e instanceof CccdValidationError) return e;
    throw new Error("lỗi không phải CccdValidationError", { cause: e });
  }
  throw new Error("không throw");
}

describe("decodeCCCDQR", () => {
  it("giữ index [1] rỗng khi split '|' (không .filter(Boolean))", () => {
    const d = decodeCCCDQR(LEGACY_EMPTY_CMND_QR);
    expect(d.legacyCmndNumber).toBe("");
    expect(d.fullName).toBe("Nguyễn Văn A");
    expect(d.dateOfBirth).toBe("01011999");
    expect(d.issueDate).toBe("01012021");
    expect(d.rawFieldCount).toBe(7);
  });

  it("đọc CMND 9 số cũ ở index [1]", () => {
    expect(decodeCCCDQR(WITH_CMND_QR).legacyCmndNumber).toBe("123456789");
  });

  it("QR < 7 trường -> throw", () => {
    expect(() => decodeCCCDQR("001099012345|x|y")).toThrow();
  });

  it("QR chứa CCCD sai tỉnh -> CccdValidationError", () => {
    const err = catchValidation(() => decodeCCCDQR(LEGACY_EMPTY_CMND_QR.replace("001", "097")));
    expect(err.code).toBe("province");
  });

  // index 3 (0,1 = 19xx; 2,3 = 20xx; chẵn = Nam, lẻ = Nữ) + index 4..5 phải khớp năm sinh & giới tính.
  it("năm sinh & giới tính trong số CCCD khớp ngày sinh (kể cả thế kỷ)", () => {
    expect(decodeCCCDQR("001305012345||Trần Thị B|15082005|Nữ|HN|01012021\r\n").issueDate).toBe("01012021");
    expect(catchValidation(() => decodeCCCDQR("001205012345||Trần Thị B|15082005|Nữ|HN|01012021")).code).toBe("gender_century");
  });

  it.each([
    ["lệch năm", "001099012345||A|01011998|Nam|HN|01012021"],
    ["lệch thế kỷ (mã 2 = 20xx)", "001299012345||A|01011999|Nam|HN|01012021"],
    ["ngày sinh hỏng", "001099012345||A|1999|Nam|HN|01012021"],
  ])("từ chối %s", (_name, qr) => {
    expect(catchValidation(() => decodeCCCDQR(qr)).code).toBe("birth_year");
  });
});

describe("validateIDNumber", () => {
  it.each(["001099012345", "096199012345", "079299012345", "037399012345"])("nhận %s", (id) => {
    expect(() => validateIDNumber(id)).not.toThrow();
  });

  // Mỗi cặp: 2 input khác nhau cùng loại lỗi -> message PHẢI giống hệt (không nội suy chữ số CCCD).
  const badPairs: ReadonlyArray<[CccdErrorCode, string, string]> = [
    ["length", "00109901234", "1"],
    ["non_digit", "00109901234a", "abcdefghijkl"],
    ["province", "000099012345", "097099012345"],
    ["gender_century", "001499012345", "001999012345"],
  ];

  it.each(badPairs)("từ chối lỗi %s, message không lộ input", (code, a, b) => {
    const errA = catchValidation(() => validateIDNumber(a));
    const errB = catchValidation(() => validateIDNumber(b));
    expect(errA.code).toBe(code);
    expect(errB.code).toBe(code);
    expect(errA.message).toBe(errB.message);
    expect(errA.message).not.toContain(a.slice(0, 3));
  });
});
