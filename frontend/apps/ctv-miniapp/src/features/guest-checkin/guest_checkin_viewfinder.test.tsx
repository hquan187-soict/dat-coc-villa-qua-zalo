import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { GuestCheckinScreen } from "./guest_checkin_screen";
import { checkinServer, sampleArrival } from "./guest_checkin_test_server";
import type { ScanController } from "./scan_port";

const LEGACY_QR = "001099012345||Nguyễn Văn A|01011999|Nam|Hà Nội|01012021";

afterEach(cleanup);

// Controller giả: test tự quyết lúc nào quét trúng / hết giờ; cancel hành xử như vòng lặp thật.
function fakeController() {
  let resolveRun: (text: string) => void = () => undefined;
  let rejectRun: (e: Error) => void = () => undefined;
  const run = new Promise<string>((resolve, reject) => {
    resolveRun = resolve;
    rejectRun = reject;
  });
  const controller: ScanController = {
    videoElement: document.createElement("video"),
    start: vi.fn(() => run),
    cancel: vi.fn(() => rejectRun(new Error("scan_cancelled"))),
  };
  return { controller, hit: (text: string) => resolveRun(text), fail: (code: string) => rejectRun(new Error(code)) };
}

function mount(open: () => Promise<ScanController>) {
  const server = checkinServer([sampleArrival]);
  const view = render(<GuestCheckinScreen api={server.api} scan={open} haptic={vi.fn()} today={() => "2026-11-05"} />);
  return { ...server, unmount: view.unmount };
}

async function openViewfinder() {
  fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
  fireEvent.click(screen.getByRole("button", { name: "Quét CCCD" }));
  await screen.findByText("Đưa mã QR trên thẻ vào khung");
}

describe("GuestCheckinScreen — khung ngắm khi quét bằng camera", () => {
  it("bấm Quét CCCD -> hiện <video> sống + hướng dẫn + nút Hủy; quét trúng -> màn xác nhận", async () => {
    const f = fakeController();
    mount(async () => f.controller);
    await openViewfinder();
    expect(document.querySelector("video")).toBe(f.controller.videoElement);
    expect(f.controller.start).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("button", { name: "Hủy" })).toBeTruthy();
    f.hit(LEGACY_QR);
    expect(await screen.findByText("Nguyễn Văn A")).toBeTruthy();
    expect(document.querySelector("video")).toBeNull(); // khung ngắm đã gỡ
    expect(document.body.textContent ?? "").not.toContain("001099012345");
  });

  it("Hủy -> dừng camera, về danh sách, không báo lỗi", async () => {
    const f = fakeController();
    const s = mount(async () => f.controller);
    await openViewfinder();
    fireEvent.click(screen.getByRole("button", { name: "Hủy" }));
    expect(f.controller.cancel).toHaveBeenCalledTimes(1);
    expect(await screen.findByRole("button", { name: "Quét CCCD" })).toBeTruthy();
    expect(document.querySelector("video")).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(s.checkins).toHaveLength(0);
  });

  it("hết 20s không thấy QR -> báo lỗi; còn nút Quét CCCD để thử lại và Nhập tay", async () => {
    const f = fakeController();
    mount(async () => f.controller);
    await openViewfinder();
    f.fail("scan_timeout");
    expect((await screen.findByRole("alert")).textContent).toMatch(/Chưa thấy mã QR/);
    expect(document.querySelector("video")).toBeNull();
    expect(screen.getByRole("button", { name: "Quét CCCD" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Nhập tay" })).toBeTruthy();
  });

  it("thử lại sau khi hết giờ -> mở camera lần nữa", async () => {
    const first = fakeController();
    const second = fakeController();
    const open = vi.fn<() => Promise<ScanController>>().mockResolvedValueOnce(first.controller).mockResolvedValueOnce(second.controller);
    mount(open);
    await openViewfinder();
    first.fail("scan_timeout");
    await screen.findByRole("alert");
    fireEvent.click(screen.getByRole("button", { name: "Quét CCCD" }));
    await screen.findByText("Đưa mã QR trên thẻ vào khung");
    expect(open).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole("alert")).toBeNull(); // lỗi cũ đã xoá
    second.hit(LEGACY_QR);
    expect(await screen.findByText("Nguyễn Văn A")).toBeTruthy();
  });

  it("QR không phải CCCD -> báo không hợp lệ, không sang màn xác nhận", async () => {
    const f = fakeController();
    const s = mount(async () => f.controller);
    await openViewfinder();
    f.hit("https://example.com/khong-phai-cccd");
    expect((await screen.findByRole("alert")).textContent).toMatch(/không đọc được|không hợp lệ/i);
    expect(screen.queryByText("Xác nhận check-in")).toBeNull();
    expect(s.checkins).toHaveLength(0);
  });

  it("không mở được camera -> báo lỗi, không hiện khung ngắm", async () => {
    mount(() => Promise.reject(new Error("camera_unavailable")));
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
    fireEvent.click(screen.getByRole("button", { name: "Quét CCCD" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Không quét được/);
    expect(document.querySelector("video")).toBeNull();
  });

  it("bị từ chối quyền camera -> hướng dẫn cấp quyền", async () => {
    mount(() => Promise.reject(new DOMException("denied", "NotAllowedError")));
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
    fireEvent.click(screen.getByRole("button", { name: "Quét CCCD" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/quyền dùng camera/);
  });

  it("rời màn hình khi đang quét -> camera bị dừng", async () => {
    const f = fakeController();
    const s = mount(async () => f.controller);
    await openViewfinder();
    s.unmount();
    expect(f.controller.cancel).toHaveBeenCalledTimes(1);
  });

  it("bấm Quét CCCD hai lần liền -> chỉ mở camera một lần", async () => {
    const f = fakeController();
    const open = vi.fn(async () => f.controller);
    mount(open);
    fireEvent.click(await screen.findByRole("button", { name: /Villa Sương/ }));
    const scanButton = screen.getByRole("button", { name: "Quét CCCD" });
    fireEvent.click(scanButton);
    fireEvent.click(scanButton);
    await screen.findByText("Đưa mã QR trên thẻ vào khung");
    await waitFor(() => expect(f.controller.start).toHaveBeenCalledTimes(1));
    expect(open).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("alert")).toBeNull();
  });
});
