import { useState } from "react";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MoneyField } from "./money_field";
import { caretAfterDigits, groupVnd, parseVnd, vndDigits } from "./money_input";
import { PricingForm } from "./pricing_form";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

function Harness({ start = "" }: { start?: string }) {
  const [v, setV] = useState(start);
  return (
    <>
      <label htmlFor="m">Tiền</label>
      <MoneyField id="m" className="" value={v} onChange={setV} />
    </>
  );
}
const field = () => screen.getByLabelText("Tiền") as HTMLInputElement;
const type = (value: string) => fireEvent.change(field(), { target: { value } });

describe("nhóm ba số của tiền VND", () => {
  it.each([
    ["1", "1"], ["12", "12"], ["123", "123"], ["1234", "1.234"], ["100000", "100.000"], ["1000000", "1.000.000"], ["1000000000", "1.000.000.000"],
  ])("gõ tới %s -> hiện %s", (digits, shown) => {
    expect(groupVnd(digits)).toBe(shown);
    expect(parseVnd(shown)).toBe(Number(digits));
  });

  it("chỉ giữ chữ số; bỏ số 0 đứng đầu; tối đa 13 chữ số", () => {
    expect(vndDigits("1.500.000 ₫")).toBe("1500000");
    expect(vndDigits("abc12x3")).toBe("123");
    expect(vndDigits("0012")).toBe("12");
    expect(vndDigits("0")).toBe("0");
    expect(vndDigits("12345678901234567")).toBe("1234567890123");
  });

  it("con trỏ nằm sau đúng số chữ số đã đứng trước nó", () => {
    expect(caretAfterDigits("1.500.000", 4)).toBe(5); // "1.500|.000"
    expect(caretAfterDigits("1.500.000", 0)).toBe(0);
    expect(caretAfterDigits("1.500.000", 7)).toBe(9);
    expect(caretAfterDigits("12", 5)).toBe(2);
  });
});

describe("MoneyField", () => {
  it("gõ đến đâu chèn dấu chấm đến đó", () => {
    render(<Harness />);
    for (const [typed, shown] of [["1", "1"], ["10", "10"], ["100", "100"], ["1000", "1.000"], ["1.0000", "10.000"], ["10.00000", "1.000.000"]] as const) {
      type(typed);
      expect(field().value).toBe(shown);
    }
  });

  it("dán số có sẵn dấu, chữ hay ký hiệu tiền -> vẫn ra dạng chuẩn", () => {
    render(<Harness />);
    type("2,500,000đ");
    expect(field().value).toBe("2.500.000");
    type("1 200 000 ₫");
    expect(field().value).toBe("1.200.000");
  });

  it("xoá bớt thì nhóm lại; gõ chữ thì giữ nguyên số cũ", () => {
    render(<Harness start="1.500.000" />);
    type("1.500.00");
    expect(field().value).toBe("150.000");
    type("150.000x");
    expect(field().value).toBe("150.000");
    type("");
    expect(field().value).toBe("");
  });
});

describe("PricingForm với ô tiền có dấu chấm", () => {
  it("giá đã lưu hiện sẵn dạng có dấu; gõ số liền -> hiện có dấu, gửi đi số nguyên", async () => {
    const f = fakeApi({ "PUT /api/properties/1/pricing": () => json(200, { weekdayRate: 1500000, weekendRate: 2000000, depositPercent: 30, updatedAt: "2026-11-12T03:00:00Z" }) });
    render(<PricingForm api={f.api} propertyId={1} initial={{ weekdayRate: 1200000, weekendRate: 1600000, depositPercent: 30 }} onSaved={vi.fn()} />);
    const weekday = screen.getByLabelText("Giá ngày thường (VND/phòng/đêm)") as HTMLInputElement;
    const weekend = screen.getByLabelText("Giá cuối tuần (T6, T7)") as HTMLInputElement;
    expect(weekday.value).toBe("1.200.000");
    expect(weekend.value).toBe("1.600.000");
    fireEvent.change(weekday, { target: { value: "1500000" } });
    fireEvent.change(weekend, { target: { value: "2000000" } });
    expect(weekday.value).toBe("1.500.000");
    expect(weekend.value).toBe("2.000.000");
    fireEvent.click(screen.getByRole("button", { name: "Lưu giá" }));
    await waitFor(() => expect(f.calls("PUT /api/properties/1/pricing")).toHaveLength(1));
    expect(JSON.parse(String(f.calls("PUT /api/properties/1/pricing")[0]?.[1].body))).toEqual({ weekdayRate: 1500000, weekendRate: 2000000, depositPercent: 30 });
  });
});
