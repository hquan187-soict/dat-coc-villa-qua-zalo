import { afterEach, describe, expect, it, vi } from "vitest";

const requestCameraPermission = vi.fn<(a: object) => Promise<{ userAllow: boolean; message: string }>>();
vi.mock("zmp-sdk", () => ({ requestCameraPermission }));

const ZALO_UA = "Mozilla/5.0 (Linux; Android 14) Zalo android/12345 ZaloTheme/light";

afterEach(() => {
  vi.unstubAllGlobals();
  requestCameraPermission.mockReset();
});

describe("requestZaloCamera", () => {
  it("ngoài Zalo -> unknown, không nạp zmp-sdk", async () => {
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 (iPhone) Safari/605" });
    const { requestZaloCamera } = await import("./zalo_bridge");
    await expect(requestZaloCamera()).resolves.toBe("unknown");
    expect(requestCameraPermission).not.toHaveBeenCalled();
  });

  it.each([[true, "granted"], [false, "denied"]] as const)("trong Zalo, userAllow=%s -> %s", async (userAllow, expected) => {
    vi.stubGlobal("navigator", { userAgent: ZALO_UA });
    requestCameraPermission.mockResolvedValue({ userAllow, message: "" });
    const { requestZaloCamera } = await import("./zalo_bridge");
    await expect(requestZaloCamera()).resolves.toBe(expected);
  });

  it("SDK lỗi (Zalo cũ) -> unknown để vẫn thử mở camera trực tiếp", async () => {
    vi.stubGlobal("navigator", { userAgent: ZALO_UA });
    requestCameraPermission.mockRejectedValue(new Error("unsupported"));
    const { requestZaloCamera } = await import("./zalo_bridge");
    await expect(requestZaloCamera()).resolves.toBe("unknown");
  });
});
