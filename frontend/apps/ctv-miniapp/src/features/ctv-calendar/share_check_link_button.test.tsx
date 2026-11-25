import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { createApiClient, type FetchFn } from "@villasync/api-contract";
import { ShareCheckLinkButton } from "./share_check_link_button";

afterEach(cleanup);

const TOKEN = "eyJ2IjoxfQ.c2ln";
const URL_ = `https://verify.villasync.vn/v/${TOKEN}`;

function apiReplying(status: number, body: unknown) {
  const fetchFn = vi.fn<FetchFn>(async () => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } }));
  return { fetchFn, api: createApiClient({ fetchFn, baseUrl: "", getToken: () => "jwt" }) };
}

describe("ShareCheckLinkButton", () => {
  it("lấy phiếu kiểm tra của hold rồi chép link", async () => {
    const { fetchFn, api } = apiReplying(200, { url: URL_, token: TOKEN, expiresAt: "2026-10-27T09:19:00Z" });
    const copy = vi.fn(async (_t: string) => undefined);
    render(<ShareCheckLinkButton api={api} holdId={9} copyText={copy} />);
    fireEvent.click(screen.getByRole("button", { name: "Gửi link kiểm tra cho khách" }));
    await waitFor(() => expect(copy).toHaveBeenCalledWith(URL_));
    expect(fetchFn.mock.calls[0]?.[0]).toBe("/api/holds/9/truststay");
    expect(await screen.findByText(/Đã chép link/)).toBeTruthy();
  });

  it("không chép được (webview chặn clipboard) -> hiện link để giữ-chép", async () => {
    const { api } = apiReplying(200, { url: URL_, token: TOKEN, expiresAt: "2026-10-27T09:19:00Z" });
    render(<ShareCheckLinkButton api={api} holdId={9} copyText={async () => { throw new Error("denied"); }} />);
    fireEvent.click(screen.getByRole("button", { name: "Gửi link kiểm tra cho khách" }));
    expect(await screen.findByText(URL_)).toBeTruthy();
    expect(screen.getByText(/giữ ngón tay/i)).toBeTruthy();
  });

  it("hold hết hạn trả tiền -> báo, không chép", async () => {
    const { api } = apiReplying(409, { error: "hold_not_payable" });
    const copy = vi.fn(async (_t: string) => undefined);
    render(<ShareCheckLinkButton api={api} holdId={9} copyText={copy} />);
    fireEvent.click(screen.getByRole("button", { name: "Gửi link kiểm tra cho khách" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/hết hạn/);
    expect(copy).not.toHaveBeenCalled();
  });
});
