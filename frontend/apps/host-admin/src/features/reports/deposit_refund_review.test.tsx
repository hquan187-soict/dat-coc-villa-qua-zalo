import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { DepositReportScreen } from "./deposit_report_screen";
import { fakeApi, json } from "../../test/fake_api";

const row = (holdId: number, over: Record<string, unknown>) => ({
  holdId, paymentRef: `VS0000000${holdId}`, propertyId: 11, propertyName: "Villa Sóc Sơn", checkIn: "2026-11-01", checkOut: "2026-11-03",
  rooms: [0], requiredAmount: 720000, receivedAmount: 0, totalAmount: 2400000, status: "EXPIRED", paymentFlag: null,
  bookingId: null, createdBy: "ctv_1", createdAt: "2026-10-27T02:15:00Z", ...over,
});

afterEach(cleanup);

describe("Báo cáo cọc: cọc thiếu rồi hết hạn", () => {
  it("đã nhận tiền mà không thành booking -> 'Cần hoàn', đếm vào Cần xem; hết hạn chưa nhận tiền thì không", async () => {
    const f = fakeApi({
      "GET /api/reports/deposits": () => json(200, { items: [row(1, { receivedAmount: 100000 }), row(2, {})], nextCursor: null }),
    });
    render(<DepositReportScreen api={f.api} today="2026-10-27" />);

    const partial = await screen.findByRole("row", { name: /VS00000001/ });
    expect(within(partial).getByText(/Cần hoàn 100\.000\s₫/)).toBeTruthy();
    expect(within(screen.getByRole("row", { name: /VS00000002/ })).queryByText(/Cần hoàn/)).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Cần xem (1)" }));
    expect(screen.getByRole("row", { name: /VS00000001/ })).toBeTruthy();
    expect(screen.queryByRole("row", { name: /VS00000002/ })).toBeNull();
  });
});
