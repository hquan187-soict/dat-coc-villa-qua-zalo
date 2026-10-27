import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { OverrideForm } from "./override_form";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

function submit(from: string, to: string, rate: string) {
  fireEvent.change(screen.getByLabelText("Từ đêm"), { target: { value: from } });
  fireEvent.change(screen.getByLabelText("Đến đêm"), { target: { value: to } });
  fireEvent.change(screen.getByLabelText("Giá riêng (VND)"), { target: { value: rate } });
  fireEvent.click(screen.getByRole("button", { name: "Lưu giá theo ngày" }));
}

describe("OverrideForm", () => {
  it.each([
    ["đêm quá khứ", "2026-10-20", "2026-10-21", "3.000.000", /hôm nay/],
    ["> 90 đêm", "2026-11-01", "2027-02-15", "3.000.000", /90 đêm/],
    ["đến < từ", "2026-11-05", "2026-11-01", "3.000.000", /Đến đêm/],
    ["giá 0", "2026-11-01", "2026-11-02", "0", /Giá phải từ 1/],
  ])("%s -> báo lỗi, KHÔNG gọi API", async (_n, from, to, rate, msg) => {
    const f = fakeApi({ "PUT /api/properties/11/rate-overrides": () => json(200, { upserted: 1 }) });
    render(<OverrideForm api={f.api} propertyId={11} today="2026-10-27" onSaved={() => undefined} />);
    submit(from, to, rate);
    expect((await screen.findByRole("alert")).textContent).toMatch(msg);
    expect(f.fetchFn).not.toHaveBeenCalled();
  });

  it("khoảng 3 đêm -> 1 PUT với 3 đêm cùng giá", async () => {
    const f = fakeApi({ "PUT /api/properties/11/rate-overrides": () => json(200, { upserted: 3 }) });
    render(<OverrideForm api={f.api} propertyId={11} today="2026-10-27" onSaved={() => undefined} />);
    submit("2026-12-30", "2027-01-01", "3.500.000");
    await waitFor(() => expect(f.calls("PUT /api/properties/11/rate-overrides")).toHaveLength(1));
    const body: unknown = JSON.parse(String(f.calls("PUT /api/properties/11/rate-overrides")[0]?.[1].body));
    expect(body).toEqual({ overrides: ["2026-12-30", "2026-12-31", "2027-01-01"].map((night) => ({ night, rate: 3_500_000 })) });
  });
});
