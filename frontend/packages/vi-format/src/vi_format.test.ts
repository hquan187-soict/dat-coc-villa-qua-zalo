import { describe, expect, it } from "vitest";
import {
  formatDmyTyping,
  formatMmSs,
  formatNightLabel,
  formatNightLabelWithYear,
  formatVnTime,
  formatVnd,
  parseDmyInput,
  secondsUntil,
} from "./vi_format";

describe("vi_format", () => {
  it("tiền VND theo vi-VN", () => {
    expect(formatVnd(500000).replace(/\s/g, " ")).toBe("500.000 ₫");
  });

  it("giờ hiển thị theo Asia/Ho_Chi_Minh, không theo múi giờ máy", () => {
    expect(formatVnTime("2026-10-27T03:15:00Z")).toBe("10:15");
  });

  it("nhãn đêm có thứ + ngày/tháng (+ năm khi cần)", () => {
    expect(formatNightLabel("2026-10-31")).toBe("T7 31/10");
    expect(formatNightLabel("2026-11-01")).toBe("CN 01/11");
    expect(formatNightLabelWithYear("2026-10-31")).toBe("T7 31/10/2026");
  });

  it("gõ và phân tích ngày dd/mm/yyyy độc lập ngôn ngữ trình duyệt", () => {
    expect(formatDmyTyping("15082026")).toBe("15/08/2026");
    expect(parseDmyInput("15/08/2026")).toBe("2026-08-15");
    expect(parseDmyInput("2026-08-15")).toBe("2026-08-15");
    expect(parseDmyInput("31/02/2026")).toBeNull();
  });

  it("đếm ngược mm:ss, không âm", () => {
    expect(formatMmSs(900)).toBe("15:00");
    expect(formatMmSs(59)).toBe("00:59");
    expect(formatMmSs(-3)).toBe("00:00");
    expect(secondsUntil("2026-10-27T03:15:00Z", Date.parse("2026-10-27T03:14:00.400Z"))).toBe(60);
  });
});

describe("vnToday", () => {
  it("17:30 UTC 31/10 = 01/11 ở Việt Nam", async () => {
    const { vnToday } = await import("./vi_format");
    expect(vnToday(Date.parse("2026-10-31T17:30:00Z"))).toBe("2026-11-01");
  });
});

describe("formatVnDateTime", () => {
  it("ngày giờ đầy đủ theo giờ Việt Nam", async () => {
    const { formatVnDateTime } = await import("./vi_format");
    expect(formatVnDateTime("2026-10-27T02:15:00Z")).toBe("27/10/2026 09:15");
    expect(formatVnDateTime("2026-10-31T17:30:00Z")).toBe("01/11/2026 00:30");
  });
});
