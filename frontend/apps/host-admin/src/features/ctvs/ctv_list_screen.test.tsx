import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { CtvListScreen } from "./ctv_list_screen";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

describe("CtvListScreen", () => {
  it("liệt kê CTV, ngày tham gia giờ VN, đánh dấu đã thu hồi", async () => {
    const f = fakeApi({
      "GET /api/ctvs": () =>
        json(200, { ctvs: [
          { userId: "ctv_1", displayName: "Lan", role: "ctv", createdAt: "2026-10-01T17:30:00Z", revokedAt: null },
          { userId: "ctv_2", displayName: "Minh", role: "ctv", createdAt: "2026-09-01T00:00:00Z", revokedAt: "2026-10-20T00:00:00Z" },
        ] }),
      // The screen now also mounts the pending-invites panel, which loads on mount.
      "GET /api/invites": () => json(200, { invites: [] }),
    });
    render(<CtvListScreen api={f.api} />);
    const lan = await screen.findByRole("row", { name: /Lan/ });
    expect(within(lan).getByText("02/10/2026 00:30")).toBeTruthy();
    expect(within(lan).getByText("Đang hoạt động")).toBeTruthy();
    expect(within(screen.getByRole("row", { name: /Minh/ })).getByText("Đã thu hồi")).toBeTruthy();
  });
});
