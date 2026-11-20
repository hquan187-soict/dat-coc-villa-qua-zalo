import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { PricingScreen } from "./pricing_screen";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

describe("PricingScreen", () => {
  it("xoá giá theo ngày yêu cầu xác nhận 2 bước và giữ màn hình khi lỗi", async () => {
    let deleteCount = 0;
    const f = fakeApi({
      "GET /api/properties": () => json(200, { properties: [{ id: 1, name: "Villa Mây", roomCount: 2, allowedRooms: [0, 1], address: "" }] }),
      "GET /api/properties/1/pricing": () => json(200, {
        pricing: { weekdayRate: 1200000, weekendRate: 1500000, depositPercent: 30, updatedAt: "2026-11-12T00:00:00Z" },
        overrides: [{ night: "2026-12-31", rate: 2500000 }],
      }),
      "DELETE /api/properties/1/rate-overrides/2026-12-31": () => {
        deleteCount += 1;
        return deleteCount === 1 ? json(500, { error: "db" }) : json(204, null);
      },
    });
    render(<PricingScreen api={f.api} propertyId={1} today="2026-11-12" />);
    expect(await screen.findByRole("heading", { name: "Giá căn Villa Mây" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Xóa" }));
    expect(f.calls("DELETE /api/properties/1/rate-overrides/2026-12-31")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: /Xác nhận xóa giá/ }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Không xóa được giá ngày/);
    expect(screen.getByRole("heading", { name: "Giá căn Villa Mây" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Xóa" }));
    fireEvent.click(screen.getByRole("button", { name: /Xác nhận xóa giá/ }));
    await waitFor(() => expect(f.calls("DELETE /api/properties/1/rate-overrides/2026-12-31")).toHaveLength(2));
  });
});
