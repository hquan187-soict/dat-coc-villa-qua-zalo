import { describe, expect, it } from "vitest";
import { CccdValidationError, decodeCCCDQR } from "./cccd_qr_decoder";

// Dữ liệu tổng hợp, không phải người thật. Thẻ Căn cước cấp sau 07/2024 (TT 16/2024/TT-BCA) có thể
// mang nhiều hơn 7 trường; bố cục các trường thêm CHƯA đối chiếu với thẻ thật, nên bộ giải mã
// chỉ đọc 7 trường đầu và bỏ qua phần còn lại.
const SEVEN = "001305012345||Trần Thị B|15082005|Nữ|Hà Nội|01012021";

describe("decodeCCCDQR với QR nhiều hơn 7 trường", () => {
  it.each([
    ["8 trường", `${SEVEN}|Nguyễn Văn C`, 8],
    ["10 trường", `${SEVEN}|Nguyễn Văn C|Lê Thị D|x`, 10],
    ["trường thêm rỗng", `${SEVEN}||`, 9],
  ])("%s: đọc đúng 7 trường đầu, bỏ qua phần thêm", (_name, qr, count) => {
    const d = decodeCCCDQR(qr);
    expect(d).toEqual({
      idNumber: "001305012345",
      legacyCmndNumber: "",
      fullName: "Trần Thị B",
      dateOfBirth: "15082005",
      gender: "Nữ",
      permanentAddress: "Hà Nội",
      issueDate: "01012021",
      rawFieldCount: count,
    });
  });

  it("trường thêm không lọt vào kết quả", () => {
    const d = decodeCCCDQR(`${SEVEN}|BÍ-MẬT-THÊM`);
    expect(JSON.stringify(d)).not.toContain("BÍ-MẬT-THÊM");
  });

  it("vẫn kiểm số định danh khi có trường thêm", () => {
    const bad = `${SEVEN.replace("001", "097")}|x`;
    let caught: unknown;
    try {
      decodeCCCDQR(bad);
    } catch (e: unknown) {
      caught = e;
    }
    expect(caught).toBeInstanceOf(CccdValidationError);
    expect((caught as CccdValidationError).code).toBe("province");
  });
});
