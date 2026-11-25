import { describe, expect, it } from "vitest";
import { decodeCccdQrFromFrame, type BarcodeReader, type DecodedBarcode } from "./wasm_qr_decoder";

const QR = "001099012345||Nguyễn Văn A|01011999|Nam|Hà Nội|01012021"; // tổng hợp, hợp lệ cccd-core
const allZero = (b: Uint8ClampedArray): boolean => b.every((x) => x === 0);
const frame = (): ImageData => ({ data: new Uint8ClampedArray(16).fill(200), width: 2, height: 2, colorSpace: "srgb" });

// Reader giả: thấy pixel còn SỐNG (chưa wipe) rồi mới trả/ném.
const reader = (out: DecodedBarcode[] | Error): BarcodeReader => async (f) => {
  expect(allZero(f.data)).toBe(false);
  if (out instanceof Error) throw out;
  return out;
};

describe("decodeCccdQrFromFrame (WASM QR, zero-image)", () => {
  it("trả text QR hợp lệ; pixel về 0 trong finally", async () => {
    const f = frame();
    const got = await decodeCccdQrFromFrame(f, reader([{ text: QR, format: "QRCode", isValid: true }]));
    expect(got).toBe(QR);
    expect(allZero(f.data)).toBe(true);
  });

  it("reader throw -> ném lỗi, pixel vẫn về 0", async () => {
    const f = frame();
    await expect(decodeCccdQrFromFrame(f, reader(new Error("wasm boom")))).rejects.toThrow("wasm boom");
    expect(allZero(f.data)).toBe(true);
  });

  it("không có QR -> qr_not_found, pixel về 0", async () => {
    const f = frame();
    await expect(decodeCccdQrFromFrame(f, reader([]))).rejects.toThrow(/qr_not_found/);
    expect(allZero(f.data)).toBe(true);
  });

  it("kết quả không hợp lệ / sai format -> qr_not_found", async () => {
    await expect(
      decodeCccdQrFromFrame(frame(), reader([{ text: "x", format: "QRCode", isValid: false }])),
    ).rejects.toThrow(/qr_not_found/);
    await expect(
      decodeCccdQrFromFrame(frame(), reader([{ text: "x", format: "DataMatrix", isValid: true }])),
    ).rejects.toThrow(/qr_not_found/);
  });

  it("bỏ qua text rỗng, lấy QRCode hợp lệ kế", async () => {
    const got = await decodeCccdQrFromFrame(
      frame(),
      reader([{ text: "", format: "QRCode", isValid: true }, { text: QR, format: "QRCode", isValid: true }]),
    );
    expect(got).toBe(QR);
  });
});
