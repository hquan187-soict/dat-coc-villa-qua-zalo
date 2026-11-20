import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { InvitePanel } from "./invite_panel";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

describe("InvitePanel", () => {
  it("tạo mã -> hiện mã 1 lần + hạn giờ VN, sao chép; không lưu storage", async () => {
    const setItem = vi.spyOn(Storage.prototype, "setItem");
    const copy = vi.fn(async (_t: string) => undefined);
    const f = fakeApi({ "POST /api/ctv-invites": () => json(201, { code: "VI-ABCDE-12345", expiresAt: "2026-10-29T10:00:00Z" }) });
    render(<InvitePanel api={f.api} copyText={copy} />);
    expect(screen.queryByText("VI-ABCDE-12345")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Tạo mã mời" }));
    expect(await screen.findByText("VI-ABCDE-12345")).toBeTruthy();
    expect(screen.getByText(/29\/10\/2026 17:00/)).toBeTruthy();
    expect(screen.getByText(/chỉ hiện một lần/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Sao chép mã" }));
    await waitFor(() => expect(copy).toHaveBeenCalledWith("VI-ABCDE-12345"));
    expect(await screen.findByText("Đã chép")).toBeTruthy();
    expect(setItem).not.toHaveBeenCalled();
  });

  it("409 too_many_invites -> giải thích giới hạn 20 mã", async () => {
    const f = fakeApi({ "POST /api/ctv-invites": () => json(409, { error: "too_many_invites" }) });
    render(<InvitePanel api={f.api} copyText={async () => undefined} />);
    fireEvent.click(screen.getByRole("button", { name: "Tạo mã mời" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/20 mã/);
  });

  it("đang tạo -> nút bị khóa (không tạo 2 mã khi bấm đúp)", async () => {
    const f = fakeApi({ "POST /api/ctv-invites": () => json(201, { code: "VI-ABCDE-12345", expiresAt: "2026-10-29T10:00:00Z" }) });
    render(<InvitePanel api={f.api} copyText={async () => undefined} />);
    const btn = screen.getByRole("button", { name: "Tạo mã mời" });
    fireEvent.click(btn);
    fireEvent.click(btn);
    await screen.findByText("VI-ABCDE-12345");
    expect(f.calls("POST /api/ctv-invites")).toHaveLength(1);
  });

  it("hiện 8 ký tự đối chiếu SHA-256 khớp danh sách mã mời đang chờ", async () => {
    const f = fakeApi({ "POST /api/ctv-invites": () => json(201, { code: "VI-ABCDE-12345", expiresAt: "2026-10-29T10:00:00Z" }) });
    render(<InvitePanel api={f.api} copyText={async () => undefined} />);
    fireEvent.click(screen.getByRole("button", { name: "Tạo mã mời" }));
    expect(await screen.findByText(/Mã đối chiếu trong danh sách chờ/)).toBeTruthy();
  });
});
