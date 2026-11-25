import { afterEach, describe, expect, it, vi } from "vitest";
import { createCameraFrameSource } from "./camera_frame_source";

// Canvas giả: ghi lại mọi canvas được tạo để soi nó đã bị wipe (width/height = 0) sau mỗi grab.
class FakeCanvas {
  static made: FakeCanvas[] = [];
  static failRead = false;
  pixels: Uint8ClampedArray;
  cleared = false;
  constructor(public width: number, public height: number) {
    this.pixels = new Uint8ClampedArray(width * height * 4);
    FakeCanvas.made.push(this);
  }
  getContext() {
    return {
      drawImage: () => {
        this.pixels.fill(200);
      },
      getImageData: (): ImageData => {
        if (FakeCanvas.failRead && !this.cleared && this.pixels.some((x) => x !== 0)) {
          FakeCanvas.failRead = false;
          throw new Error("read failed");
        }
        return { data: new Uint8ClampedArray(this.pixels), width: this.width, height: this.height, colorSpace: "srgb" };
      },
      putImageData: (img: ImageData) => {
        this.pixels.set(img.data);
      },
      clearRect: () => {
        this.cleared = true;
      },
    };
  }
}

function stubCamera(size = 2) {
  const track = { stop: vi.fn() };
  const stream = { getTracks: () => [track] };
  const getUserMedia = vi.fn(async () => stream);
  vi.stubGlobal("navigator", { mediaDevices: { getUserMedia } });
  vi.stubGlobal("OffscreenCanvas", FakeCanvas);
  vi.spyOn(HTMLMediaElement.prototype, "play").mockResolvedValue(undefined);
  // happy-dom has no camera pipeline: accept the fake stream and report a frame size.
  let attached: unknown = null;
  Object.defineProperty(HTMLMediaElement.prototype, "srcObject", {
    configurable: true,
    get: () => attached,
    set: (v: unknown) => {
      attached = v;
    },
  });
  Object.defineProperty(HTMLVideoElement.prototype, "videoWidth", { configurable: true, get: () => (attached ? size : 0) });
  Object.defineProperty(HTMLVideoElement.prototype, "videoHeight", { configurable: true, get: () => (attached ? size : 0) });
  return { track, getUserMedia };
}

afterEach(() => {
  vi.unstubAllGlobals();
  FakeCanvas.made = [];
  FakeCanvas.failRead = false;
});

describe("createCameraFrameSource (nguồn khung streaming, zero-image)", () => {
  it("mở camera sau; trả <video> sống để làm khung ngắm", async () => {
    const cam = stubCamera();
    const source = await createCameraFrameSource();
    expect(cam.getUserMedia).toHaveBeenCalledWith({ video: expect.objectContaining({ facingMode: "environment" }) });
    expect(source.videoElement.tagName).toBe("VIDEO");
    expect(source.videoElement.muted).toBe(true);
    source.close();
  });

  it("grab gọi nhiều lần: mỗi lần 1 canvas MỚI, wipe ngay sau khi lấy ImageData", async () => {
    stubCamera();
    const source = await createCameraFrameSource();
    const a = await source.grab();
    const b = await source.grab();
    expect(a.data.every((x) => x === 200)).toBe(true); // frame trả về còn sống -> caller wipe
    expect(b.data.every((x) => x === 200)).toBe(true);
    expect(FakeCanvas.made).toHaveLength(2);
    for (const c of FakeCanvas.made) {
      expect(c.width).toBe(0);
      expect(c.height).toBe(0);
      expect(c.cleared).toBe(true);
      expect(c.pixels.every((x) => x === 0)).toBe(true);
    }
    source.close();
  });

  it("đọc pixel lỗi -> grab ném, canvas vẫn bị wipe trong finally", async () => {
    stubCamera();
    const source = await createCameraFrameSource();
    FakeCanvas.failRead = true;
    await expect(source.grab()).rejects.toThrow("read failed");
    expect(FakeCanvas.made).toHaveLength(1);
    expect(FakeCanvas.made[0]?.width).toBe(0);
    expect(FakeCanvas.made[0]?.pixels.every((x) => x === 0)).toBe(true);
    source.close();
  });

  it("close dừng track, gỡ stream; gọi lặp vô hại; grab sau close bị từ chối", async () => {
    const cam = stubCamera();
    const source = await createCameraFrameSource();
    source.close();
    source.close();
    expect(cam.track.stop).toHaveBeenCalledTimes(1);
    expect(source.videoElement.srcObject).toBeNull();
    await expect(source.grab()).rejects.toThrow("camera_closed");
    expect(FakeCanvas.made).toHaveLength(0);
  });

  it("thiết bị không có getUserMedia -> camera_unavailable", async () => {
    vi.stubGlobal("navigator", {});
    await expect(createCameraFrameSource()).rejects.toThrow("camera_unavailable");
  });

  it("play() bị chặn -> dừng camera rồi mới ném", async () => {
    const cam = stubCamera();
    vi.spyOn(HTMLMediaElement.prototype, "play").mockRejectedValue(new Error("autoplay blocked"));
    await expect(createCameraFrameSource()).rejects.toThrow("autoplay blocked");
    expect(cam.track.stop).toHaveBeenCalledTimes(1);
  });
});
