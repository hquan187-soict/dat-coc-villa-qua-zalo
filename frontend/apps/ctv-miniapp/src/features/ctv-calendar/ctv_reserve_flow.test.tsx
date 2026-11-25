import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CtvCalendarPage } from "./ctv_calendar_page";
import { createServerClock } from "./server_clock";
import { T0, availability, created, fakeServer, json, property } from "./ctv_test_server";

const DATE = { Date: new Date(T0).toUTCString() };

function renderPage(server: ReturnType<typeof fakeServer>, keys = ["key-press-0001", "key-press-0002"]) {
  const newKey = vi.fn(() => keys.shift() ?? "key-exhausted-x");
  render(<CtvCalendarPage api={server.api} clock={createServerClock()} haptic={vi.fn()} newKey={newKey} today={() => "2026-11-01"} />);
  return newKey;
}

async function chooseStay() {
  fireEvent.click(await screen.findByRole("button", { name: /Villa Sóc Sơn/ }));
  fireEvent.click(await screen.findByRole("button", { name: /03\/11/ }));
  fireEvent.click(screen.getByRole("button", { name: /04\/11/ }));
  fireEvent.click(screen.getByRole("button", { name: "Phòng 3" }));
  fireEvent.change(screen.getByLabelText("Tên khách"), { target: { value: "Nguyễn Văn A" } }); // tổng hợp
}

const reserve = () => fireEvent.click(screen.getByRole("button", { name: "Giữ căn" }));

beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true, now: T0 }));
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("luồng giữ căn CTV", () => {
  it("thành công -> màn QR: số tiền VND, mã CK, đếm ngược 15:00", async () => {
    const server = fakeServer({
      "GET /api/properties": [() => json(200, { properties: [property] })],
      "GET /api/properties/11/availability": [() => json(200, availability)],
      "POST /api/holds": [() => json(201, created, DATE)],
    });
    renderPage(server);
    await chooseStay();
    reserve();
    expect(await screen.findByAltText("Mã VietQR đặt cọc")).toBeTruthy();
    expect(screen.getByText(/500\.000\s₫/)).toBeTruthy();
    expect(screen.getByText("VS7K3M9QX2")).toBeTruthy();
    expect(screen.getByRole("timer").textContent).toBe("15:00");
    const body: unknown = JSON.parse(String(server.calls.find((c) => c.route === "POST /api/holds")?.init.body));
    expect(body).toEqual({ propertyId: 11, rooms: [2], checkIn: "2026-11-03", checkOut: "2026-11-05", guestName: "Nguyễn Văn A" });
  });

  it("409 room_held -> báo lỗi, ở lại form, tải lại lịch", async () => {
    const server = fakeServer({
      "GET /api/properties": [() => json(200, { properties: [property] })],
      "GET /api/properties/11/availability": [() => json(200, availability)],
      "POST /api/holds": [() => json(409, { error: "room_held" })],
    });
    renderPage(server);
    await chooseStay();
    reserve();
    expect((await screen.findByRole("alert")).textContent).toMatch(/vừa có người giữ/);
    expect(screen.queryByAltText("Mã VietQR đặt cọc")).toBeNull();
    await waitFor(() => expect(server.count("GET /api/properties/11/availability")).toBe(2));
  });

  it("mất mạng rồi Thử lại -> gửi lại CÙNG Idempotency-Key, chỉ 1 key cho 1 lần bấm", async () => {
    const server = fakeServer({
      "GET /api/properties": [() => json(200, { properties: [property] })],
      "GET /api/properties/11/availability": [() => json(200, availability)],
      "POST /api/holds": [() => new TypeError("Failed to fetch"), () => json(201, created, DATE)],
    });
    const newKey = renderPage(server);
    await chooseStay();
    reserve();
    expect((await screen.findByRole("alert")).textContent).toMatch(/Mất kết nối/);
    fireEvent.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(await screen.findByAltText("Mã VietQR đặt cọc")).toBeTruthy();
    expect(server.header("POST /api/holds", "Idempotency-Key")).toEqual(["key-press-0001", "key-press-0001"]);
    expect(newKey).toHaveBeenCalledTimes(1);
  });

  it("bấm Giữ căn 2 lần liên tiếp -> chỉ 1 request", async () => {
    let release: (r: Response) => void = () => undefined;
    const pending = new Promise<Response>((r) => (release = r));
    const server = fakeServer({
      "GET /api/properties": [() => json(200, { properties: [property] })],
      "GET /api/properties/11/availability": [() => json(200, availability)],
      "POST /api/holds": [() => json(201, created, DATE)],
    });
    const inner = server.api.fetchFn;
    let posts = 0;
    server.api.fetchFn = async (url, init) => {
      if (init.method !== "POST") return inner(url, init);
      posts += 1;
      return pending;
    };
    renderPage(server);
    await chooseStay();
    reserve();
    reserve();
    await act(async () => release(json(201, created, DATE)));
    expect(await screen.findByAltText("Mã VietQR đặt cọc")).toBeTruthy();
    expect(posts).toBe(1);
  });

  it("nút ‹ Chọn căn đưa về danh sách villa và xoá chọn dở", async () => {
    const server = fakeServer({
      "GET /api/properties": [() => json(200, { properties: [property] })],
      "GET /api/properties/11/availability": [() => json(200, availability)],
    });
    renderPage(server);
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sóc Sơn/ }));
    fireEvent.click(await screen.findByRole("button", { name: "‹ Chọn căn" }));
    expect(await screen.findByRole("heading", { name: "Chọn căn" })).toBeTruthy();
  });

  it("chạm đêm đầu tiên -> nhắc chạm lại cho 1 đêm; chạm lại -> hiện ô Tên khách", async () => {
    const server = fakeServer({
      "GET /api/properties": [() => json(200, { properties: [property] })],
      "GET /api/properties/11/availability": [() => json(200, availability)],
    });
    renderPage(server);
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sóc Sơn/ }));
    fireEvent.click(await screen.findByRole("button", { name: /03\/11/ }));
    expect(screen.getByText(/chạm lại đêm này để giữ 1 đêm/)).toBeTruthy();
    expect(screen.queryByLabelText("Tên khách")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /03\/11/ }));
    expect(screen.getByLabelText("Tên khách")).toBeTruthy();
  });
});
