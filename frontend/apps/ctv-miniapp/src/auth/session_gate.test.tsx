import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getMe, type FetchFn } from "@villasync/api-contract";
import { createServerClock } from "../features/ctv-calendar/server_clock";
import { ZaloSessionGate } from "./session_gate";
import type { ZaloAuthPort } from "./zalo_session";
import { fakeZaloPort, loginServer, sessionBody } from "./session_test_server";

const T0 = Date.parse("2026-10-27T03:00:00Z");
const SKEW = 5 * 60_000; // server clock runs 5' ahead of the device

beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true, now: T0 }));
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

function mount(port: ZaloAuthPort, fetchFn: FetchFn) {
  return render(
    <ZaloSessionGate port={port} fetchFn={fetchFn} baseUrl="" clock={createServerClock()}>
      {(api, s) => (
        <div>
          <p>Vào app host {s.hostId} ({s.role})</p>
          <button type="button" onClick={() => void getMe(api)}>gọi api</button>
        </div>
      )}
    </ZaloSessionGate>,
  );
}

describe("ZaloSessionGate", () => {
  it("1 host -> vào app; API gửi Bearer JWT; token Zalo không hiển thị, không localStorage", async () => {
    const setItem = vi.spyOn(Storage.prototype, "setItem");
    const port = fakeZaloPort();
    const srv = loginServer({ status: 200, body: sessionBody("jwt-1", T0 + SKEW) });
    mount(port, srv.fetchFn);
    expect(await screen.findByText("Vào app host 7 (ctv)")).toBeTruthy();
    expect(srv.exchangeBodies).toEqual([{ accessToken: "zalo-at-1" }]);
    fireEvent.click(screen.getByRole("button", { name: "gọi api" }));
    await waitFor(() => expect(srv.bearers).toEqual(["Bearer jwt-1"]));
    expect(document.body.textContent ?? "").not.toContain("zalo-at-1");
    expect(setItem).not.toHaveBeenCalled();
  });

  it("nhiều host -> chọn -> đổi lại bằng token Zalo MỚI kèm hostId", async () => {
    const port = fakeZaloPort();
    const hosts = [{ hostId: 7, hostName: "Villa A", role: "ctv" }, { hostId: 9, hostName: "Villa B", role: "host" }];
    const srv = loginServer({ status: 200, body: { kind: "choose_host", hosts } }, { status: 200, body: sessionBody("jwt-9", T0, 9, "host") });
    mount(port, srv.fetchFn);
    fireEvent.click(await screen.findByRole("button", { name: /Villa B/ }));
    expect(await screen.findByText("Vào app host 9 (host)")).toBeTruthy();
    expect(srv.exchangeBodies).toEqual([{ accessToken: "zalo-at-1" }, { accessToken: "zalo-at-2", hostId: 9 }]);
  });

  it("403 not_member -> màn nhờ chủ nhà gửi mã mời, không vào app", async () => {
    const srv = loginServer({ status: 403, body: { error: "not_member" } });
    mount(fakeZaloPort(), srv.fetchFn);
    expect(await screen.findByText("Chưa có quyền vào lịch")).toBeTruthy();
    expect(screen.queryByText(/Vào app/)).toBeNull();
  });

  it("tự đổi lại khi JWT còn 2' theo GIỜ SERVER (đồng hồ máy lệch 5')", async () => {
    const port = fakeZaloPort();
    const srv = loginServer({ status: 200, body: sessionBody("jwt-1", T0 + SKEW) }, { status: 200, body: sessionBody("jwt-2", T0 + SKEW + 13 * 60_000) });
    mount(port, srv.fetchFn);
    await screen.findByText(/Vào app/);
    await act(() => vi.advanceTimersByTimeAsync(13 * 60_000 - 5_000));
    expect(srv.exchangeBodies).toHaveLength(1);
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    await waitFor(() => expect(srv.exchangeBodies).toEqual([{ accessToken: "zalo-at-1" }, { accessToken: "zalo-at-2" }]));
    fireEvent.click(screen.getByRole("button", { name: "gọi api" }));
    await waitFor(() => expect(srv.bearers).toEqual(["Bearer jwt-2"]));
  });

  it("lỗi mạng -> báo đang thử lại, tự thử lại sau 1s rồi vào app", async () => {
    const srv = loginServer("network_error", { status: 200, body: sessionBody("jwt-1", T0) });
    mount(fakeZaloPort(), srv.fetchFn);
    expect(await screen.findByText(/Đang thử lại/)).toBeTruthy();
    await act(() => vi.advanceTimersByTimeAsync(1_100));
    expect(await screen.findByText("Vào app host 7 (ctv)")).toBeTruthy();
  });

  it("401 zalo_token_invalid -> báo lỗi + nút Thử lại (không tự lặp)", async () => {
    const srv = loginServer({ status: 401, body: { error: "zalo_token_invalid" } }, { status: 200, body: sessionBody("jwt-1", T0) });
    mount(fakeZaloPort(), srv.fetchFn);
    expect((await screen.findByRole("alert")).textContent).toMatch(/Zalo/);
    await act(() => vi.advanceTimersByTimeAsync(60_000));
    expect(srv.exchangeBodies).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(await screen.findByText("Vào app host 7 (ctv)")).toBeTruthy();
  });

  it("đang dùng, lần đổi lại bị 403 (CTV bị thu hồi) -> rời app, về màn mã mời", async () => {
    const srv = loginServer({ status: 200, body: sessionBody("jwt-1", T0) }, { status: 403, body: { error: "not_member" } });
    mount(fakeZaloPort(), srv.fetchFn);
    await screen.findByText(/Vào app/);
    await act(() => vi.advanceTimersByTimeAsync(13 * 60_000 + 1_000));
    expect(await screen.findByText("Chưa có quyền vào lịch")).toBeTruthy();
    expect(screen.queryByText(/Vào app/)).toBeNull();
  });

  it("đang dùng, đổi lại lỗi mạng -> vẫn ở app, thử lại sau", async () => {
    const srv = loginServer({ status: 200, body: sessionBody("jwt-1", T0) }, "network_error", { status: 200, body: sessionBody("jwt-2", T0 + 13 * 60_000) });
    mount(fakeZaloPort(), srv.fetchFn);
    await screen.findByText(/Vào app/);
    await act(() => vi.advanceTimersByTimeAsync(13 * 60_000 + 500));
    expect(screen.getByText(/Vào app/)).toBeTruthy();
    await act(() => vi.advanceTimersByTimeAsync(1_500));
    await waitFor(() => expect(srv.pending()).toBe(0));
    fireEvent.click(screen.getByRole("button", { name: "gọi api" }));
    await waitFor(() => expect(srv.bearers).toEqual(["Bearer jwt-2"]));
  });

  it("unmount -> hủy hẹn giờ, không đổi token nữa", async () => {
    const srv = loginServer({ status: 200, body: sessionBody("jwt-1", T0) });
    const { unmount } = mount(fakeZaloPort(), srv.fetchFn);
    await screen.findByText(/Vào app/);
    unmount();
    await act(() => vi.advanceTimersByTimeAsync(20 * 60_000));
    expect(srv.exchangeBodies).toHaveLength(1);
  });
});
