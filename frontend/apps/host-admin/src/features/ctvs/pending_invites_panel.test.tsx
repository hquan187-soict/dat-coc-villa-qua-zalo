import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { PendingInvitesPanel } from "./pending_invites_panel";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

const HASH = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";

describe("PendingInvitesPanel", () => {
  it("lists pending invites by hash tail, no raw code shown", async () => {
    const f = fakeApi({
      "GET /api/invites": () => json(200, { invites: [{ id: HASH, createdBy: "host_1", createdAt: "2026-10-30T02:00:00Z", expiresAt: "2026-11-01T02:00:00Z" }] }),
    });
    render(<PendingInvitesPanel api={f.api} />);
    expect(await screen.findByText(/…89abcdef/)).toBeTruthy();
  });

  it("cancel runs after confirm then reloads to empty", async () => {
    let listed = false;
    const f = fakeApi({
      "GET /api/invites": () => {
        const body = listed ? { invites: [] } : { invites: [{ id: HASH, createdBy: "host_1", createdAt: "2026-10-30T02:00:00Z", expiresAt: "2026-11-01T02:00:00Z" }] };
        listed = true;
        return json(200, body);
      },
      [`DELETE /api/invites/${HASH}`]: () => json(204, null),
    });
    render(<PendingInvitesPanel api={f.api} />);
    fireEvent.click(await screen.findByRole("button", { name: "Hủy mã" }));
    fireEvent.click(screen.getByRole("button", { name: /Xác nhận hủy mã/ }));
    await waitFor(() => expect(screen.getByText("Không có mã mời đang chờ.")).toBeTruthy());
    expect(f.calls(`DELETE /api/invites/${HASH}`)).toHaveLength(1);
  });
});
