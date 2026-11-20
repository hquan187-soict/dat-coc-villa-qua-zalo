import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { ArrivalsScreen } from "./arrivals_screen";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

// Dữ liệu tổng hợp, không phải người thật.
const TODAY = "2026-11-11";
const done = { bookingId: 2, propertyId: 7, propertyName: "Homestay Đà Lạt", rooms: [1], checkIn: TODAY, checkOut: "2026-11-12", guestName: "Trần Thị B", checkedInAt: "2026-11-11T01:30:00Z" };
const waiting = { bookingId: 1, propertyId: 7, propertyName: "Villa Hồ Tràm", rooms: [0, 2], checkIn: TODAY, checkOut: "2026-11-14", guestName: "Nguyễn Văn A", checkedInAt: null };

const bodyRows = () => screen.getAllByRole("row").slice(1).map((r) => r.textContent ?? "");

describe("ArrivalsScreen: dòng tóm tắt, thứ tự và khối xuất báo cáo", () => {
  it("đếm booking còn chờ từ chính các dòng; khách chờ xếp trước khách đã check-in", async () => {
    const f = fakeApi({ "GET /api/bookings/arrivals": () => json(200, { arrivals: [done, waiting] }) });
    render(<ArrivalsScreen api={f.api} today={TODAY} />);
    expect(await screen.findByText("Còn 1/2 booking chưa check-in.")).toBeTruthy();
    const rows = bodyRows();
    expect(rows[0]).toMatch(/Nguyễn Văn A/);
    expect(rows[0]).toMatch(/3 đêm/);
    expect(rows[1]).toMatch(/Trần Thị B/);
  });

  it("tất cả đã check-in -> nói rõ đủ", async () => {
    const f = fakeApi({ "GET /api/bookings/arrivals": () => json(200, { arrivals: [done] }) });
    render(<ArrivalsScreen api={f.api} today={TODAY} />);
    expect(await screen.findByText("1/1 booking đã check-in.")).toBeTruthy();
  });

  it("khối xuất báo cáo điền sẵn hôm nay nên Tải Excel bấm được ngay", async () => {
    const f = fakeApi({ "GET /api/bookings/arrivals": () => json(200, { arrivals: [waiting] }) });
    render(<ArrivalsScreen api={f.api} today={TODAY} />);
    await screen.findByText(/booking chưa check-in/);
    const dmy = TODAY.split("-").reverse().join("/");
    expect((screen.getByLabelText("Từ ngày") as HTMLInputElement).value).toBe(dmy);
    expect((screen.getByLabelText("Đến ngày") as HTMLInputElement).value).toBe(dmy);
    expect((screen.getByRole("button", { name: "Tải Excel" }) as HTMLButtonElement).disabled).toBe(false);
  });

  it("tải lỗi -> báo lỗi kèm Thử lại; bấm thì tải lại", async () => {
    let attempt = 0;
    const f = fakeApi({
      "GET /api/bookings/arrivals": () => {
        attempt += 1;
        return attempt === 1 ? json(500, { error: "internal" }) : json(200, { arrivals: [waiting] });
      },
    });
    render(<ArrivalsScreen api={f.api} today={TODAY} />);
    expect((await screen.findByRole("alert")).textContent).toMatch(/Không tải được danh sách khách đến/);
    fireEvent.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(await screen.findByRole("button", { name: "Check-in" })).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("đổi ngày khi form đang mở -> form đóng lại", async () => {
    const f = fakeApi({ "GET /api/bookings/arrivals": () => json(200, { arrivals: [waiting] }) });
    render(<ArrivalsScreen api={f.api} today={TODAY} />);
    fireEvent.click(await screen.findByRole("button", { name: "Check-in" }));
    expect(screen.getByLabelText("Số CCCD (12 số)")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Hôm qua" }));
    await screen.findByRole("button", { name: "Check-in" });
    expect(screen.queryByLabelText("Số CCCD (12 số)")).toBeNull();
  });
});
