import { describe, expect, it } from "vitest";
import { buildCheckinPayload, checkinPayloadSchema } from "./checkin_payload_schema";
import { decodeCCCDQR } from "./cccd_qr_decoder";

const QR = "001099012345||  Nguyễn Văn A |01011999|Nam|Hà Nội|01012021"; // tổng hợp

describe("buildCheckinPayload", () => {
  // Báo cáo ASM cần 15 cột, QR CCCD có sẵn 4 cột (ngày sinh, giới tính, địa chỉ thường
  // trú, ngày cấp) nên 4 field này đi kèm check-in. Ảnh và chuỗi QR gốc vẫn KHÔNG rời thiết bị.
  it("lấy đúng 6 field text từ QR, không thêm field nào khác", () => {
    const payload = buildCheckinPayload(decodeCCCDQR(QR));
    expect(payload).toEqual({
      idNumber: "001099012345",
      fullName: "Nguyễn Văn A",
      dateOfBirth: "01011999",
      gender: "Nam",
      permanentAddress: "Hà Nội",
      issueDate: "01012021",
    });
    expect(Object.keys(payload).sort()).toEqual([
      "dateOfBirth",
      "fullName",
      "gender",
      "idNumber",
      "issueDate",
      "permanentAddress",
    ]);
  });

  // Nhập tay không có QR -> không có 4 field profile; 4 ô ASM đó xuất rỗng.
  it("nhập tay (không QR) -> chỉ 2 field", () => {
    const payload = buildCheckinPayload({ idNumber: "001099012345", fullName: "Nguyễn Văn A" } as never);
    expect(Object.keys(payload).sort()).toEqual(["fullName", "idNumber"]);
  });

  it("tên rỗng -> throw (không gửi payload hỏng)", () => {
    expect(() => buildCheckinPayload(decodeCCCDQR("001099012345|||01011999|Nam|HN|01012021"))).toThrow();
  });
});

describe("checkinPayloadSchema (biên dữ liệu, strict)", () => {
  const ok = { idNumber: "001099012345", fullName: "Nguyễn Văn A" };

  it("nhận payload hợp lệ", () => {
    expect(checkinPayloadSchema.safeParse(ok).success).toBe(true);
  });

  it("nhận payload đủ 4 field profile", () => {
    const full = { ...ok, dateOfBirth: "01011999", gender: "Nam", permanentAddress: "Hà Nội", issueDate: "01012021" };
    expect(checkinPayloadSchema.safeParse(full).success).toBe(true);
  });

  it.each([
    ["field ảnh", { ...ok, image: "iVBORw0KGgo=" }],
    ["profile nửa vời (thiếu gender)", { ...ok, dateOfBirth: "01011999", permanentAddress: "HN", issueDate: "01012021" }],
    ["ngày sinh sai định dạng", { ...ok, dateOfBirth: "1999-01-01", gender: "Nam", permanentAddress: "HN", issueDate: "01012021" }],
    ["giới tính lạ", { ...ok, dateOfBirth: "01011999", gender: "Khác", permanentAddress: "HN", issueDate: "01012021" }],
    ["địa chỉ rỗng", { ...ok, dateOfBirth: "01011999", gender: "Nam", permanentAddress: "  ", issueDate: "01012021" }],
    ["địa chỉ > 300", { ...ok, dateOfBirth: "01011999", gender: "Nam", permanentAddress: "a".repeat(301), issueDate: "01012021" }],
    ["field pixels", { ...ok, pixels: [0, 0, 0] }],
    ["tỉnh 097", { ...ok, idNumber: "097099012345" }],
    ["giới tính 4", { ...ok, idNumber: "001499012345" }],
    ["11 số", { ...ok, idNumber: "00109901234" }],
    ["tên rỗng", { ...ok, fullName: "   " }],
    ["tên > 100", { ...ok, fullName: "A".repeat(101) }],
    ["không phải object", "001099012345"],
  ])("từ chối %s", (_name, input: unknown) => {
    expect(checkinPayloadSchema.safeParse(input).success).toBe(false);
  });
});
