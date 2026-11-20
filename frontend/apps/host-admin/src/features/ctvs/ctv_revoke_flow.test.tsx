import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { CtvListScreen } from "./ctv_list_screen";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

function ctvRoutes(revoked: { at: string | null }) {
  return {
    "GET /api/ctvs": () =>
      json(200, { ctvs: [
        { userId: "5550001", displayName: "Lan", role: "ctv", createdAt: "2026-10-01T00:00:00Z", revokedAt: revoked.at },
        { userId: "5550002", displayName: "Minh", role: "ctv", createdAt: "2026-10-01T00:00:00Z", revokedAt: "2026-10-20T00:00:00Z" },
      ] }),
    "DELETE /api/ctvs/5550001": () => {
      revoked.at = "2026-10-27T03:00:00Z";
      return json(204, null);
    },
  };
}

describe("Thu hồi CTV", () => {
  it("2 bước: Thu hồi -> Xác nhận -> DELETE rồi tải lại danh sách", async () => {
    const f = fakeApi(ctvRoutes({ at: null }));
    render(<CtvListScreen api={f.api} />);
    const lan = await screen.findByRole("row", { name: /Lan/ });
    fireEvent.click(within(lan).getByRole("button", { name: "Thu hồi" }));
    expect(f.calls("DELETE /api/ctvs/5550001")).toHaveLength(0);
    fireEvent.click(within(lan).getByRole("button", { name: "Xác nhận thu hồi Lan" }));
    await waitFor(() => expect(f.calls("DELETE /api/ctvs/5550001")).toHaveLength(1));
    await waitFor(() => expect(within(screen.getByRole("row", { name: /Lan/ })).getByText("Đã thu hồi")).toBeTruthy());
    expect(f.calls("GET /api/ctvs")).toHaveLength(2);
  });

  it("Hủy -> không gọi API; CTV đã thu hồi không có nút", async () => {
    const f = fakeApi(ctvRoutes({ at: null }));
    render(<CtvListScreen api={f.api} />);
    const lan = await screen.findByRole("row", { name: /Lan/ });
    fireEvent.click(within(lan).getByRole("button", { name: "Thu hồi" }));
    fireEvent.click(within(lan).getByRole("button", { name: "Hủy" }));
    expect(within(lan).getByRole("button", { name: "Thu hồi" })).toBeTruthy();
    expect(f.calls("DELETE /api/ctvs/5550001")).toHaveLength(0);
    expect(within(screen.getByRole("row", { name: /Minh/ })).queryByRole("button")).toBeNull();
  });

  it("trang CTV có khu tạo mã mời", async () => {
    const f = fakeApi(ctvRoutes({ at: null }));
    render(<CtvListScreen api={f.api} />);
    expect(await screen.findByRole("button", { name: "Tạo mã mời" })).toBeTruthy();
  });
});
