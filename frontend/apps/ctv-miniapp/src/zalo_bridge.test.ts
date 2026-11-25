import { afterEach, describe, expect, it, vi } from "vitest";

const setNavigationBarTitle = vi.fn(async (_a: { title: string }) => undefined);
vi.mock("zmp-sdk", () => ({ setNavigationBarTitle }));

afterEach(() => vi.unstubAllGlobals());

describe("setZaloTitle", () => {
  it("ngoài Zalo -> không nạp zmp-sdk (SDK tự gọi login và reject khi chạy ngoài Zalo)", async () => {
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 (Linux; Android 14) Chrome/130" });
    const { setZaloTitle } = await import("./zalo_bridge");
    await expect(setZaloTitle("Lịch")).resolves.toBe(false);
    expect(setNavigationBarTitle).not.toHaveBeenCalled();
  });

  it("trong Zalo webview -> gọi setNavigationBarTitle", async () => {
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 (Linux; Android 14) Zalo android/12345 ZaloTheme/light" });
    const { setZaloTitle } = await import("./zalo_bridge");
    await expect(setZaloTitle("Lịch")).resolves.toBe(true);
    expect(setNavigationBarTitle).toHaveBeenCalledWith({ title: "Lịch" });
  });
});
