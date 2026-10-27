import { describe, expect, it, vi } from "vitest";
import { vibrateOnce } from "./haptics";

describe("vibrateOnce", () => {
  it("có navigator.vibrate -> rung 100ms", () => {
    const vibrate = vi.fn(() => true);
    vibrateOnce({ vibrate });
    expect(vibrate).toHaveBeenCalledWith(100);
  });

  it("iOS (không có vibrate) -> không ném lỗi", () => {
    expect(() => vibrateOnce({})).not.toThrow();
  });
});
