import { describe, expect, it } from "vitest";
import { ApiError, NetworkError } from "@villasync/api-contract";
import { classifyExchangeError, refreshDelayMs, retryDelayMs } from "./zalo_session";

describe("refreshDelayMs", () => {
  const exp = Date.parse("2026-10-27T10:15:00Z");

  it("đổi lại khi JWT còn 2 phút (theo giờ server)", () => {
    expect(refreshDelayMs(exp, Date.parse("2026-10-27T10:00:00Z"))).toBe(13 * 60_000);
  });

  it("đã qua mốc 2 phút -> đổi ngay (0), không âm", () => {
    expect(refreshDelayMs(exp, Date.parse("2026-10-27T10:14:00Z"))).toBe(0);
    expect(refreshDelayMs(exp, Date.parse("2026-10-27T10:20:00Z"))).toBe(0);
  });
});

describe("retryDelayMs", () => {
  it("1s, 2s, 4s… tối đa 30s", () => {
    expect([0, 1, 2, 3, 4, 5, 6, 20].map(retryDelayMs)).toEqual([1000, 2000, 4000, 8000, 16000, 30000, 30000, 30000]);
  });
});

describe("classifyExchangeError", () => {
  it.each([
    [new ApiError(403, "not_member"), "not_member"],
    [new ApiError(401, "zalo_token_invalid"), "zalo_rejected"],
    [new ApiError(400, "invalid_body"), "zalo_rejected"],
    [new RangeError("accessToken is not a Zalo token"), "zalo_rejected"],
    [new Error("zmp getAccessToken failed"), "zalo_rejected"],
    [new NetworkError(), "retryable"],
    [new ApiError(503, "zalo_unavailable"), "retryable"],
    [new ApiError(500, "internal"), "retryable"],
    [new ApiError(429, "rate_limited"), "retryable"],
    [new ApiError(200, "bad_response"), "retryable"],
  ])("%s -> %s", (err, want) => {
    expect(classifyExchangeError(err)).toBe(want);
  });
});
