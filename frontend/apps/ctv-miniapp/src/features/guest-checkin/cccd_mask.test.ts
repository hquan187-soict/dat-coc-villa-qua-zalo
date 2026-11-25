import { describe, expect, it } from "vitest";
import { maskCccd } from "./cccd_mask";

describe("maskCccd", () => {
  it("chỉ lộ 4 số cuối, không bao giờ đủ 12 số", () => {
    const masked = maskCccd("001099012345");
    expect(masked).toContain("2345");
    expect(masked).not.toContain("001099012345");
    expect(masked.replace(/\D/g, "")).toBe("2345");
  });
});
