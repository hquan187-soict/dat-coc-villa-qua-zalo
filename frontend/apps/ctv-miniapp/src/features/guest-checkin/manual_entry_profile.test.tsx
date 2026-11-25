import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { GuestCheckinScreen } from "./guest_checkin_screen";
import { checkinServer, sampleArrival } from "./guest_checkin_test_server";
import { ManualEntryForm } from "./manual_entry_form";

// Dữ liệu tổng hợp, không phải người thật.
const ID = "001099012345";
const NAME = "Nguyễn Văn A";
const ADDRESS = "12 Hàng Bài, Hoàn Kiếm, Hà Nội";

afterEach(cleanup);

function type(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

function mountForm() {
  const onSubmit = vi.fn();
  render(<ManualEntryForm onSubmit={onSubmit} />);
  type("Số CCCD", ID);
  type("Họ tên", NAME);
  return onSubmit;
}

function fillProfile() {
  type("Ngày sinh", "01011999");
  type("Địa chỉ thường trú", ADDRESS);
  type("Ngày cấp", "01012021");
}

describe("ManualEntryForm: 4 mục báo cáo lưu trú (ASM cột 3, 4, 8, 10)", () => {
  it("chỉ CCCD + tên -> payload 2 trường, dù giới tính đã được gợi ý từ số CCCD", () => {
    const onSubmit = mountForm();
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    expect(onSubmit).toHaveBeenCalledWith({ idNumber: ID, fullName: NAME });
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("điền đủ -> payload 6 trường, ngày ở dạng DDMMYYYY", () => {
    const onSubmit = mountForm();
    fillProfile();
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    expect(onSubmit).toHaveBeenCalledWith({
      idNumber: ID,
      fullName: NAME,
      dateOfBirth: "01011999",
      gender: "Nam",
      permanentAddress: ADDRESS,
      issueDate: "01012021",
    });
  });

  it("ô ngày tự chèn dấu / khi gõ số", () => {
    mountForm();
    type("Ngày sinh", "15082005");
    expect((screen.getByLabelText("Ngày sinh") as HTMLInputElement).value).toBe("15/08/2005");
    type("Ngày cấp", "0101");
    expect((screen.getByLabelText("Ngày cấp") as HTMLInputElement).value).toBe("01/01");
  });

  it("giới tính gợi ý theo số CCCD; chọn trái số CCCD bị từ chối ngay tại form", () => {
    const onSubmit = mountForm();
    expect(screen.getByRole("button", { name: "Nam" }).getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByRole("button", { name: "Nữ" }).getAttribute("aria-pressed")).toBe("false");
    fireEvent.click(screen.getByRole("button", { name: "Nữ" }));
    expect(screen.getByRole("button", { name: "Nữ" }).getAttribute("aria-pressed")).toBe("true");
    fillProfile();
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    expect(onSubmit).not.toHaveBeenCalled();
    expect(screen.getByRole("alert").textContent).toMatch(/giới tính/i);
  });

  it("chưa đủ 12 số CCCD -> chưa gợi ý giới tính nào", () => {
    render(<ManualEntryForm onSubmit={vi.fn()} />);
    type("Số CCCD", "00109");
    expect(screen.getByRole("button", { name: "Nam" }).getAttribute("aria-pressed")).toBe("false");
    expect(screen.getByRole("button", { name: "Nữ" }).getAttribute("aria-pressed")).toBe("false");
  });

  it("điền dở (thiếu ngày cấp) -> báo ngay tại form, không gửi", () => {
    const onSubmit = mountForm();
    type("Ngày sinh", "01011999");
    type("Địa chỉ thường trú", ADDRESS);
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    expect(screen.getByRole("alert").textContent).toMatch(/đủ cả 4 mục/);
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it.each([
    ["ngày sinh không có thật", () => type("Ngày sinh", "31021999"), /Ngày sinh không hợp lệ/],
    ["năm sinh lệch số CCCD", () => type("Ngày sinh", "01011998"), /không khớp số CCCD/],
    ["ngày cấp trước ngày sinh", () => type("Ngày cấp", "01011990"), /Ngày cấp không hợp lệ/],
  ])("%s -> báo lỗi cụ thể, không gửi", (_name, breakIt, message) => {
    const onSubmit = mountForm();
    fillProfile();
    breakIt();
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    expect(screen.getByRole("alert").textContent).toMatch(message);
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("sửa xong lỗi -> gửi được, thông báo lỗi biến mất", () => {
    const onSubmit = mountForm();
    fillProfile();
    type("Ngày sinh", "31021999");
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    expect(screen.getByRole("alert")).toBeTruthy();
    type("Ngày sinh", "01011999");
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    expect(onSubmit).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("CCCD sai -> báo tại form, không gửi, không lặp lại số CCCD", () => {
    render(<ManualEntryForm onSubmit={vi.fn()} />);
    type("Số CCCD", "097099012345");
    type("Họ tên", NAME);
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    const alert = screen.getByRole("alert").textContent ?? "";
    expect(alert).toMatch(/Số CCCD không hợp lệ/);
    expect(alert).not.toContain("097099012345");
  });
});

describe("GuestCheckinScreen: nhập tay đủ hồ sơ", () => {
  it("gửi 6 field text lên API; màn xác nhận vẫn chỉ hiện tên + 4 số cuối", async () => {
    const server = checkinServer([sampleArrival]);
    render(<GuestCheckinScreen api={server.api} scan={() => Promise.resolve("")} haptic={vi.fn()} today={() => "2026-11-05"} />);
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
    fireEvent.click(screen.getByRole("button", { name: "Nhập tay" }));
    type("Số CCCD", ID);
    type("Họ tên", NAME);
    fillProfile();
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    const confirm = await screen.findByRole("button", { name: "Xác nhận check-in" });
    const shown = document.body.textContent ?? "";
    expect(shown).not.toContain(ID);
    expect(shown).not.toContain(ADDRESS);
    fireEvent.click(confirm);
    await waitFor(() => expect(server.checkins).toHaveLength(1));
    expect(server.checkins[0]?.body).toEqual({
      idNumber: ID,
      fullName: NAME,
      dateOfBirth: "01011999",
      gender: "Nam",
      permanentAddress: ADDRESS,
      issueDate: "01012021",
    });
  });
});
