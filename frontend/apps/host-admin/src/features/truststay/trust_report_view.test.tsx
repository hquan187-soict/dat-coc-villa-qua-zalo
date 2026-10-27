import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { TrustReport } from "@villasync/api-contract";
import { TrustReportView } from "./trust_report_view";

afterEach(cleanup);

const bank = { bin: "970436", bankName: "Vietcombank", bankFullName: "Ngân hàng TMCP Ngoại Thương Việt Nam", accountNo: "0011001234567", accountName: "NGUYEN VAN CHU", verifiedAt: "2026-10-26T17:30:00Z" };
const base: TrustReport = { status: "valid", kind: "badge", propertyName: "Villa Sương Sóc Sơn", hostName: "Chủ nhà Sương", checkedAt: "2026-10-27T03:00:00Z", banks: [bank], hold: null };

describe("TrustReportView", () => {
  it("badge hợp lệ: tên villa, chủ nhà, STK đầy đủ + ngân hàng + chủ TK", () => {
    render(<TrustReportView check={{ kind: "report", report: base }} />);
    expect(screen.getByRole("heading", { name: /Đã xác minh/ })).toBeTruthy();
    expect(screen.getByText("Villa Sương Sóc Sơn")).toBeTruthy();
    expect(screen.getByText(/Chủ nhà Sương/)).toBeTruthy();
    expect(screen.getByText("0011001234567")).toBeTruthy();
    expect(screen.getByText("Vietcombank")).toBeTruthy();
    expect(screen.getByText("NGUYEN VAN CHU")).toBeTruthy();
    expect(screen.getByText(/27\/10\/2026 00:30/)).toBeTruthy();
    expect(screen.getByText(/chỉ chuyển cọc vào/i)).toBeTruthy();
  });

  it("phiếu cọc hợp lệ: nội dung CK, số tiền VND, hạn chuyển giờ VN", () => {
    const report: TrustReport = { ...base, kind: "hold", hold: { paymentRef: "VS1ZQJRNKM", amount: 1350000, payBefore: "2026-10-27T09:16:00Z" } };
    render(<TrustReportView check={{ kind: "report", report }} />);
    expect(screen.getByText("VS1ZQJRNKM")).toBeTruthy();
    expect(screen.getByText(/1\.350\.000\s₫/)).toBeTruthy();
    expect(screen.getByText(/16:16/)).toBeTruthy();
  });

  it("bị thu hồi: cảnh báo không chuyển tiền, không hiện STK", () => {
    render(<TrustReportView check={{ kind: "report", report: { ...base, status: "revoked", banks: [] } }} />);
    expect(screen.getByRole("heading", { name: /thu hồi/ })).toBeTruthy();
    expect(screen.getByText(/không chuyển tiền/i)).toBeTruthy();
    expect(screen.queryByText("0011001234567")).toBeNull();
  });

  it("phiếu hết hạn: báo hết hạn, không hiện STK hay số tiền", () => {
    render(<TrustReportView check={{ kind: "report", report: { ...base, kind: "hold", status: "expired", banks: [] } }} />);
    expect(screen.getByRole("heading", { name: /hết hạn/ })).toBeTruthy();
    expect(screen.queryByText(/₫/)).toBeNull();
  });

  it.each([
    [{ kind: "not_found" } as const, /không hợp lệ/],
    [{ kind: "rate_limited" } as const, /quá nhiều/],
    [{ kind: "unavailable" } as const, /tạm thời/],
  ])("%o -> thông báo riêng, không có dữ liệu", (check, msg) => {
    render(<TrustReportView check={check} />);
    expect(screen.getByRole("heading", { name: msg })).toBeTruthy();
    expect(screen.queryByText(/Đã xác minh/)).toBeNull();
  });
});
