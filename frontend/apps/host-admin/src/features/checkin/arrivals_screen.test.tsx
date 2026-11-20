import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { ArrivalsScreen } from "./arrivals_screen";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

const TODAY = "2026-11-11";
const VALID_CCCD = "001099012345";

const waiting = { bookingId: 1, propertyId: 7, propertyName: "Villa Hồ Tràm", rooms: [0, 2], checkIn: TODAY, checkOut: "2026-11-13", guestName: "Nguyễn Văn A", checkedInAt: null };
const done = { bookingId: 2, propertyId: 7, propertyName: "Homestay Đà Lạt", rooms: [1], checkIn: TODAY, checkOut: "2026-11-12", guestName: "Trần Thị B", checkedInAt: "2026-11-11T01:30:00Z" };
const tomorrow = { bookingId: 3, propertyId: 7, propertyName: "Villa Mai", rooms: [0], checkIn: "2026-11-12", checkOut: "2026-11-14", guestName: "Lê Văn C", checkedInAt: null };

function routes(state: { today: unknown[] }) {
  return {
    "GET /api/bookings/arrivals": (_init: RequestInit, url: string) =>
      url.includes("date=2026-11-12") ? json(200, { arrivals: [tomorrow] }) : json(200, { arrivals: state.today }),
    "POST /api/bookings/1/checkin": () => {
      state.today = state.today.map((a) => ((a as { bookingId: number }).bookingId === 1 ? { ...waiting, checkedInAt: "2026-11-11T02:00:00Z" } : a));
      return json(204, null);
    },
  };
}

describe("ArrivalsScreen", () => {
  it("liệt kê khách đến hôm nay: chờ -> nút Check-in, đã xong -> hiện giờ VN", async () => {
    const f = fakeApi(routes({ today: [waiting, done] }));
    render(<ArrivalsScreen api={f.api} today={TODAY} />);
    const r1 = await screen.findByRole("row", { name: /Nguyễn Văn A/ });
    expect(within(r1).getByText("1, 3")).toBeTruthy(); // rooms 0,2 -> hiển thị 1,3
    expect(within(r1).getByRole("button", { name: "Check-in" })).toBeTruthy();
    const r2 = screen.getByRole("row", { name: /Trần Thị B/ });
    expect(within(r2).getByText(/Đã check-in/)).toBeTruthy();
    expect(within(r2).queryByRole("button", { name: "Check-in" })).toBeNull();
  });

  it("đổi tab Ngày mai -> gọi API kèm date, hiện khách ngày mai", async () => {
    const f = fakeApi(routes({ today: [waiting] }));
    render(<ArrivalsScreen api={f.api} today={TODAY} />);
    await screen.findByRole("row", { name: /Nguyễn Văn A/ });
    fireEvent.click(screen.getByRole("button", { name: "Ngày mai" }));
    expect(await screen.findByRole("row", { name: /Lê Văn C/ })).toBeTruthy();
    const dateCalls = f.calls("GET /api/bookings/arrivals");
    expect(dateCalls.some(([u]) => String(u).includes("date=2026-11-12"))).toBe(true);
  });

  it("check-in hợp lệ: form -> POST 204 -> tải lại -> trạng thái đổi sang đã check-in", async () => {
    const f = fakeApi(routes({ today: [waiting] }));
    render(<ArrivalsScreen api={f.api} today={TODAY} />);
    const row = await screen.findByRole("row", { name: /Nguyễn Văn A/ });
    fireEvent.click(within(row).getByRole("button", { name: "Check-in" }));
    fireEvent.change(screen.getByLabelText("Số CCCD (12 số)"), { target: { value: VALID_CCCD } });
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận check-in" }));
    await waitFor(() => expect(within(screen.getByRole("row", { name: /Nguyễn Văn A/ })).getByText(/Đã check-in/)).toBeTruthy());
    expect(f.calls("POST /api/bookings/1/checkin")).toHaveLength(1);
  });

  it("CCCD sai -> báo lỗi cục bộ, không gửi request", async () => {
    const f = fakeApi(routes({ today: [waiting] }));
    render(<ArrivalsScreen api={f.api} today={TODAY} />);
    const row = await screen.findByRole("row", { name: /Nguyễn Văn A/ });
    fireEvent.click(within(row).getByRole("button", { name: "Check-in" }));
    fireEvent.change(screen.getByLabelText("Số CCCD (12 số)"), { target: { value: "123" } });
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận check-in" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/12 số/);
    expect(f.calls("POST /api/bookings/1/checkin")).toHaveLength(0);
  });
});
