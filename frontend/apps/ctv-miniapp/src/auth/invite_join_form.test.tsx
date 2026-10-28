import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { InviteJoinForm, type JoinOutcome } from "./invite_join_form";

afterEach(cleanup);

function fill(code: string, name: string) {
  fireEvent.change(screen.getByLabelText("Mã mời"), { target: { value: code } });
  fireEvent.change(screen.getByLabelText("Tên của bạn"), { target: { value: name } });
  fireEvent.click(screen.getByRole("button", { name: "Vào bằng mã mời" }));
}

describe("InviteJoinForm", () => {
  it("mã sai dạng -> báo lỗi, không gọi onJoin", async () => {
    const onJoin = vi.fn(async (): Promise<JoinOutcome> => "ok");
    render(<InviteJoinForm onJoin={onJoin} />);
    fill("VI-123", "Lan");
    expect((await screen.findByRole("alert")).textContent).toMatch(/VI-XXXXX-XXXXX/);
    expect(onJoin).not.toHaveBeenCalled();
  });

  it("tên rỗng -> báo lỗi, không gọi onJoin", async () => {
    const onJoin = vi.fn(async (): Promise<JoinOutcome> => "ok");
    render(<InviteJoinForm onJoin={onJoin} />);
    fill("VI-ABCDE-12345", "   ");
    expect((await screen.findByRole("alert")).textContent).toMatch(/tên/i);
    expect(onJoin).not.toHaveBeenCalled();
  });

  it("invite_invalid -> nhờ chủ nhà tạo mã mới; giữ form để thử lại", async () => {
    const onJoin = vi.fn(async (): Promise<JoinOutcome> => "invite_invalid");
    render(<InviteJoinForm onJoin={onJoin} />);
    fill(" vi-abcde-12345 ", " Lan ");
    expect((await screen.findByRole("alert")).textContent).toMatch(/hết hạn|đã dùng/);
    expect(onJoin).toHaveBeenCalledWith(" vi-abcde-12345 ", " Lan ");
    expect(screen.getByRole("button", { name: "Vào bằng mã mời" })).toBeTruthy();
  });

  it("đang gửi -> bấm lần 2 bị bỏ qua", async () => {
    let release: (o: JoinOutcome) => void = () => undefined;
    const onJoin = vi.fn(() => new Promise<JoinOutcome>((r) => { release = r; }));
    render(<InviteJoinForm onJoin={onJoin} />);
    fill("VI-ABCDE-12345", "Lan");
    fireEvent.click(screen.getByRole("button", { name: "Vào bằng mã mời" }));
    release("retry_later");
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/kết nối/));
    expect(onJoin).toHaveBeenCalledTimes(1);
  });
});
