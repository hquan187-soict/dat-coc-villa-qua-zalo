import { StrictMode } from "react";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { FetchFn } from "@villasync/api-contract";
import { AuthProvider } from "./auth_context";
import { LogoutButton } from "./logout_button";
import { RequireHost } from "./require_host";
import { AdminHeader } from "../shared/admin_header";

afterEach(cleanup);

const SESSION = { kind: "session", token: "jwt-from-refresh", expiresAt: "2026-10-28T10:15:00Z", serverTime: "2026-10-28T10:00:00Z", hostId: 7, role: "host" };
const json = (status: number, body: unknown) => new Response(body === null ? null : JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

function server(logoutStatus: () => number) {
  return vi.fn<FetchFn>(async (url) => {
    if (url.endsWith("/auth/session/refresh")) return json(200, SESSION);
    if (url.endsWith("/api/me")) return json(200, { sub: "7770001", hostId: 7, role: "host" });
    if (url.endsWith("/auth/session/logout")) {
      const status = logoutStatus();
      return status === 204 ? new Response(null, { status }) : json(status, { error: "internal" });
    }
    throw new Error(`unexpected ${url}`);
  });
}

function mount(fetchFn: FetchFn) {
  render(<AuthProvider fetchFn={fetchFn}><LogoutButton /><RequireHost>{() => <p>Trang quản trị</p>}</RequireHost></AuthProvider>);
}

const logoutCalls = (f: ReturnType<typeof server>) => f.mock.calls.filter(([u]) => u.endsWith("/auth/session/logout")).length;

describe("LogoutButton", () => {
  it("chưa đăng nhập -> không hiện nút", async () => {
    const fetchFn = vi.fn<FetchFn>(async () => json(401, { error: "no_session" }));
    mount(fetchFn);
    await screen.findByRole("link", { name: /Zalo/ });
    expect(screen.queryByRole("button", { name: "Đăng xuất" })).toBeNull();
  });

  it("bấm Đăng xuất -> thu hồi phiên trên máy chủ rồi về màn đăng nhập, nút biến mất", async () => {
    const f = server(() => 204);
    mount(f);
    await screen.findByText("Trang quản trị");
    fireEvent.click(screen.getByRole("button", { name: "Đăng xuất" }));
    expect(await screen.findByRole("link", { name: /Zalo/ })).toBeTruthy();
    expect(logoutCalls(f)).toBe(1);
    expect(screen.queryByRole("button", { name: "Đăng xuất" })).toBeNull();
    expect(screen.queryByText("Trang quản trị")).toBeNull();
  });

  it("máy chủ không thu hồi được -> vẫn xóa phiên trên trình duyệt, nói rõ cookie chưa hủy, không kẹt nút", async () => {
    const f = server(() => 500);
    mount(f);
    await screen.findByText("Trang quản trị");
    fireEvent.click(screen.getByRole("button", { name: "Đăng xuất" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/máy chủ chưa xác nhận hủy phiên/);
    expect(screen.queryByText("Trang quản trị")).toBeNull();
    expect(screen.queryByRole("button", { name: "Đăng xuất" })).toBeNull();
    expect(logoutCalls(f)).toBe(1);
  });

  it("lỗi thu hồi trên AdminHeader thực tế -> thanh nav bỏ nút Đăng xuất & cảnh báo máy chủ chưa hủy phiên", async () => {
    const f = server(() => 500);
    render(<AuthProvider fetchFn={f}><AdminHeader /><RequireHost>{() => <p>Trang quản trị</p>}</RequireHost></AuthProvider>);
    await screen.findByText("Trang quản trị");
    fireEvent.click(screen.getByRole("button", { name: "Đăng xuất" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/máy chủ chưa xác nhận hủy phiên/);
    expect(screen.queryByRole("button", { name: "Đăng xuất" })).toBeNull();
  });
});

describe("AuthProvider trong StrictMode (chế độ dev của React)", () => {
  it("vẫn khôi phục phiên từ cookie và chỉ gọi refresh MỘT lần (token xoay vòng, dùng một lần)", async () => {
    const f = server(() => 204);
    render(<StrictMode><AuthProvider fetchFn={f}><RequireHost>{() => <p>Trang quản trị</p>}</RequireHost></AuthProvider></StrictMode>);
    expect(await screen.findByText("Trang quản trị")).toBeTruthy();
    expect(f.mock.calls.filter(([u]) => u.endsWith("/auth/session/refresh"))).toHaveLength(1);
  });
});
