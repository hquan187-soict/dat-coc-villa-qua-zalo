import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { GuestCheckinScreen } from "./guest_checkin_screen";
import { checkinServer, sampleArrival } from "./guest_checkin_test_server";

// Dữ liệu tổng hợp, không phải người thật.
const QR = "001099012345||Nguyễn Văn A|01011999|Nam|Hà Nội|01012021";
const done = { ...sampleArrival, bookingId: sampleArrival.bookingId + 1, guestName: "Trần Thị B", checkedInAt: "2026-11-05T07:00:00Z" };

afterEach(cleanup);

function mount(server = checkinServer([done, sampleArrival])) {
  render(<GuestCheckinScreen api={server.api} scan={() => Promise.resolve(QR)} haptic={vi.fn()} today={() => "2026-11-05"} />);
  return server;
}

describe("GuestCheckinScreen: các dòng khách đến (lỗi thấy trên máy thật 2026-11-12)", () => {
  it("khách còn chờ xếp trước khách đã check-in", async () => {
    mount();
    const rows = await screen.findAllByRole("button", { name: /Villa Sương/ });
    expect(rows[0]?.textContent).toContain(sampleArrival.guestName);
    expect(rows[1]?.textContent).toContain("Trần Thị B");
  });

  it("khách đã check-in: dòng không bấm được, không mời quét hay nhập tay lần nữa", async () => {
    mount(checkinServer([done]));
    const row = await screen.findByRole("button", { name: /Trần Thị B/ });
    expect((row as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(row);
    expect(screen.queryByRole("button", { name: "Quét CCCD" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Nhập tay" })).toBeNull();
  });

  it("mỗi dòng nêu tên khách, căn và phòng thành các phần riêng (xuống dòng được)", async () => {
    mount(checkinServer([sampleArrival]));
    const row = await screen.findByRole("button", { name: /Villa Sương/ });
    expect(row.querySelector(".ctv-arrival-name")?.textContent).toBe(sampleArrival.guestName);
    expect(row.querySelector(".ctv-arrival-meta")?.textContent).toMatch(/Villa Sương · phòng \d/);
  });

  it("check-in xong: thông báo nêu tên KHÁCH, không chỉ tên căn", async () => {
    mount(checkinServer([sampleArrival]));
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
    fireEvent.click(screen.getByRole("button", { name: "Quét CCCD" }));
    fireEvent.click(await screen.findByRole("button", { name: "Xác nhận check-in" }));
    expect((await screen.findByRole("status")).textContent).toBe("Đã check-in Nguyễn Văn A tại Villa Sương.");
  });
});
