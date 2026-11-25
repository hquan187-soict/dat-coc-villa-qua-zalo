import { afterEach, describe, expect, it, vi } from "vitest";

const getAccessToken = vi.fn(async () => "zalo-at-from-sdk");
vi.mock("zmp-sdk", () => ({ getAccessToken }));

afterEach(() => vi.unstubAllGlobals());

describe("zmpAuthPort", () => {
  it("ngoài Zalo -> reject, không nạp zmp-sdk", async () => {
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 (Linux; Android 14) Chrome/130" });
    const { zmpAuthPort } = await import("./zalo_bridge");
    await expect(zmpAuthPort.getAccessToken()).rejects.toThrow();
    expect(getAccessToken).not.toHaveBeenCalled();
  });

  it("trong Zalo -> getAccessToken() của SDK", async () => {
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 (Linux; Android 14) Zalo android/12345" });
    const { zmpAuthPort } = await import("./zalo_bridge");
    await expect(zmpAuthPort.getAccessToken()).resolves.toBe("zalo-at-from-sdk");
    expect(getAccessToken).toHaveBeenCalledTimes(1);
  });
});
