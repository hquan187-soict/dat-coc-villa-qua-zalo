import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AdminNav } from "./admin_nav";

const path = vi.hoisted(() => ({ current: "/" }));
vi.mock("next/navigation", () => ({ usePathname: () => path.current }));

afterEach(cleanup);

const currentLabels = () => screen.getAllByRole("link").filter((a) => a.getAttribute("aria-current") === "page").map((a) => a.textContent);

describe("AdminNav", () => {
  it("nêu tên sản phẩm, 3 mục chính và nhóm Thiết lập gồm 4 mục", () => {
    path.current = "/";
    render(<AdminNav />);
    expect(screen.getByRole("link", { name: "VillaSync" })).toBeTruthy();
    for (const label of ["Lịch", "Khách đến", "Báo cáo cọc"]) {
      expect(screen.getByRole("link", { name: label })).toBeTruthy();
    }
    fireEvent.click(screen.getByRole("button", { name: /Thiết lập/ }));
    for (const label of ["Căn hộ", "CTV", "Tài khoản nhận tiền", "TrustStay"]) {
      expect(screen.getByRole("link", { name: label })).toBeTruthy();
    }
  });

  it.each([
    ["/", "Lịch"],
    ["/arrivals", "Khách đến"],
    ["/reports/deposits", "Báo cáo cọc"],
  ])("ở %s -> chỉ mục chính %s mang aria-current", (pathname, label) => {
    path.current = pathname;
    render(<AdminNav />);
    expect(currentLabels()).toEqual([label]);
  });

  it("ở /properties/3/pricing -> mở Thiết lập thấy Căn hộ mang aria-current", () => {
    path.current = "/properties/3/pricing";
    render(<AdminNav />);
    fireEvent.click(screen.getByRole("button", { name: /Thiết lập/ }));
    expect(screen.getByRole("link", { name: "Căn hộ" }).getAttribute("aria-current")).toBe("page");
  });

  it("nút Menu mở/đóng danh sách và bấm một mục thì đóng lại", () => {
    path.current = "/";
    render(<AdminNav />);
    const menu = screen.getByRole("button", { name: /Menu/ });
    expect(menu.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(menu);
    expect(menu.getAttribute("aria-expanded")).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: /Thiết lập/ }));
    fireEvent.click(screen.getByRole("link", { name: "CTV" }));
    expect(menu.getAttribute("aria-expanded")).toBe("false");
  });
});
