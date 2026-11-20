import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { DepositReportScreen } from "./deposit_report_screen";
import { fakeApi, json } from "../../test/fake_api";

const row = (holdId: number, over: Record<string, unknown>) => ({
  holdId, paymentRef: `VS0000000${holdId}`, propertyId: 11, propertyName: "Villa Sóc Sơn", checkIn: "2026-11-01", checkOut: "2026-11-03",
  rooms: [0, 2], requiredAmount: 500000, receivedAmount: 500000, totalAmount: 5000000, status: "CONFIRMED", paymentFlag: null,
  bookingId: 70 + holdId, createdBy: "ctv_1", createdAt: "2026-10-27T02:15:00Z", ...over,
});

afterEach(cleanup);

describe("DepositReportScreen", () => {
  it("VND vi-VN + giờ VN + cờ LATE/OVERPAID nổi bật + tải thêm theo cursor", async () => {
    const pages = [
      { items: [row(1, { paymentFlag: "OVERPAID", receivedAmount: 600000 }), row(2, { status: "LATE_PAYMENT", paymentFlag: "LATE_PAYMENT", bookingId: null })], nextCursor: "c1" },
      { items: [row(3, { status: "ACTIVE", receivedAmount: 0, bookingId: null })], nextCursor: null },
    ];
    const f = fakeApi({ "GET /api/reports/deposits": () => json(200, pages.shift()) });
    render(<DepositReportScreen api={f.api} today="2026-10-27" />);

    const overpaid = await screen.findByRole("row", { name: /VS00000001/ });
    expect(within(overpaid).getByText(/600\.000\s₫/)).toBeTruthy();
    expect(within(overpaid).getByText("27/10/2026 09:15")).toBeTruthy();
    expect(within(overpaid).getByText("Chuyển thừa")).toBeTruthy();
    expect(overpaid.getAttribute("data-flag")).toBe("OVERPAID");
    const late = screen.getByRole("row", { name: /VS00000002/ });
    expect(within(late).getByText("Tiền về trễ")).toBeTruthy();
    expect(late.getAttribute("data-flag")).toBe("LATE_PAYMENT");

    fireEvent.click(screen.getByRole("button", { name: "Tải thêm" }));
    expect(await screen.findByRole("row", { name: /VS00000003/ })).toBeTruthy();
    expect(f.fetchFn.mock.calls[1]?.[0]).toMatch(/cursor=c1/);
    expect(screen.queryByRole("button", { name: "Tải thêm" })).toBeNull();
  });

  it("đổi bộ lọc ngày -> tải lại từ trang đầu với from/to mới", async () => {
    const f = fakeApi({ "GET /api/reports/deposits": () => json(200, { items: [], nextCursor: null }) });
    render(<DepositReportScreen api={f.api} today="2026-10-27" />);
    await waitFor(() => expect(f.fetchFn).toHaveBeenCalledTimes(1));
    expect(f.fetchFn.mock.calls[0]?.[0]).toMatch(/from=2026-10-01&to=2026-10-27/);
    fireEvent.change(screen.getByLabelText("Từ ngày"), { target: { value: "2026-09-01" } });
    fireEvent.click(screen.getByRole("button", { name: "Lọc" }));
    await waitFor(() => expect(f.fetchFn).toHaveBeenCalledTimes(2));
    expect(f.fetchFn.mock.calls[1]?.[0]).toMatch(/from=2026-09-01&to=2026-10-27/);
    expect(f.fetchFn.mock.calls[1]?.[0]).not.toMatch(/cursor/);
    expect(await screen.findByText(/Không có lượt giữ căn/)).toBeTruthy();
  });

  it("bộ lọc Cần xem lọc các lượt có cờ LATE_PAYMENT/OVERPAID và hiện hướng dẫn", async () => {
    const f = fakeApi({
      "GET /api/reports/deposits": () => json(200, {
        items: [row(1, { paymentFlag: null }), row(2, { status: "LATE_PAYMENT", paymentFlag: "LATE_PAYMENT", bookingId: null })],
        nextCursor: null,
      }),
    });
    render(<DepositReportScreen api={f.api} today="2026-10-27" />);
    await screen.findByRole("row", { name: /VS00000001/ });
    expect(screen.getByText(/Hướng dẫn:/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Cần xem \(1\)/ }));
    expect(screen.queryByRole("row", { name: /VS00000001/ })).toBeNull();
    expect(screen.getByRole("row", { name: /VS00000002/ })).toBeTruthy();
  });
});
