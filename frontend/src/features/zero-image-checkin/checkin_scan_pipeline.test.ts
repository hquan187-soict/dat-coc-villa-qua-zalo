import { describe, expect, it, vi } from "vitest";
import { scanAndSubmit } from "./checkin_scan_pipeline";
import { CccdValidationError } from "./cccd_qr_decoder";
import type { FetchFn } from "./checkin_api_client";

const QR = "001099012345||Nguyễn Văn A|01011999|Nam|Hà Nội|01012021"; // tổng hợp
const allZero = (buf: Uint8ClampedArray): boolean => buf.every((b) => b === 0);

function fakeFrame(): ImageData {
  return { data: new Uint8ClampedArray(16).fill(200), width: 2, height: 2, colorSpace: "srgb" };
}

describe("scanAndSubmit (frame -> QR decoder -> API, zero-image)", () => {
  it("pixel đã về 0 TRƯỚC khi gọi mạng; body chỉ {idNumber, fullName}", async () => {
    const frame = fakeFrame();
    let zeroAtFetch = false;
    let sentBody = "";
    const fetchFn = vi.fn<FetchFn>(async (_url, init) => {
      zeroAtFetch = allZero(frame.data);
      sentBody = String(init.body);
      return new Response(null, { status: 204 });
    });
    const qrDecoder = vi.fn((px: Uint8ClampedArray) => {
      expect(allZero(px)).toBe(false);
      return QR;
    });

    await scanAndSubmit({ frame, qrDecoder, fetchFn, bookingId: 555 });

    expect(qrDecoder).toHaveBeenCalledTimes(1);
    expect(fetchFn).toHaveBeenCalledTimes(1);
    expect(zeroAtFetch).toBe(true);
    expect(JSON.parse(sentBody)).toEqual({ idNumber: "001099012345", fullName: "Nguyễn Văn A" });
  });

  it("QR decoder throw -> pixel vẫn về 0, không gọi mạng", async () => {
    const frame = fakeFrame();
    const fetchFn = vi.fn<FetchFn>(async () => new Response(null, { status: 204 }));
    const qrDecoder = (): string => {
      throw new Error("wasm decode failed");
    };

    await expect(scanAndSubmit({ frame, qrDecoder, fetchFn, bookingId: 555 })).rejects.toThrow(
      "wasm decode failed",
    );
    expect(allZero(frame.data)).toBe(true);
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("QR có CCCD sai -> CccdValidationError, pixel về 0, không gọi mạng", async () => {
    const frame = fakeFrame();
    const fetchFn = vi.fn<FetchFn>(async () => new Response(null, { status: 204 }));

    await expect(
      scanAndSubmit({ frame, qrDecoder: () => QR.replace("001", "097"), fetchFn, bookingId: 555 }),
    ).rejects.toBeInstanceOf(CccdValidationError);
    expect(allZero(frame.data)).toBe(true);
    expect(fetchFn).not.toHaveBeenCalled();
  });
});
