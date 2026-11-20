import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { BankAccountsScreen } from "../bank-accounts/bank_accounts_screen";
import { CalendarScreen } from "../calendar/calendar_screen";
import { CtvListScreen } from "../ctvs/ctv_list_screen";
import { PricingScreen } from "../pricing/pricing_screen";
import { DepositReportScreen } from "../reports/deposit_report_screen";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

// Dữ liệu tổng hợp. Mỗi dòng tóm tắt dưới tiêu đề phải được ĐẾM từ chính các dòng trên màn.
const T = "2026-11-12T03:00:00Z";

describe("Dòng tóm tắt dưới tiêu đề của các màn admin", () => {
  it("Lịch: phòng trống của đêm đầu và số đêm kín phòng", async () => {
    const f = fakeApi({
      "GET /api/properties": () => json(200, { properties: [{ id: 1, name: "Villa Mây", roomCount: 2, allowedRooms: [0, 1], address: "" }] }),
      "GET /api/properties/1/availability": () => json(200, { propertyId: 1, from: "2026-11-12", to: "2026-11-14", allowedRooms: [0, 1],
        nights: [{ night: "2026-11-12", bookedRooms: [0], heldRooms: [] }, { night: "2026-11-13", bookedRooms: [0], heldRooms: [1] }] }),
    });
    render(<CalendarScreen api={f.api} today="2026-11-12" />);
    expect(await screen.findByText(/còn 1\/2 phòng trống\./)).toBeTruthy();
    expect(screen.getByText(/1 trong 2 đêm này đã kín phòng\./)).toBeTruthy();
  });

  it("Báo cáo cọc: số lượt đang hiện và số lượt cần xem", async () => {
    const row = (holdId: number, paymentFlag: string | null) => ({ holdId, paymentRef: `VS0000000${holdId}`, propertyId: 1, propertyName: "Villa Mây", checkIn: "2026-11-15",
      checkOut: "2026-11-16", rooms: [0], requiredAmount: 300000, receivedAmount: 300000, totalAmount: 1000000, status: "CONFIRMED", paymentFlag, bookingId: null, createdBy: null, createdAt: T });
    const f = fakeApi({ "GET /api/reports/deposits": () => json(200, { items: [row(1, null), row(2, "LATE_PAYMENT")], nextCursor: null }) });
    render(<DepositReportScreen api={f.api} today="2026-11-12" />);
    expect(await screen.findByText(/Đang hiện 2 lượt giữ căn\./)).toBeTruthy();
    expect(screen.getByText(/1 lượt cần xem: 1 tiền về trễ\./)).toBeTruthy();
  });

  it("CTV: người đang hoạt động và người đã bị thu hồi", async () => {
    const ctv = (userId: string, revokedAt: string | null) => ({ userId, displayName: `CTV ${userId}`, role: "ctv", createdAt: T, revokedAt });
    const f = fakeApi({ "GET /api/ctvs": () => json(200, { ctvs: [ctv("a1", null), ctv("a2", T)] }), "GET /api/invites": () => json(200, { invites: [] }) });
    render(<CtvListScreen api={f.api} />);
    expect(await screen.findByText("1 CTV đang được giữ căn thay bạn, 1 người đã bị thu hồi quyền.")).toBeTruthy();
  });

  it("Tài khoản nhận tiền: chưa có tài khoản đã xác minh thì nói rõ hậu quả", async () => {
    const acct = (id: number, status: string) => ({ id, bankBin: "970436", accountNo: `00110012345${id}`, accountName: "NGUYEN VAN CHU", status, verifiedAt: status === "verified" ? T : null, verifyExpiresAt: null, createdAt: T });
    const pendingOnly = fakeApi({ "GET /api/bank-accounts": () => json(200, { accounts: [acct(1, "pending")] }) });
    render(<BankAccountsScreen api={pendingOnly.api} />);
    expect(await screen.findByText(/Chưa tài khoản nào được xác minh: CTV chưa giữ căn được/)).toBeTruthy();
    cleanup();
    const mixed = fakeApi({ "GET /api/bank-accounts": () => json(200, { accounts: [acct(1, "verified"), acct(2, "pending")] }) });
    render(<BankAccountsScreen api={mixed.api} />);
    expect(await screen.findByText(/Khách chuyển cọc vào 1 tài khoản của bạn; 1 tài khoản còn chờ/)).toBeTruthy();
  });

  it("Giá: chưa cài giá thì báo CTV chưa giữ được; gõ giá và % thì hiện tiền cọc mẫu", async () => {
    const f = fakeApi({ "GET /api/properties/7/pricing": () => json(200, { pricing: null, overrides: [] }) });
    render(<PricingScreen api={f.api} propertyId={7} today="2026-11-12" />);
    expect(await screen.findByText("Chưa cài giá: CTV chưa giữ căn này được.")).toBeTruthy();
    expect(screen.getByText(/Nhập giá ngày thường và phần trăm cọc/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Giá ngày thường (VND/phòng/đêm)"), { target: { value: "1.200.000" } });
    fireEvent.change(screen.getByLabelText("Cọc (%)"), { target: { value: "30" } });
    expect(screen.getByText(/khách cọc 360\.000\s₫\./)).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Cọc (%)"), { target: { value: "0" } });
    expect(screen.queryByText(/khách cọc/)).toBeNull();
  });
});
