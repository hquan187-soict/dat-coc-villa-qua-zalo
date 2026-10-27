import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { FetchFn } from "@villasync/api-contract";
import { DevTokenGate } from "./dev_token_gate";

const TOKEN = "eyJhbGciOiJFZERTQSJ9.e30.sig"; // giả, không phải token thật

function fetchReplying(status: number, body: unknown) {
  return vi.fn<FetchFn>(async () => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } }));
}

function login(fetchFn: FetchFn) {
  render(
    <DevTokenGate fetchFn={fetchFn} baseUrl="">
      {(_api, me) => <p>Xin chào {me.sub}</p>}
    </DevTokenGate>,
  );
  fireEvent.change(screen.getByLabelText("Dev token"), { target: { value: `  ${TOKEN}\n` } });
  fireEvent.click(screen.getByRole("button", { name: "Đăng nhập" }));
}

afterEach(cleanup);

describe("DevTokenGate", () => {
  it("token hợp lệ -> GET /api/me với Bearer, vào app; token chỉ ở RAM", async () => {
    const fetchFn = fetchReplying(200, { sub: "ctv_1", hostId: 1, role: "ctv" });
    const setItem = vi.spyOn(Storage.prototype, "setItem");
    login(fetchFn);
    expect(await screen.findByText("Xin chào ctv_1")).toBeTruthy();
    const init = fetchFn.mock.calls[0]?.[1];
    expect(new Headers(init?.headers).get("Authorization")).toBe(`Bearer ${TOKEN}`);
    expect(setItem).not.toHaveBeenCalled();
  });

  it("401 -> báo lỗi, không vào app, không hiển thị lại token", async () => {
    login(fetchReplying(401, { error: "invalid_token" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/hết hạn|không hợp lệ/);
    expect(screen.queryByText(/Xin chào/)).toBeNull();
    expect(document.body.textContent ?? "").not.toContain(TOKEN.slice(0, 20));
  });
});
