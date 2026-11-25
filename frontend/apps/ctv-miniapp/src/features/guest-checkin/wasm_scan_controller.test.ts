import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { StreamingFrameSource } from "./scan_loop";
import type { BarcodeReader } from "./wasm_qr_decoder";
import { createWasmScanController } from "./wasm_scan_port";

const QR = "001099012345||Nguyễn Văn A|01011999|Nam|Hà Nội|01012021";
const HIT = [{ text: QR, format: "QRCode", isValid: true }];
const allZero = (b: Uint8ClampedArray): boolean => b.every((x) => x === 0);

// Nguồn giả: mỗi grab trả 1 frame mới (pixel sống), giữ lại để soi wipe sau khi decode.
function fakeSource(grabImpl?: (n: number) => void) {
  const frames: ImageData[] = [];
  const close = vi.fn();
  let grabs = 0;
  const source: StreamingFrameSource = {
    videoElement: document.createElement("video"),
    grab: async () => {
      grabs += 1;
      grabImpl?.(grabs);
      const f: ImageData = { data: new Uint8ClampedArray(16).fill(200), width: 2, height: 2, colorSpace: "srgb" };
      frames.push(f);
      return f;
    },
    close,
  };
  return { source, frames, close, grabs: () => grabs };
}

// Reader giả: trượt `misses` khung đầu rồi trúng; luôn thấy pixel còn sống khi được gọi.
const readerAfter = (misses: number): BarcodeReader => {
  let n = 0;
  return async (f) => {
    expect(allZero(f.data)).toBe(false);
    n += 1;
    return n > misses ? HIT : [];
  };
};

