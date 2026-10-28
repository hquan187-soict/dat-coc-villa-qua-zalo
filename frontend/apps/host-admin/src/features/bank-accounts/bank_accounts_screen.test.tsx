import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { BankAccountsScreen } from "./bank_accounts_screen";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

const base = { bankBin: "970436", accountName: "NGUYEN VAN CHU", verifyExpiresAt: null, createdAt: "2026-10-01T00:00:00Z" };
const pending = { ...base, id: 1, accountNo: "0011001234567", status: "pending", verifiedAt: null };
const verified = { ...base, id: 2, accountNo: "0022002222222", status: "verified", verifiedAt: "2026-10-20T17:30:00Z" };
const revoked = { ...base, id: 3, accountNo: "0033003333333", status: "revoked", verifiedAt: null };

function routes(state: { accounts: unknown[] }) {
  return {
    "GET /api/bank-accounts": () => json(200, { accounts: state.accounts }),
    "POST /api/bank-accounts": (init: RequestInit) => {
      const b = JSON.parse(String(init.body)) as { accountNo: string };
      if (b.accountNo === "0011001234567") return json(409, { error: "already_exists" });
      const added = { ...base, id: 9, accountNo: b.accountNo, status: "pending", verifiedAt: null };
      state.accounts = [added, ...state.accounts];
      return json(201, added);
    },
    "POST /api/bank-accounts/1/verify-code": () =>
      json(201, { code: "VFABCD1234", amount: 2000, expiresAt: "2026-10-28T03:00:00Z", qr: "00020101021238570010A000000727012700069704360113001100123456702" }),
    "DELETE /api/bank-accounts/2": () => {
      state.accounts = state.accounts.map((a) => ((a as { id: number }).id === 2 ? { ...verified, status: "revoked" } : a));
      return json(204, null);
    },
  };
}

function addForm(bin: string, acct: string, name: string) {
  fireEvent.change(screen.getByLabelText("Mã BIN ngân hàng"), { target: { value: bin } });
  fireEvent.change(screen.getByLabelText("Số tài khoản"), { target: { value: acct } });
  fireEvent.change(screen.getByLabelText("Tên chủ tài khoản"), { target: { value: name } });
  fireEvent.click(screen.getByRole("button", { name: "Thêm tài khoản" }));
}

describe("BankAccountsScreen", () => {
  it("liệt kê STK với trạng thái tiếng Việt, giờ VN; nút theo trạng thái", async () => {
    const f = fakeApi(routes({ accounts: [pending, verified, revoked] }));
    render(<BankAccountsScreen api={f.api} />);
    const p = await screen.findByRole("row", { name: /0011001234567/ });
    expect(within(p).getByText("Chờ xác minh")).toBeTruthy();
    expect(within(p).getByRole("button", { name: "Xác minh" })).toBeTruthy();
    const v = screen.getByRole("row", { name: /0022002222222/ });
    expect(within(v).getByText(/Đã xác minh/)).toBeTruthy();
    expect(within(v).getByText(/21\/10\/2026 00:30/)).toBeTruthy();
    expect(within(v).queryByRole("button", { name: "Xác minh" })).toBeNull();
    expect(within(screen.getByRole("row", { name: /0033003333333/ })).queryByRole("button")).toBeNull();
  });

  it("thêm STK: kiểm cục bộ trước khi gửi, rồi tải lại danh sách", async () => {
    const f = fakeApi(routes({ accounts: [] }));
    render(<BankAccountsScreen api={f.api} />);
    await screen.findByText(/Chưa có tài khoản/);
    addForm("97043", "123", "A");
    expect((await screen.findByRole("alert")).textContent).toMatch(/BIN/);
    expect(f.calls("POST /api/bank-accounts")).toHaveLength(0);
    addForm("970436", "0044004444444", "NGUYEN VAN CHU");
    expect(await screen.findByRole("row", { name: /0044004444444/ })).toBeTruthy();
    expect(f.calls("GET /api/bank-accounts")).toHaveLength(2);
  });

  it("STK đã có -> báo trùng", async () => {
    const f = fakeApi(routes({ accounts: [pending] }));
    render(<BankAccountsScreen api={f.api} />);
    await screen.findByRole("row", { name: /0011001234567/ });
    addForm("970436", "0011001234567", "NGUYEN VAN CHU");
    expect((await screen.findByRole("alert")).textContent).toMatch(/đã có/);
  });

  it("Xác minh -> hiện mã VF, 2.000 ₫, hạn giờ VN và QR", async () => {
    const f = fakeApi(routes({ accounts: [pending] }));
    render(<BankAccountsScreen api={f.api} />);
    fireEvent.click(await screen.findByRole("button", { name: "Xác minh" }));
    expect(await screen.findByText("VFABCD1234")).toBeTruthy();
    expect(screen.getByText(/2\.000\s₫/)).toBeTruthy();
    expect(screen.getByText(/28\/10\/2026 10:00/)).toBeTruthy();
    expect(await screen.findByRole("img", { name: /QR xác minh/ })).toBeTruthy();
  });

  it("Thu hồi 2 bước -> DELETE rồi tải lại", async () => {
    const f = fakeApi(routes({ accounts: [verified] }));
    render(<BankAccountsScreen api={f.api} />);
    const row = await screen.findByRole("row", { name: /0022002222222/ });
    fireEvent.click(within(row).getByRole("button", { name: "Thu hồi" }));
    expect(f.calls("DELETE /api/bank-accounts/2")).toHaveLength(0);
    fireEvent.click(within(row).getByRole("button", { name: "Xác nhận thu hồi 0022002222222" }));
    await waitFor(() => expect(within(screen.getByRole("row", { name: /0022002222222/ })).getByText("Đã thu hồi")).toBeTruthy());
    expect(f.calls("DELETE /api/bank-accounts/2")).toHaveLength(1);
  });
});
