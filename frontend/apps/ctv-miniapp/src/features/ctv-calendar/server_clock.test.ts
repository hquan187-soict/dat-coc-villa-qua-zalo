import { describe, expect, it } from "vitest";
import { createServerClock } from "./server_clock";

describe("createServerClock", () => {
  it("chưa sync -> dùng giờ máy", () => {
    const clock = createServerClock(() => 1_000);
    expect(clock.now()).toBe(1_000);
  });

  it.each([
    ["máy nhanh 5 phút", 5 * 60_000],
    ["máy chậm 5 phút", -5 * 60_000],
  ])("%s -> now() = giờ server (bù nửa RTT)", (_name, skew) => {
    let device = 1_800_000_000_000 + skew;
    const clock = createServerClock(() => device);
    // Request: sent at device t, 400ms RTT, server stamped the midpoint.
    const sent = device;
    device += 400;
    clock.sync(1_800_000_000_200, sent, device);
    expect(clock.now()).toBe(1_800_000_000_400);
    device += 10_000;
    expect(clock.now()).toBe(1_800_000_010_400);
  });

  it("serverTime null -> giữ offset cũ", () => {
    let device = 50_000;
    const clock = createServerClock(() => device);
    clock.sync(80_000, device, device);
    clock.sync(null, device, device);
    expect(clock.now()).toBe(80_000);
    device += 1;
    expect(clock.now()).toBe(80_001);
  });
});
