import { describe, expect, it } from "vitest";
import { buildCheckinPayload, checkinPayloadSchema } from "./checkin_payload_schema";
import { decodeCCCDQR } from "./cccd_qr_decoder";

const QR = "001099012345||  Nguyễn Văn A |01011999|Nam|Hà Nội|01012021"; // tổng hợp

describe("buildCheckinPayload", () => {
  it("chỉ lấy đúng 2 field {idNumber, fullName}; bỏ ngày sinh/địa chỉ/giới tính", () => {
    const payload = buildCheckinPayload(decodeCCCDQR(QR));
    expect(payload).toEqual({ idNumber: "001099012345", fullName: "Nguyễn Văn A" });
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

  it.each([
    ["field ảnh", { ...ok, image: "iVBORw0KGgo=" }],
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
