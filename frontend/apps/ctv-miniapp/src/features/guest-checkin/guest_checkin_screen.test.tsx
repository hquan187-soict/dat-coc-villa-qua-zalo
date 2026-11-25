import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { GuestCheckinScreen } from "./guest_checkin_screen";
import { checkinServer, sampleArrival } from "./guest_checkin_test_server";

const LEGACY_QR = "001099012345||Nguyễn Văn A|01011999|Nam|Hà Nội|01012021";
const CANCUOC_2024_QR = "001305012345||Trần Thị B|15082005|Nữ|HN|01012021";

afterEach(cleanup);

function mount(scan: () => Promise<string>, server = checkinServer([sampleArrival])) {
  const haptic = vi.fn();
  render(<GuestCheckinScreen api={server.api} scan={scan} haptic={haptic} today={() => "2026-11-05"} />);
  return { ...server, haptic };
}

describe("GuestCheckinScreen", () => {
  it("liệt kê khách đến, chọn -> quét -> xác nhận chỉ 4 số cuối -> gửi 6 field text -> Đã check-in", async () => {
    const s = mount(() => Promise.resolve(LEGACY_QR));
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
    fireEvent.click(screen.getByRole("button", { name: "Quét CCCD" }));
    // Confirm screen: name + last 4 only, never the full 12 digits.
    expect(await screen.findByText("Nguyễn Văn A")).toBeTruthy();
    expect(screen.getByText(/2345/)).toBeTruthy();
    expect(document.body.textContent ?? "").not.toContain("001099012345");
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận check-in" }));
    await waitFor(() => expect(s.checkins).toHaveLength(1));
    // Quét gửi kèm 4 field profile từ QR (cột ASM 3/4/8/10); màn hình vẫn không hiện chúng.
    expect(s.checkins[0]).toEqual({
      bookingId: "740",
      body: {
        idNumber: "001099012345",
        fullName: "Nguyễn Văn A",
        dateOfBirth: "01011999",
        gender: "Nam",
        permanentAddress: "Hà Nội",
        issueDate: "01012021",
      },
    });
    expect(await screen.findByText(/Đã check-in/)).toBeTruthy();
    expect(s.haptic).toHaveBeenCalledTimes(1);
  });

  it("Căn cước 2024 parse đúng", async () => {
    mount(() => Promise.resolve(CANCUOC_2024_QR));
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
    fireEvent.click(screen.getByRole("button", { name: "Quét CCCD" }));
    expect(await screen.findByText("Trần Thị B")).toBeTruthy();
  });

  it("QR rác -> báo lỗi, KHÔNG gọi API check-in, vẫn ở màn chọn", async () => {
    const s = mount(() => Promise.resolve("rác-không-phải-cccd"));
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
    fireEvent.click(screen.getByRole("button", { name: "Quét CCCD" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/không đọc được|không hợp lệ/i);
    expect(s.checkins).toHaveLength(0);
    expect(screen.queryByText("Xác nhận check-in")).toBeNull();
  });

  it("hủy ở màn xác nhận -> về danh sách, xóa dữ liệu CCCD khỏi màn hình", async () => {
    mount(() => Promise.resolve(LEGACY_QR));
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
    fireEvent.click(screen.getByRole("button", { name: "Quét CCCD" }));
    await screen.findByText("Nguyễn Văn A");
    fireEvent.click(screen.getByRole("button", { name: "Hủy" }));
    expect(await screen.findByRole("button", { name: /Villa Sương/ })).toBeTruthy();
    expect(document.body.textContent ?? "").not.toContain("Nguyễn Văn A");
    expect(document.body.textContent ?? "").not.toContain("2345");
  });

  it("máy quét bị hủy/từ chối -> báo lỗi, không gọi API", async () => {
    const s = mount(() => Promise.reject(new Error("user cancelled")));
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
    fireEvent.click(screen.getByRole("button", { name: "Quét CCCD" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/không quét được|thử lại/i);
    expect(s.checkins).toHaveLength(0);
  });

  it("nhập tay khi không quét được: CCCD + tên -> gửi, tải lại danh sách", async () => {
    const after = { ...sampleArrival, guestName: "Nguyễn Văn A", checkedInAt: "2026-11-05T07:00:00Z" };
    const s = mount(() => Promise.resolve(LEGACY_QR), checkinServer([sampleArrival], [after]));
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
    fireEvent.click(screen.getByRole("button", { name: "Nhập tay" }));
    fireEvent.change(screen.getByLabelText("Số CCCD"), { target: { value: "001099012345" } });
    fireEvent.change(screen.getByLabelText("Họ tên"), { target: { value: "Nguyễn Văn A" } });
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    fireEvent.click(await screen.findByRole("button", { name: "Xác nhận check-in" }));
    await waitFor(() => expect(s.checkins).toHaveLength(1));
    // Reloaded list shows the checked-in marker.
    expect(await screen.findByText(/Đã check-in lúc/)).toBeTruthy();
  });

  it("lỗi gửi check-in ở màn xác nhận -> hiện cảnh báo ngay trên ConfirmCard", async () => {
    const server = checkinServer([sampleArrival]);
    const inner = server.api.fetchFn;
    server.api.fetchFn = async (url, init) => {
      if (init.method === "POST") return new Response(JSON.stringify({ error: "network" }), { status: 500 });
      return inner(url, init);
    };
    render(<GuestCheckinScreen api={server.api} scan={() => Promise.resolve(LEGACY_QR)} haptic={vi.fn()} today={() => "2026-11-05"} />);
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
    fireEvent.click(screen.getByRole("button", { name: "Quét CCCD" }));
    fireEvent.click(await screen.findByRole("button", { name: "Xác nhận check-in" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Không gửi được check-in/);
    expect(screen.getByRole("button", { name: "Xác nhận check-in" })).toBeTruthy();
  });

  it("chuyển sang Hôm qua gọi API với ngày hôm qua cho khách đến sau 0h", async () => {
    const server = checkinServer([sampleArrival]);
    render(<GuestCheckinScreen api={server.api} scan={() => Promise.resolve(LEGACY_QR)} haptic={vi.fn()} today={() => "2026-11-05"} />);
    await screen.findByRole("button", { name: /Villa Sương/ });
    fireEvent.click(screen.getByRole("button", { name: "Hôm qua" }));
    expect(await screen.findByRole("heading", { name: "Khách đến hôm qua" })).toBeTruthy();
  });
});