describe("createWasmScanController (khung ngắm + lặp nhiều khung)", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("tạo factory KHÔNG mở camera; mở xong trả đúng videoElement của nguồn", async () => {
    const s = fakeSource();
    const openSource = vi.fn(async () => s.source);
    const open = createWasmScanController({ openSource, reader: readerAfter(0) });
    expect(openSource).not.toHaveBeenCalled();
    const controller = await open();
    expect(openSource).toHaveBeenCalledTimes(1);
    expect(controller.videoElement).toBe(s.source.videoElement);
    expect(s.grabs()).toBe(0); // chưa start -> chưa chụp khung nào
    controller.cancel();
  });

  it("khung 1-3 chưa thấy QR, khung 4 thấy -> trả text; mọi khung đã về 0; close 1 lần", async () => {
    const s = fakeSource();
    const controller = await createWasmScanController({ openSource: async () => s.source, reader: readerAfter(3) })();
    const result = controller.start();
    await vi.advanceTimersByTimeAsync(750); // 3 khoảng nghỉ 250ms
    await expect(result).resolves.toBe(QR);
    expect(s.grabs()).toBe(4);
    expect(s.frames.every((f) => allZero(f.data))).toBe(true);
    expect(s.close).toHaveBeenCalledTimes(1);
  });

  it("không bao giờ thấy QR -> scan_timeout đúng 20s; dừng chụp; mọi khung về 0", async () => {
    const s = fakeSource();
    const controller = await createWasmScanController({ openSource: async () => s.source, reader: async () => [] })();
    const settled = vi.fn();
    const result = controller.start();
    result.catch(settled);
    await vi.advanceTimersByTimeAsync(19_999);
    expect(settled).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    await expect(result).rejects.toThrow("scan_timeout");
    expect(s.close).toHaveBeenCalledTimes(1);
    const grabsAtTimeout = s.grabs();
    expect(grabsAtTimeout).toBeGreaterThan(10);
    await vi.advanceTimersByTimeAsync(5_000);
    expect(s.grabs()).toBe(grabsAtTimeout); // hết giờ là dừng hẳn
    expect(s.frames.every((f) => allZero(f.data))).toBe(true);
  });

  it("cancel giữa chừng -> scan_cancelled, close 1 lần, không chụp thêm", async () => {
    const s = fakeSource();
    const controller = await createWasmScanController({ openSource: async () => s.source, reader: async () => [] })();
    const result = controller.start();
    const rejected = expect(result).rejects.toThrow("scan_cancelled");
    await vi.advanceTimersByTimeAsync(600);
    const grabsAtCancel = s.grabs();
    controller.cancel();
    controller.cancel(); // gọi lặp vô hại
    await rejected;
    await vi.advanceTimersByTimeAsync(30_000);
    expect(s.grabs()).toBe(grabsAtCancel);
    expect(s.close).toHaveBeenCalledTimes(1);
    expect(s.frames.every((f) => allZero(f.data))).toBe(true);
  });

  it("cancel trước start -> đóng camera ngay; start từ chối scan_cancelled, không chụp", async () => {
    const s = fakeSource();
    const controller = await createWasmScanController({ openSource: async () => s.source, reader: readerAfter(0) })();
    controller.cancel();
    expect(s.close).toHaveBeenCalledTimes(1);
    await expect(controller.start()).rejects.toThrow("scan_cancelled");
    expect(s.grabs()).toBe(0);
  });

  it("reader ném lỗi -> khung đó vẫn về 0, vòng lặp chạy tiếp tới khi trúng", async () => {
    const s = fakeSource();
    let n = 0;
    const reader: BarcodeReader = async () => {
      n += 1;
      if (n === 1) throw new Error("wasm boom");
      return HIT;
    };
    const controller = await createWasmScanController({ openSource: async () => s.source, reader })();
    const result = controller.start();
    await vi.advanceTimersByTimeAsync(0);
    expect(s.frames).toHaveLength(1);
    expect(allZero(s.frames[0]?.data ?? new Uint8ClampedArray([1]))).toBe(true); // khung lỗi đã wipe
    await vi.advanceTimersByTimeAsync(250);
    await expect(result).resolves.toBe(QR);
    expect(s.frames.every((f) => allZero(f.data))).toBe(true);
  });

  it("grab lỗi tạm thời (camera chưa có khung) -> thử lại khung sau", async () => {
    const s = fakeSource((n) => {
      if (n <= 2) throw new Error("camera_no_frame");
    });
    const controller = await createWasmScanController({ openSource: async () => s.source, reader: readerAfter(0) })();
    const result = controller.start();
    await vi.advanceTimersByTimeAsync(500);
    await expect(result).resolves.toBe(QR);
    expect(s.grabs()).toBe(3);
    expect(s.close).toHaveBeenCalledTimes(1);
  });

  it("QR đọc được sau khi đã cancel -> bỏ kết quả, khung vẫn về 0", async () => {
    const s = fakeSource();
    let release: (() => void) | undefined;
    const reader: BarcodeReader = (f) =>
      new Promise((resolve) => {
        release = () => resolve(f.data[0] === 200 ? HIT : []);
      });
    const controller = await createWasmScanController({ openSource: async () => s.source, reader })();
    const result = controller.start();
    const rejected = expect(result).rejects.toThrow("scan_cancelled");
    await vi.advanceTimersByTimeAsync(0); // decode khung 1 đang treo
    controller.cancel();
    release?.();
    await rejected;
    await vi.advanceTimersByTimeAsync(0);
    expect(s.frames.every((f) => allZero(f.data))).toBe(true);
    expect(s.close).toHaveBeenCalledTimes(1);
  });

  it("start lần hai -> từ chối, không mở vòng lặp thứ hai", async () => {
    const s = fakeSource();
    const controller = await createWasmScanController({ openSource: async () => s.source, reader: readerAfter(0) })();
    await expect(controller.start()).resolves.toBe(QR);
    await expect(controller.start()).rejects.toThrow("scan_already_started");
    expect(s.grabs()).toBe(1);
  });

  it("mở camera lỗi -> factory từ chối, không có controller", async () => {
    const open = createWasmScanController({
      openSource: async () => {
        throw new Error("camera_unavailable");
      },
      reader: readerAfter(0),
    });
    await expect(open()).rejects.toThrow("camera_unavailable");
  });
});
