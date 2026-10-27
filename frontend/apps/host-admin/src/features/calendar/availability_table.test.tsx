import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { AvailabilityTable } from "./availability_table";

afterEach(cleanup);

describe("AvailabilityTable", () => {
  it("mỗi ô phòng × đêm có chữ (không chỉ màu): Đặt / Giữ / Trống / Không bán", () => {
    render(
      <AvailabilityTable
        availability={{
          propertyId: 11, from: "2026-11-01", to: "2026-11-03", allowedRooms: [0, 1, 2],
          nights: [
            { night: "2026-11-01", bookedRooms: [0], heldRooms: [1] },
            { night: "2026-11-02", bookedRooms: [], heldRooms: [] },
          ],
        }}
        roomCount={4}
      />,
    );
    const first = screen.getByRole("row", { name: /CN 01\/11/ });
    expect(within(first).getAllByRole("cell").map((c) => c.textContent)).toEqual(["Đặt", "Giữ", "Trống", "Không bán"]);
    expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual(["Đêm", "Phòng 1", "Phòng 2", "Phòng 3", "Phòng 4"]);
  });
});
