"use client";
/** One rate for a night range (≤ 90 nights, today..+730) sent as a single batch upsert. */
import { useState } from "react";
import { ApiError, MAX_OVERRIDES, overridesInputSchema, putRateOverrides, type ApiClient } from "@villasync/api-contract";
import { RATE_MESSAGE, parseVnd } from "./money_input";

interface Props {
  api: ApiClient;
  propertyId: number;
  /** Vietnam calendar day YYYY-MM-DD. */
  today: string;
  onSaved: () => void;
}

const DAY_MS = 86_400_000;
const field = "w-full rounded-lg border border-slate-400 px-3 py-2 text-lg";

function nightsBetween(from: string, to: string): string[] | string {
  const a = Date.parse(`${from}T00:00:00Z`);
  const b = Date.parse(`${to}T00:00:00Z`);
  if (!Number.isFinite(a) || !Number.isFinite(b)) return "Chọn đủ Từ đêm và Đến đêm.";
  if (b < a) return "Đến đêm phải bằng hoặc sau Từ đêm.";
  if ((b - a) / DAY_MS + 1 > MAX_OVERRIDES) return `Tối đa ${MAX_OVERRIDES} đêm mỗi lần lưu.`;
  return Array.from({ length: (b - a) / DAY_MS + 1 }, (_, i) => new Date(a + i * DAY_MS).toISOString().slice(0, 10));
}

export function OverrideForm({ api, propertyId, today, onSaved }: Props) {
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [rate, setRate] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<number | null>(null);

  const save = async () => {
    setDone(null);
    const nights = nightsBetween(from, to);
    if (typeof nights === "string") return setError(nights);
    const parsed = overridesInputSchema(today).safeParse({ overrides: nights.map((night) => ({ night, rate: parseVnd(rate) })) });
    if (!parsed.success) {
      const rangeIssue = parsed.error.issues.some((i) => i.message === "night_range");
      return setError(rangeIssue ? "Đêm phải từ hôm nay đến tối đa 730 ngày tới." : RATE_MESSAGE);
    }
    setError(null);
    try {
      setDone(await putRateOverrides(api, propertyId, parsed.data, today));
      onSaved();
    } catch (e: unknown) {
      setError(`Lưu thất bại (mã: ${e instanceof ApiError ? e.code : "network"}).`);
    }
  };

  return (
    <form className="space-y-3" onSubmit={(e) => { e.preventDefault(); void save(); }}>
      <label className="block font-semibold" htmlFor="ov-from">Từ đêm</label>
      <input id="ov-from" type="date" min={today} className={field} value={from} onChange={(e) => setFrom(e.target.value)} />
      <label className="block font-semibold" htmlFor="ov-to">Đến đêm</label>
      <input id="ov-to" type="date" min={from || today} className={field} value={to} onChange={(e) => setTo(e.target.value)} />
      <label className="block font-semibold" htmlFor="ov-rate">Giá riêng (VND)</label>
      <input id="ov-rate" inputMode="numeric" className={field} value={rate} onChange={(e) => setRate(e.target.value)} />
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      {done !== null ? <p role="status" className="font-semibold text-emerald-800">Đã lưu {done} đêm.</p> : null}
      <button type="submit" className="rounded-lg bg-emerald-800 px-5 py-3 text-lg font-semibold text-white">Lưu giá theo ngày</button>
    </form>
  );
}
