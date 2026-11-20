"use client";
/** Base rates + deposit %; validated with the contract schema (= DB CHECK) before any request. */
import { useState } from "react";
import { pricingInputSchema, putPricing, type ApiClient } from "@villasync/api-contract";
import { formatVnTime } from "@villasync/vi-format";
import { formatVnd } from "@villasync/vi-format";
import { adminErrorMessage } from "../shared/admin_error_message";
import { BUTTON_PRIMARY, FIELD, HINT } from "../shared/control_classes";
import { MoneyField } from "./money_field";
import { PERCENT_MESSAGE, RATE_MESSAGE, groupVnd, parseVnd } from "./money_input";

export interface PricingValues {
  weekdayRate: number;
  weekendRate: number;
  depositPercent: number;
}

interface Props {
  api: ApiClient;
  propertyId: number;
  initial: PricingValues | null;
  onSaved: (p: PricingValues) => void;
}

const label = "block text-sm font-semibold text-slate-700";
const field = `${FIELD} tabular-nums`;

/** What the numbers typed so far produce: the deposit a guest pays for one room, one weekday night. */
function depositExample(weekday: string, percent: string): string | null {
  const rate = parseVnd(weekday);
  const pct = Number(percent);
  if (!Number.isInteger(rate) || rate <= 0 || !Number.isInteger(pct) || pct < 1 || pct > 100) return null;
  // Same rounding as the server quote (stay_quote.go): up to the next 1.000 đ, never above the rate.
  const deposit = Math.min(rate, Math.ceil((rate * pct) / 100 / 1000) * 1000);
  return `Ví dụ: 1 phòng, 1 đêm thường, khách cọc ${formatVnd(deposit)}.`;
}

export function PricingForm({ api, propertyId, initial, onSaved }: Props) {
  const [weekday, setWeekday] = useState(initial ? groupVnd(String(initial.weekdayRate)) : "");
  const [weekend, setWeekend] = useState(initial ? groupVnd(String(initial.weekendRate)) : "");
  const [percent, setPercent] = useState(initial ? String(initial.depositPercent) : "");
  const [error, setError] = useState<string | null>(null);
  const [savedAt, setSavedAt] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const save = async () => {
    setSavedAt(null);
    const parsed = pricingInputSchema.safeParse({ weekdayRate: parseVnd(weekday), weekendRate: parseVnd(weekend), depositPercent: Number(percent === "" ? Number.NaN : percent) });
    if (!parsed.success) {
      const rateField = parsed.error.issues.find((i) => i.path[0] !== "depositPercent")?.path[0];
      // Name the box: with one box right and one empty, a bare "Giá phải từ…" points nowhere.
      setError(rateField ? `${RATE_MESSAGE} Kiểm tra ô “${rateField === "weekendRate" ? "Giá cuối tuần (T6, T7)" : "Giá ngày thường"}”.` : PERCENT_MESSAGE);
      return;
    }
    setError(null);
    setBusy(true);
    try {
      const out = await putPricing(api, propertyId, parsed.data);
      setSavedAt(formatVnTime(out.updatedAt));
      onSaved(parsed.data);
    } catch (e: unknown) {
      setError(adminErrorMessage(e, "Lưu thất bại. Vui lòng thử lại."));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form className="space-y-3" onSubmit={(e) => { e.preventDefault(); void save(); }}>
      <div className="grid gap-4 sm:grid-cols-3">
        <div className="space-y-1">
          <label className={label} htmlFor="weekday">Giá ngày thường (VND/phòng/đêm)</label>
          <MoneyField id="weekday" className={field} value={weekday} onChange={setWeekday} />
        </div>
        <div className="space-y-1">
          <label className={label} htmlFor="weekend">Giá cuối tuần (T6, T7)</label>
          <MoneyField id="weekend" className={field} value={weekend} onChange={setWeekend} />
        </div>
        <div className="space-y-1">
          <label className={label} htmlFor="percent">Cọc (%)</label>
          <input id="percent" inputMode="numeric" className={field} value={percent} aria-describedby="deposit-example" onChange={(e) => setPercent(e.target.value)} />
        </div>
      </div>
      <p id="deposit-example" className={HINT}>{depositExample(weekday, percent) ?? "Nhập giá ngày thường và phần trăm cọc để xem số tiền khách phải cọc."}</p>
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      {savedAt ? <p role="status" className="font-semibold text-emerald-800">Đã lưu lúc {savedAt}.</p> : null}
      <button type="submit" disabled={busy} className={BUTTON_PRIMARY}>{busy ? "Đang lưu..." : "Lưu giá"}</button>
    </form>
  );
}
