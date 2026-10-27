"use client";
/** Base rates + deposit %; validated with the contract schema (= DB CHECK) before any request. */
import { useState } from "react";
import { ApiError, pricingInputSchema, putPricing, type ApiClient } from "@villasync/api-contract";
import { formatVnTime } from "@villasync/vi-format";
import { PERCENT_MESSAGE, RATE_MESSAGE, parseVnd } from "./money_input";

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

const field = "w-full rounded-lg border border-slate-400 px-3 py-2 text-lg";

export function PricingForm({ api, propertyId, initial, onSaved }: Props) {
  const [weekday, setWeekday] = useState(initial ? String(initial.weekdayRate) : "");
  const [weekend, setWeekend] = useState(initial ? String(initial.weekendRate) : "");
  const [percent, setPercent] = useState(initial ? String(initial.depositPercent) : "");
  const [error, setError] = useState<string | null>(null);
  const [savedAt, setSavedAt] = useState<string | null>(null);

  const save = async () => {
    setSavedAt(null);
    const parsed = pricingInputSchema.safeParse({ weekdayRate: parseVnd(weekday), weekendRate: parseVnd(weekend), depositPercent: Number(percent === "" ? Number.NaN : percent) });
    if (!parsed.success) {
      const rateIssue = parsed.error.issues.some((i) => i.path[0] !== "depositPercent");
      setError(rateIssue ? RATE_MESSAGE : PERCENT_MESSAGE);
      return;
    }
    setError(null);
    try {
      const out = await putPricing(api, propertyId, parsed.data);
      setSavedAt(formatVnTime(out.updatedAt));
      onSaved(parsed.data);
    } catch (e: unknown) {
      setError(`Lưu thất bại (mã: ${e instanceof ApiError ? e.code : "network"}).`);
    }
  };

  return (
    <form className="space-y-3" onSubmit={(e) => { e.preventDefault(); void save(); }}>
      <label className="block font-semibold" htmlFor="weekday">Giá ngày thường (VND/phòng/đêm)</label>
      <input id="weekday" inputMode="numeric" className={field} value={weekday} onChange={(e) => setWeekday(e.target.value)} />
      <label className="block font-semibold" htmlFor="weekend">Giá cuối tuần (T6, T7)</label>
      <input id="weekend" inputMode="numeric" className={field} value={weekend} onChange={(e) => setWeekend(e.target.value)} />
      <label className="block font-semibold" htmlFor="percent">Cọc (%)</label>
      <input id="percent" inputMode="numeric" className={field} value={percent} onChange={(e) => setPercent(e.target.value)} />
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      {savedAt ? <p role="status" className="font-semibold text-emerald-800">Đã lưu lúc {savedAt}.</p> : null}
      <button type="submit" className="rounded-lg bg-emerald-800 px-5 py-3 text-lg font-semibold text-white">Lưu giá</button>
    </form>
  );
}
