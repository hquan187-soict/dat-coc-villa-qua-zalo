import { describe, expect, it } from "vitest";
import type { Availability } from "@villasync/api-contract";
import { freeRoomsForRange, nextRange, stayDates } from "./night_selection";

const av: Availability = {
  propertyId: 11, from: "2026-11-01", to: "2026-11-04", allowedRooms: [0, 1, 2, 3],
  nights: [
    { night: "2026-11-01", bookedRooms: [0], heldRooms: [] },
    { night: "2026-11-02", bookedRooms: [], heldRooms: [1] },
    { night: "2026-11-03", bookedRooms: [], heldRooms: [] },
  ],
};

describe("night_selection", () => {
  it("chạm lần 1 = bắt đầu, lần 2 = kết thúc, lần 3 = chọn lại", () => {
    const a = nextRange(null, "2026-11-02");
    expect(a).toEqual({ first: "2026-11-02", last: "2026-11-02", pending: true });
    const b = nextRange(a, "2026-11-03");
    expect(b).toEqual({ first: "2026-11-02", last: "2026-11-03" });
    expect(nextRange(b, "2026-11-01")).toEqual({ first: "2026-11-01", last: "2026-11-01", pending: true });
  });

  it("chạm đêm sớm hơn khi đang chọn -> đảo thứ tự", () => {
    expect(nextRange({ first: "2026-11-03", last: "2026-11-03", pending: true }, "2026-11-01")).toEqual({ first: "2026-11-01", last: "2026-11-03" });
  });

  it("phòng trống = trống MỌI đêm trong khoảng", () => {
    expect(freeRoomsForRange(av, { first: "2026-11-01", last: "2026-11-03" })).toEqual([2, 3]);
    expect(freeRoomsForRange(av, { first: "2026-11-03", last: "2026-11-03" })).toEqual([0, 1, 2, 3]);
  });

  it("checkOut = sáng hôm sau đêm cuối", () => {
    expect(stayDates({ first: "2026-11-01", last: "2026-11-02" })).toEqual({ checkIn: "2026-11-01", checkOut: "2026-11-03" });
    expect(stayDates({ first: "2026-12-31", last: "2026-12-31" })).toEqual({ checkIn: "2026-12-31", checkOut: "2027-01-01" });
  });
});
