import { createHash } from "node:crypto";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { normalizeInviteCode } from "@villasync/api-contract";
import { CtvListScreen } from "./ctv_list_screen";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

const CODE = "VI-ABCDE-12345";
const HASH = createHash("sha256").update(normalizeInviteCode(CODE) ?? CODE).digest("hex");

describe("Hủy mã mời vừa tạo", () => {
  it("mã đã hủy ở danh sách chờ thì không còn hiện để sao chép", async () => {
    let cancelled = false;
    const f = fakeApi({
      "GET /api/ctvs": () => json(200, { ctvs: [] }),
      "POST /api/ctv-invites": () => json(201, { code: CODE, expiresAt: "2026-10-29T10:00:00Z" }),
      "GET /api/invites": () => json(200, { invites: cancelled ? [] : [{ id: HASH, createdBy: "host_1", createdAt: "2026-10-27T10:00:00Z", expiresAt: "2026-10-29T10:00:00Z" }] }),
      [`DELETE /api/invites/${HASH}`]: () => { cancelled = true; return json(204, null); },
    });
    render(<CtvListScreen api={f.api} />);
    fireEvent.click(await screen.findByRole("button", { name: "Tạo mã mời" }));
    expect(await screen.findByText(CODE)).toBeTruthy();

    fireEvent.click(await screen.findByRole("button", { name: "Hủy mã" }));
    fireEvent.click(screen.getByRole("button", { name: /Xác nhận hủy mã/ }));

    expect(await screen.findByText(/đã bị hủy — không gửi mã này nữa/)).toBeTruthy();
    expect(screen.queryByText(CODE)).toBeNull();
    expect(screen.queryByRole("button", { name: "Sao chép mã" })).toBeNull();
  });
});
