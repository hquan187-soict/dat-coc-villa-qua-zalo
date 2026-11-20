import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CheckinForm } from "./checkin_form";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

// Dữ liệu tổng hợp, không phải người thật.
const ID = "001099012345";
const NAME = "Nguyễn Văn A";
const ADDRESS = "12 Hàng Bài, Hoàn Kiếm, Hà Nội";
const ROUTE = "POST /api/bookings/1/checkin";

function mount() {
  const f = fakeApi({ [ROUTE]: () => json(204, null) });
  const onDone = vi.fn();
  render(<CheckinForm api={f.api} bookingId={1} guestName={NAME} onDone={onDone} onCancel={vi.fn()} />);
  return { ...f, onDone };
}

function type(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

function sentBody(f: ReturnType<typeof mount>): unknown {
  const call = f.calls(ROUTE)[0];
  return JSON.parse(String(call?.[1].body));
}

describe("CheckinForm: 4 mục báo cáo lưu trú (ASM cột 3, 4, 8, 10)", () => {
  it("điền đủ -> POST 6 field text, ngày ở dạng DDMMYYYY", async () => {
    const f = mount();
    type("Số CCCD (12 số)", ID);
    type("Ngày sinh", "01011999");
    type("Địa chỉ thường trú", ADDRESS);
    type("Ngày cấp", "01012021");
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận check-in" }));
    await waitFor(() => expect(f.onDone).toHaveBeenCalledTimes(1));
    expect(sentBody(f)).toEqual({
      idNumber: ID,
      fullName: NAME,
      dateOfBirth: "01011999",
      gender: "Nam",
      permanentAddress: ADDRESS,
      issueDate: "01012021",
    });
  });

  it("để trống cả 4 -> POST 2 field như trước, dù giới tính đã được gợi ý", async () => {
    const f = mount();
    type("Số CCCD (12 số)", ID);
    expect((screen.getByLabelText("Giới tính") as HTMLSelectElement).value).toBe("Nam");
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận check-in" }));
    await waitFor(() => expect(f.onDone).toHaveBeenCalledTimes(1));
    expect(sentBody(f)).toEqual({ idNumber: ID, fullName: NAME });
  });

  it("ô ngày tự chèn dấu /; giới tính chọn trái số CCCD bị từ chối ngay tại form", async () => {
    const f = mount();
    type("Số CCCD (12 số)", ID);
    type("Ngày sinh", "01011999");
    expect((screen.getByLabelText("Ngày sinh") as HTMLInputElement).value).toBe("01/01/1999");
    type("Giới tính", "Nữ");
    type("Địa chỉ thường trú", ADDRESS);
    type("Ngày cấp", "01012021");
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận check-in" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/giới tính/i);
    expect(f.onDone).not.toHaveBeenCalled();
  });

  it.each([
    ["điền dở", () => type("Ngày sinh", "01011999"), /đủ cả 4 mục/],
    ["ngày sinh không có thật", () => { type("Ngày sinh", "31021999"); type("Địa chỉ thường trú", ADDRESS); type("Ngày cấp", "01012021"); }, /Ngày sinh không hợp lệ/],
    ["năm sinh lệch số CCCD", () => { type("Ngày sinh", "01011998"); type("Địa chỉ thường trú", ADDRESS); type("Ngày cấp", "01012021"); }, /không khớp số CCCD/],
  ])("%s -> báo lỗi cụ thể, không gửi request", async (_name, fill, message) => {
    const f = mount();
    type("Số CCCD (12 số)", ID);
    fill();
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận check-in" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(message);
    expect(f.calls(ROUTE)).toHaveLength(0);
    expect(f.onDone).not.toHaveBeenCalled();
  });

  it("server từ chối hồ sơ (422 invalid_guest_profile) -> báo lỗi tiếng Việt", async () => {
    const f = fakeApi({ [ROUTE]: () => json(422, { error: "invalid_guest_profile" }) });
    render(<CheckinForm api={f.api} bookingId={1} guestName={NAME} onDone={vi.fn()} onCancel={vi.fn()} />);
    type("Số CCCD (12 số)", ID);
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận check-in" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/hồ sơ không hợp lệ/);
  });

  it("chọn lại Chưa chọn ở Giới tính -> giữ nguyên rỗng, không bật ngược", () => {
    mount();
    type("Số CCCD (12 số)", ID);
    const select = screen.getByLabelText("Giới tính") as HTMLSelectElement;
    expect(select.value).toBe("Nam");
    type("Giới tính", "");
    expect(select.value).toBe("");
  });
});
