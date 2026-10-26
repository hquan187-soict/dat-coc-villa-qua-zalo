import { describe, expect, it } from "vitest";
import { decodeFrameSafely, withRAMWipe, type PixelCanvas, type PixelContext } from "./ram_frame_wiper";

const allZero = (buf: Uint8ClampedArray): boolean => buf.every((b) => b === 0);

// Frame giả lập pixel thật (khác 0) — Node không có ImageData/OffscreenCanvas.
function fakeImageData(width: number, height: number): ImageData {
  return { data: new Uint8ClampedArray(width * height * 4).fill(200), width, height, colorSpace: "srgb" };
}

// getImageData trả BẢN SAO mới mỗi lần (giống trình duyệt) -> ghi lại để kiểm từng bản đã bị xóa.
function fakeCanvas(width: number, height: number): { canvas: PixelCanvas; handed: ImageData[] } {
  const handed: ImageData[] = [];
  const ctx: PixelContext = {
    getImageData: (_sx: number, _sy: number, sw: number, sh: number) => {
      const img = fakeImageData(sw, sh);
      handed.push(img);
      return img;
    },
    putImageData: () => undefined,
    clearRect: () => undefined,
  };
  return { canvas: { width, height, getContext: () => ctx }, handed };
}

describe("decodeFrameSafely", () => {
  it("decode OK -> trả data, pixel về 0", async () => {
    const frame = fakeImageData(4, 4);
    let sawPixels = false;
    const res = await decodeFrameSafely(frame, (px) => {
      sawPixels = !allZero(px);
      return "qr";
    });
    expect(sawPixels).toBe(true);
    expect(res).toEqual({ data: "qr", wiped: true });
    expect(allZero(frame.data)).toBe(true);
  });

  it("decode THROW -> vẫn fill(0) trong finally, lỗi được ném tiếp", async () => {
    const frame = fakeImageData(4, 4);
    await expect(
      decodeFrameSafely(frame, () => {
        throw new Error("qr not found");
      }),
    ).rejects.toThrow("qr not found");
    expect(allZero(frame.data)).toBe(true);
  });
});

describe("withRAMWipe", () => {
  it("decodeFn nhận pixel từ getImageData; decode THROW -> mọi bản sao pixel đều bị xóa", async () => {
    const { canvas, handed } = fakeCanvas(4, 4);
    let received: Uint8ClampedArray | undefined;
    await expect(
      withRAMWipe(canvas, (px) => {
        received = px;
        expect(allZero(px)).toBe(false);
        throw new Error("decode crash");
      }),
    ).rejects.toThrow("decode crash");
    expect(handed.length).toBeGreaterThan(0);
    expect(received).toBe(handed[0]?.data);
    for (const img of handed) expect(allZero(img.data)).toBe(true);
  });

  it("decode OK -> trả data, mọi bản sao pixel bị xóa", async () => {
    const { canvas, handed } = fakeCanvas(2, 2);
    const res = await withRAMWipe(canvas, (_px, w, h) => `${w}x${h}`);
    expect(res).toEqual({ data: "2x2", wiped: true });
    for (const img of handed) expect(allZero(img.data)).toBe(true);
  });

  it("không có 2D context -> throw", async () => {
    const canvas: PixelCanvas = { width: 1, height: 1, getContext: () => null };
    await expect(withRAMWipe(canvas, () => "x")).rejects.toThrow("2D context");
  });
});

describe("PixelCanvas", () => {
  it("OffscreenCanvas thật khớp kiểu PixelCanvas (kiểm lúc compile)", () => {
    const accepts = (c: OffscreenCanvas): PixelCanvas => c;
    expect(typeof accepts).toBe("function");
  });
});
