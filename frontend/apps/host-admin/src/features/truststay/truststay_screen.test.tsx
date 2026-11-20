import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TrustStayScreen } from "./truststay_screen";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

const TOKEN = "eyJ2IjoxfQ.c2ln";
const URL_ = `https://verify.villasync.vn/v/${TOKEN}`;

function routes() {
  return {
    "GET /api/properties": () => json(200, { properties: [
      { id: 11, name: "Villa Sương", roomCount: 4, allowedRooms: [0, 1, 2, 3], address: "Sóc Sơn, Hà Nội" },
      { id: 12, name: "Villa Mây", roomCount: 2, allowedRooms: [0, 1], address: "" },
    ] }),
    "POST /api/properties/11/truststay-badge": () => json(200, { url: URL_, token: TOKEN, createdAt: "2026-10-27T03:00:00Z" }),
    "POST /api/properties/12/truststay-badge": () => json(409, { error: "no_verified_bank_account" }),
    "DELETE /api/properties/11/truststay-badge": () => json(204, null),
  };
}

describe("TrustStayScreen", () => {
  it("lấy link badge -> hiện link + chép", async () => {
    const copy = vi.fn(async (_t: string) => undefined);
    const f = fakeApi(routes());
    render(<TrustStayScreen api={f.api} copyText={copy} />);
    const row = await screen.findByRole("row", { name: /Villa Sương/ });
    fireEvent.click(within(row).getByRole("button", { name: "Lấy link badge" }));
    expect(await within(row).findByText(URL_)).toBeTruthy();
    fireEvent.click(within(row).getByRole("button", { name: "Chép link" }));
    await waitFor(() => expect(copy).toHaveBeenCalledWith(URL_));
  });

  it("chưa có STK xác minh -> hướng dẫn sang trang tài khoản", async () => {
    const f = fakeApi(routes());
    render(<TrustStayScreen api={f.api} copyText={async () => undefined} />);
    const row = await screen.findByRole("row", { name: /Villa Mây/ });
    fireEvent.click(within(row).getByRole("button", { name: "Lấy link badge" }));
    expect((await within(row).findByRole("alert")).textContent).toMatch(/xác minh/);
  });

  it("thu hồi badge 2 bước -> DELETE, ẩn link cũ", async () => {
    const f = fakeApi(routes());
    render(<TrustStayScreen api={f.api} copyText={async () => undefined} />);
    const row = await screen.findByRole("row", { name: /Villa Sương/ });
    fireEvent.click(within(row).getByRole("button", { name: "Lấy link badge" }));
    await within(row).findByText(URL_);
    fireEvent.click(within(row).getByRole("button", { name: "Thu hồi badge" }));
    expect(f.calls("DELETE /api/properties/11/truststay-badge")).toHaveLength(0);
    fireEvent.click(within(row).getByRole("button", { name: "Xác nhận thu hồi badge Villa Sương" }));
    await waitFor(() => expect(f.calls("DELETE /api/properties/11/truststay-badge")).toHaveLength(1));
    await waitFor(() => expect(within(row).queryByText(URL_)).toBeNull());
    expect(within(row).getByText(/Đã thu hồi/)).toBeTruthy();
  });
});
