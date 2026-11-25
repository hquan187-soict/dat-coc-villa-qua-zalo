import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { FetchFn } from "@villasync/api-contract";
import { createServerClock } from "../features/ctv-calendar/server_clock";
import { ZaloSessionGate } from "./session_gate";
import type { ZaloAuthPort } from "./zalo_session";
import { fakeZaloPort, loginServer, sessionBody } from "./session_test_server";

const T0 = Date.parse("2026-10-27T03:00:00Z");
const NOT_MEMBER = { status: 403, body: { error: "not_member" } };

beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true, now: T0 }));
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

function mount(port: ZaloAuthPort, fetchFn: FetchFn) {
  render(
    <ZaloSessionGate port={port} fetchFn={fetchFn} baseUrl="" clock={createServerClock()}>
      {(_api, s) => <p>Vào app host {s.hostId}</p>}
    </ZaloSessionGate>,
  );
}

async function submitInvite(code: string, name: string) {
  fireEvent.change(await screen.findByLabelText("Mã mời"), { target: { value: code } });
  fireEvent.change(screen.getByLabelText("Tên của bạn"), { target: { value: name } });
  fireEvent.click(screen.getByRole("button", { name: "Vào bằng mã mời" }));
}

describe("Vào bằng mã mời", () => {
  it("not_member -> nhập mã -> join bằng token Zalo MỚI -> vào app", async () => {
    const port = fakeZaloPort();
    const srv = loginServer(NOT_MEMBER, { status: 200, body: sessionBody("jwt-1", T0) });
    mount(port, srv.fetchFn);
    await submitInvite("vi-abcde-12345", " Lan ");
    expect(await screen.findByText("Vào app host 7")).toBeTruthy();
    expect(srv.joinBodies).toEqual([{ accessToken: "zalo-at-2", code: "VIABCDE12345", displayName: "Lan" }]);
  });

  it("mã hết hạn/đã dùng -> báo lỗi tại form, vẫn ở màn mã mời", async () => {
    const srv = loginServer(NOT_MEMBER, { status: 400, body: { error: "invite_invalid" } });
    mount(fakeZaloPort(), srv.fetchFn);
    await submitInvite("VI-ABCDE-12345", "Lan");
    expect((await screen.findByRole("alert")).textContent).toMatch(/hết hạn|đã dùng/);
    expect(screen.queryByText(/Vào app/)).toBeNull();
  });

  it("409 already_member -> đổi token bình thường rồi vào app", async () => {
    const srv = loginServer(NOT_MEMBER, { status: 409, body: { error: "already_member" } }, { status: 200, body: sessionBody("jwt-1", T0) });
    mount(fakeZaloPort(), srv.fetchFn);
    await submitInvite("VI-ABCDE-12345", "Lan");
    expect(await screen.findByText("Vào app host 7")).toBeTruthy();
    expect(srv.exchangeBodies).toHaveLength(2);
  });

  it("join thành công -> vẫn tự đổi lại token sau 13'", async () => {
    const srv = loginServer(NOT_MEMBER, { status: 200, body: sessionBody("jwt-1", T0) }, { status: 200, body: sessionBody("jwt-2", T0 + 13 * 60_000) });
    mount(fakeZaloPort(), srv.fetchFn);
    await submitInvite("VI-ABCDE-12345", "Lan");
    await screen.findByText("Vào app host 7");
    await act(() => vi.advanceTimersByTimeAsync(13 * 60_000 + 1_000));
    await waitFor(() => expect(srv.exchangeBodies).toHaveLength(2));
  });
});
