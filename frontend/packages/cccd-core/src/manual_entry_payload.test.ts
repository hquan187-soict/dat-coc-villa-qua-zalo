import { describe, expect, it } from "vitest";
import {
  buildManualCheckinPayload,
  formatDateDigits,
  genderFromIdNumber,
  ManualEntryError,
  type ManualEntry,
  type ManualEntryErrorCode,
} from "./manual_entry_payload";

// Dữ liệu tổng hợp, không phải người thật.
const BASE: ManualEntry = { idNumber: "001099012345", fullName: "Nguyễn Văn A" };
const FULL: ManualEntry = {
  ...BASE,
  dateOfBirth: "01011999",
  gender: "Nam",
  permanentAddress: "12 Hàng Bài, Hoàn Kiếm, Hà Nội",
  issueDate: "01012021",
};

function codeOf(entry: ManualEntry): ManualEntryErrorCode {
  try {
    buildManualCheckinPayload(entry);
  } catch (e: unknown) {
    if (e instanceof ManualEntryError) return e.code;
    throw new Error("lỗi không phải ManualEntryError", { cause: e });
  }
  throw new Error("không throw");
}

describe("buildManualCheckinPayload", () => {
  it("chỉ tên + CCCD -> payload 2 trường như trước", () => {
    expect(buildManualCheckinPayload(BASE)).toEqual(BASE);
  });

  it("4 mục hồ sơ để trống hoặc toàn dấu cách -> vẫn là payload 2 trường", () => {
    const blank = { ...BASE, dateOfBirth: "", gender: "", permanentAddress: "   ", issueDate: "" };
    expect(buildManualCheckinPayload(blank)).toEqual(BASE);
  });

  it("đủ 4 mục -> payload 6 trường, ngày giữ dạng DDMMYYYY, địa chỉ + tên đã trim", () => {
    const typed = { ...FULL, fullName: "  Nguyễn Văn A ", permanentAddress: "  12 Hàng Bài, Hoàn Kiếm, Hà Nội  " };
    expect(buildManualCheckinPayload(typed)).toEqual(FULL);
  });

  it("nhận ngày gõ kèm dấu / (15/08/2005)", () => {
    const p = buildManualCheckinPayload({ ...FULL, dateOfBirth: "01/01/1999", issueDate: "01/01/2021" });
    expect(p.dateOfBirth).toBe("01011999");
    expect(p.issueDate).toBe("01012021");
  });

  it.each<[string, Partial<ManualEntry>]>([
    ["thiếu ngày sinh", { dateOfBirth: "" }],
    ["thiếu giới tính", { gender: "" }],
    ["thiếu địa chỉ", { permanentAddress: " " }],
    ["thiếu ngày cấp", { issueDate: "" }],
    ["chỉ có giới tính", { dateOfBirth: "", permanentAddress: "", issueDate: "" }],
  ])("hồ sơ dở dang (%s) -> profile_incomplete", (_name, patch) => {
    expect(codeOf({ ...FULL, ...patch })).toBe("profile_incomplete");
  });

  it.each<[string, Partial<ManualEntry>, ManualEntryErrorCode]>([
    ["ngày sinh thiếu số", { dateOfBirth: "0101199" }, "date_of_birth"],
    ["ngày sinh 31/02", { dateOfBirth: "31021999" }, "date_of_birth"],
    ["ngày sinh tháng 13", { dateOfBirth: "01131999" }, "date_of_birth"],
    ["năm sinh lệch số CCCD", { dateOfBirth: "01011998" }, "birth_year"],
    ["ngày cấp 30/02", { issueDate: "30022021" }, "issue_date"],
    ["ngày cấp trước ngày sinh", { issueDate: "31121998" }, "issue_date"],
    ["giới tính lạ", { gender: "Khác" }, "gender"],
    ["địa chỉ quá 300 ký tự", { permanentAddress: "a".repeat(301) }, "address"],
    ["địa chỉ có ký tự điều khiển", { permanentAddress: "Hà Nội\u0007" }, "address"],
  ])("%s -> %s", (_name, patch, code) => {
    expect(codeOf({ ...FULL, ...patch })).toBe(code);
  });

  it("29/02 năm nhuận hợp lệ, năm thường thì không; kiểm giới tính khớp số CCCD & ngày tương lai", () => {
    const leap = { ...FULL, idNumber: "001200012345", dateOfBirth: "29022000" };
    expect(buildManualCheckinPayload(leap).dateOfBirth).toBe("29022000");
    expect(codeOf({ ...FULL, issueDate: "29022021" })).toBe("issue_date");
    expect(codeOf({ ...FULL, gender: "Nữ" })).toBe("gender");
    expect(() => buildManualCheckinPayload({ ...FULL, issueDate: "02012027" }, "2026-11-26")).toThrow(ManualEntryError);
    expect(buildManualCheckinPayload({ ...BASE, idNumber: "0010 9901 2345" }).idNumber).toBe("001099012345");
  });

  it.each<[string, Partial<ManualEntry>, ManualEntryErrorCode]>([
    ["CCCD thiếu số", { idNumber: "123" }, "cccd"],
    ["CCCD sai mã tỉnh", { idNumber: "097099012345" }, "cccd"],
    ["tên trống", { fullName: "   " }, "full_name"],
    ["tên quá 100 ký tự", { fullName: "a".repeat(101) }, "full_name"],
  ])("%s -> %s", (_name, patch, code) => {
    expect(codeOf({ ...BASE, ...patch })).toBe(code);
  });

  it("thông báo lỗi không bao giờ chứa số CCCD hay dữ liệu khách", () => {
    for (const patch of [{ idNumber: "097099012345" }, { dateOfBirth: "31021999" }, { permanentAddress: "Bí mật\u0007" }]) {
      let message = "";
      try {
        buildManualCheckinPayload({ ...FULL, ...patch });
      } catch (e: unknown) {
        message = e instanceof Error ? e.message : "";
      }
      expect(message).not.toBe("");
      expect(message).not.toMatch(/\d{6,}|Bí mật|Nguyễn/);
    }
  });
});

describe("formatDateDigits", () => {
  it.each([
    ["", ""],
    ["1", "1"],
    ["15", "15"],
    ["150", "15/0"],
    ["1508", "15/08"],
    ["15082", "15/08/2"],
    ["15082005", "15/08/2005"],
    ["15/08/2005", "15/08/2005"],
    ["15-08-2005 ", "15/08/2005"],
    ["150820051234", "15/08/2005"],
  ])("%j -> %j", (typed, shown) => {
    expect(formatDateDigits(typed)).toBe(shown);
  });
});

describe("genderFromIdNumber", () => {
  it.each([
    ["001099012345", "Nam"],
    ["001199012345", "Nữ"],
    ["001205012345", "Nam"],
    ["001305012345", "Nữ"],
  ])("%s -> %s", (id, gender) => {
    expect(genderFromIdNumber(id)).toBe(gender);
  });

  it.each(["", "00109901234", "001499012345", "0010990123ab"])("chưa đủ/sai (%j) -> undefined", (id) => {
    expect(genderFromIdNumber(id)).toBeUndefined();
  });
});
