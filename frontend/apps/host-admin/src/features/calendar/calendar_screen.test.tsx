import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { CalendarScreen } from "./calendar_screen";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

const prop = { id: 1, name: "Villa Mây", roomCount: 2, allowedRooms: [0, 1], address: "Sóc Sơn" };
const avail = { propertyId: 1, from: "2026-11-12", to: "2026-11-26", allowedRooms: [0, 1], nights: [{ night: "2026-11-12", bookedRooms: [], heldRooms: [] }] };

describe("CalendarScreen: thanh 4 bước sẵn sàng", () => {
  it("thiếu STK xác minh hoặc CTV -> hiện các bước còn thiếu", async () => {
    const f = fakeApi({
      "GET /api/properties": () => json(200, { properties: [prop] }),
      "GET /api/properties/1/availability": () => json(200, avail),
      "GET /api/properties/1/pricing": () => json(200, { pricing: null, overrides: [] }),
      "GET /api/bank-accounts": () => json(200, { accounts: [] }),
      "GET /api/ctvs": () => json(200, { ctvs: [] }),
    });
    render(<CalendarScreen api={f.api} today="2026-11-12" />);
    expect(await screen.findByText(/Cần hoàn tất trước khi CTV giữ căn/)).toBeTruthy();
    expect(screen.getByRole("link", { name: "3. Xác minh STK" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "4. Mời CTV" })).toBeTruthy();
  });

  it("đủ 4 bước -> ẩn thanh nhắc thiết lập", async () => {
    const f = fakeApi({
      "GET /api/properties": () => json(200, { properties: [prop] }),
      "GET /api/properties/1/availability": () => json(200, avail),
      "GET /api/properties/1/pricing": () => json(200, { pricing: { weekdayRate: 1000000, weekendRate: 1200000, depositPercent: 30, updatedAt: "2026-11-12T00:00:00Z" }, overrides: [] }),
      "GET /api/bank-accounts": () => json(200, { accounts: [{ id: 1, bankBin: "970436", accountNo: "001100", accountName: "A", status: "verified", verifiedAt: "2026-11-01T00:00:00Z", verifyExpiresAt: null, createdAt: "2026-11-01T00:00:00Z" }] }),
      "GET /api/ctvs": () => json(200, { ctvs: [{ userId: "c1", displayName: "CTV 1", role: "ctv", createdAt: "2026-11-01T00:00:00Z", revokedAt: null }] }),
    });
    render(<CalendarScreen api={f.api} today="2026-11-12" />);
    await screen.findByText(/còn 2\/2 phòng trống/);
    expect(screen.queryByText(/Cần hoàn tất trước khi CTV giữ căn/)).toBeNull();
  });
});
