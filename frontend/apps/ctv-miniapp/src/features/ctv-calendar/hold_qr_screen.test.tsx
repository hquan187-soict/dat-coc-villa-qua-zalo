import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { HoldQrScreen } from "./hold_qr_screen";
import { createServerClock } from "./server_clock";
import { T0, created, fakeServer, holdStatus, iso, json } from "./ctv_test_server";

const MIN = 60_000;
const advance = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

/** Device clock = server + skew; the hold was created at server time T0. */
function mount(server: ReturnType<typeof fakeServer>, skewMs = 0) {
  vi.useFakeTimers({ shouldAdvanceTime: false, now: T0 + skewMs });
  const clock = createServerClock();
  clock.sync(T0, Date.now(), Date.now()); // as done from the create response
  const haptic = vi.fn();
  render(<HoldQrScreen api={server.api} clock={clock} hold={created} haptic={haptic} onNewHold={vi.fn()} />);
  return haptic;
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("HoldQrScreen", () => {
  it.each([
    ["máy nhanh 5 phút", 5 * MIN],
    ["máy chậm 5 phút", -5 * MIN],
  ])("%s -> vẫn đếm 15:00 theo giờ server", (_n, skew) => {
    const server = fakeServer({ "GET /api/holds/9": [() => json(200, holdStatus(T0))] });
    mount(server, skew);
    expect(screen.getByRole("timer").textContent).toBe("15:00");
  });

  it("còn 60s -> rung 1 lần; hết 15' -> khóa QR + nút QR phần còn lại", async () => {
    // Partial deposit seen by polling: 300k of 500k, still payable before soft TTL.
    const server = fakeServer({
      "GET /api/holds/9": [() => json(200, holdStatus(Date.now(), { receivedAmount: 300000, remainingAmount: 200000 }))],
    });
    const haptic = mount(server);
    await advance(5_000);
    const remainder = screen.getByRole("button", { name: "QR phần còn lại" });
    expect(remainder.hasAttribute("disabled")).toBe(false);
    await advance(14 * MIN - 5_000);
    expect(haptic).toHaveBeenCalledTimes(1);
    await advance(MIN);
    expect(screen.getByRole("timer").textContent).toBe("00:00");
    expect(screen.getByText(/Hết giờ giữ căn/)).toBeTruthy();
    expect(screen.queryByAltText("Mã VietQR đặt cọc")).toBeNull();
    expect(screen.getByRole("button", { name: "QR phần còn lại" }).hasAttribute("disabled")).toBe(true);
    expect(haptic).toHaveBeenCalledTimes(1);
  });

  it("cọc thiếu -> QR phần còn lại gọi payment-qr, hiển thị số tiền còn thiếu", async () => {
    const remainderQr = { ...created, amount: 200000, totalAmount: undefined, qr: "0002REMAIN" };
    const server = fakeServer({
      "GET /api/holds/9": [() => json(200, holdStatus(Date.now(), { receivedAmount: 300000, remainingAmount: 200000 }))],
      "POST /api/holds/9/payment-qr": [() => json(200, remainderQr)],
    });
    mount(server);
    await advance(5_000);
    fireEvent.click(screen.getByRole("button", { name: "QR phần còn lại" }));
    await advance(0);
    expect(server.count("POST /api/holds/9/payment-qr")).toBe(1);
    expect(screen.getByText(/200\.000\s₫/, { selector: ".ctv-amount" })).toBeTruthy();
  });

  it("CONFIRMED -> báo đã nhận cọc + dừng polling", async () => {
    const server = fakeServer({
      "GET /api/holds/9": [() => json(200, holdStatus(Date.now(), { status: "CONFIRMED", receivedAmount: 500000, remainingAmount: 0, payable: false, bookingId: 777 }))],
    });
    mount(server);
    await advance(5_000);
    expect(screen.getByText(/Đã nhận đủ cọc/)).toBeTruthy();
    await advance(60_000);
    expect(server.count("GET /api/holds/9")).toBe(1);
  });

  it("LATE_PAYMENT -> báo Host xử lý tay", async () => {
    const server = fakeServer({
      "GET /api/holds/9": [() => json(200, holdStatus(Date.now(), { status: "LATE_PAYMENT", paymentFlag: "LATE_PAYMENT", payable: false }))],
    });
    mount(server);
    await advance(5_000);
    expect(screen.getByText(/Tiền về sau hạn giữ/)).toBeTruthy();
  });

  it("polling lỗi mạng -> giãn nhịp (5s -> 10s), không dừng", async () => {
    const server = fakeServer({
      "GET /api/holds/9": [() => new TypeError("offline"), () => json(200, holdStatus(Date.now()))],
    });
    mount(server);
    await advance(5_000);
    expect(server.count("GET /api/holds/9")).toBe(1);
    await advance(9_000);
    expect(server.count("GET /api/holds/9")).toBe(1);
    await advance(1_000);
    expect(server.count("GET /api/holds/9")).toBe(2);
  });

  it("serverTime trong poll đồng bộ lại đồng hồ", async () => {
    // Server says 1 minute later than the device thinks (drift) -> countdown jumps 1 minute.
    const server = fakeServer({ "GET /api/holds/9": [() => json(200, holdStatus(Date.now() + MIN, { serverTime: iso(Date.now() + MIN) }))] });
    mount(server);
    await advance(5_000);
    expect(screen.getByRole("timer").textContent).toBe("13:55");
  });

  it("chép mã CK và xác nhận 2 bước khi bấm Giữ căn mới lúc mã còn hiệu lực", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: false, now: T0 });
    const clock = createServerClock();
    clock.sync(T0, Date.now(), Date.now());
    const onNewHold = vi.fn();
    const copyText = vi.fn(async () => undefined);
    const server = fakeServer({ "GET /api/holds/9": [() => json(200, holdStatus(T0))] });
    render(<HoldQrScreen api={server.api} clock={clock} hold={created} haptic={vi.fn()} onNewHold={onNewHold} copyText={copyText} />);
    fireEvent.click(screen.getByRole("button", { name: "Chép mã CK" }));
    await advance(0);
    expect(copyText).toHaveBeenCalledWith("VS7K3M9QX2");
    expect(screen.getByRole("button", { name: "Đã chép mã CK" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Giữ căn mới" }));
    expect(onNewHold).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Thoát màn hình QR" }));
    expect(onNewHold).toHaveBeenCalledTimes(1);
  });

  it("polling dừng vì 401 -> ẩn chờ khoản, báo hết phiên đăng nhập", async () => {
    const server = fakeServer({ "GET /api/holds/9": [() => json(401, { error: "unauthorized" })] });
    mount(server);
    await advance(5_000);
    expect(screen.getByRole("alert").textContent).toMatch(/hết hạn/);
    expect(screen.queryByText(/Đang chờ khách chuyển khoản/)).toBeNull();
  });
});
