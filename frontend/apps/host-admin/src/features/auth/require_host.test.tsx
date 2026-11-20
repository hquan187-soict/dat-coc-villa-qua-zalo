import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { FetchFn } from "@villasync/api-contract";
import { AuthProvider } from "./auth_context";
import { RequireHost } from "./require_host";

afterEach(cleanup);

async function loginAs(status: number, body: unknown) {
  const fetchFn = vi.fn<FetchFn>(async () => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } }));
  render(
    <AuthProvider fetchFn={fetchFn}>
      <RequireHost>{() => <p>Trang quản trị</p>}</RequireHost>
    </AuthProvider>,
  );
  fireEvent.change(await screen.findByLabelText("Dev token"), { target: { value: "a.b.c" } });
  fireEvent.click(screen.getByRole("button", { name: "Đăng nhập" }));
  return fetchFn;
}

describe("RequireHost", () => {
  it("đang kiểm tra phiên -> hiện khung tải, chưa gắn LoginForm ẩn", () => {
    const fetchFn = vi.fn<FetchFn>(() => new Promise(() => undefined));
    render(<AuthProvider fetchFn={fetchFn}><RequireHost>{() => <p>Trang quản trị</p>}</RequireHost></AuthProvider>);
    expect(screen.queryByLabelText("Dev token")).toBeNull();
  });

  it("token Host -> vào trang", async () => {
    await loginAs(200, { sub: "host_1", hostId: 1, role: "host" });
    expect(await screen.findByText("Trang quản trị")).toBeTruthy();
  });

  it("token CTV -> trang 403, không render nội dung admin", async () => {
    await loginAs(200, { sub: "ctv_1", hostId: 1, role: "ctv" });
    expect((await screen.findByRole("heading", { name: /403/ })).textContent).toMatch(/403/);
    expect(screen.queryByText("Trang quản trị")).toBeNull();
  });

  it("401 -> ở lại đăng nhập + báo lỗi; token không nằm trong storage", async () => {
    const setItem = vi.spyOn(Storage.prototype, "setItem");
    await loginAs(401, { error: "invalid_token" });
    expect((await screen.findByRole("alert")).textContent).toMatch(/hết hạn|không hợp lệ/);
    expect(setItem).not.toHaveBeenCalled();
  });
});
