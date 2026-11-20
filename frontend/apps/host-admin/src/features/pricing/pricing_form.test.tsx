import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { PricingForm } from "./pricing_form";
import { fakeApi, json } from "../../test/fake_api";

const saved = { weekdayRate: 1_500_000, weekendRate: 2_000_000, depositPercent: 30, updatedAt: "2026-10-27T02:00:00Z" };

function fill(weekday: string, weekend: string, percent: string) {
  fireEvent.change(screen.getByLabelText("Giá ngày thường (VND/phòng/đêm)"), { target: { value: weekday } });
  fireEvent.change(screen.getByLabelText("Giá cuối tuần (T6, T7)"), { target: { value: weekend } });
  fireEvent.change(screen.getByLabelText("Cọc (%)"), { target: { value: percent } });
  fireEvent.click(screen.getByRole("button", { name: "Lưu giá" }));
}

afterEach(cleanup);

describe("PricingForm (khớp DB CHECK)", () => {
  it.each([
    ["giá 0", "0", "2.000.000", "30", /Giá phải từ 1 đến 1\.000\.000\.000/],
    ["giá > 1e9", "1.500.000", "1.000.000.001", "30", /Giá phải từ 1 đến 1\.000\.000\.000/],
    ["cọc 0%", "1.500.000", "2.000.000", "0", /Cọc phải từ 1 đến 100%/],
    ["cọc 101%", "1.500.000", "2.000.000", "101", /Cọc phải từ 1 đến 100%/],
    ["giá rỗng", "", "2.000.000", "30", /Giá phải từ 1 đến 1\.000\.000\.000/],
  ])("%s -> báo lỗi, KHÔNG gọi API", async (_n, a, b, c, msg) => {
    const f = fakeApi({ "PUT /api/properties/11/pricing": () => json(200, saved) });
    render(<PricingForm api={f.api} propertyId={11} initial={null} onSaved={() => undefined} />);
    fill(a, b, c);
    expect((await screen.findByRole("alert")).textContent).toMatch(msg);
    expect(f.fetchFn).not.toHaveBeenCalled();
  });

  it("hợp lệ -> PUT số nguyên (bỏ dấu chấm nghìn) + báo đã lưu", async () => {
    const f = fakeApi({ "PUT /api/properties/11/pricing": () => json(200, saved) });
    render(<PricingForm api={f.api} propertyId={11} initial={null} onSaved={() => undefined} />);
    fill("1.500.000", "2.000.000", "30");
    await waitFor(() => expect(f.calls("PUT /api/properties/11/pricing")).toHaveLength(1));
    const body: unknown = JSON.parse(String(f.calls("PUT /api/properties/11/pricing")[0]?.[1].body));
    expect(body).toEqual({ weekdayRate: 1_500_000, weekendRate: 2_000_000, depositPercent: 30 });
    expect(await screen.findByRole("status")).toBeTruthy();
  });

  it("server 422 -> hiển thị thông báo tiếng Việt, không lộ mã kỹ thuật", async () => {
    const f = fakeApi({ "PUT /api/properties/11/pricing": () => json(422, { error: "invalid_rate" }) });
    render(<PricingForm api={f.api} propertyId={11} initial={null} onSaved={() => undefined} />);
    fill("1.500.000", "2.000.000", "30");
    const text = (await screen.findByRole("alert")).textContent ?? "";
    expect(text).toMatch(/Mức giá không hợp lệ/);
    expect(text).not.toMatch(/invalid_rate/);
  });
});
