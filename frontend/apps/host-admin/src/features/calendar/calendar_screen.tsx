"use client";
/** Host calendar: pick a property, 14 nights per page (rooms × nights), link to its pricing. */
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { ApiError, getAvailability, listProperties, type ApiClient, type Availability, type Property } from "@villasync/api-contract";
import { AvailabilityTable } from "./availability_table";

const WINDOW = 14;
const plus = (day: string, n: number) => new Date(Date.parse(`${day}T00:00:00Z`) + n * 86_400_000).toISOString().slice(0, 10);
const btn = "rounded-lg border border-emerald-800 px-4 py-2 font-semibold text-emerald-800 disabled:opacity-40";

export function CalendarScreen({ api, today }: { api: ApiClient; today: string }) {
  const [properties, setProperties] = useState<Property[]>([]);
  const [selected, setSelected] = useState<Property | null>(null);
  const [from, setFrom] = useState(today);
  const [availability, setAvailability] = useState<Availability | null>(null);
  const [error, setError] = useState<string | null>(null);
  const fail = useCallback((e: unknown) => setError(`Không tải được dữ liệu (mã: ${e instanceof ApiError ? e.code : "network"}).`), []);

  useEffect(() => {
    listProperties(api).then((list) => {
      setProperties(list);
      setSelected((s) => s ?? list[0] ?? null);
    }).catch(fail);
  }, [api, fail]);

  useEffect(() => {
    if (!selected) return;
    let cancelled = false;
    getAvailability(api, selected.id, from, plus(from, WINDOW)).then((a) => !cancelled && setAvailability(a)).catch(fail);
    return () => {
      cancelled = true;
    };
  }, [api, selected, from, fail]);

  return (
    <section className="space-y-4">
      <h1 className="text-2xl font-bold">Lịch căn</h1>
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      <div className="flex flex-wrap items-center gap-3">
        <label className="font-semibold" htmlFor="property">Căn</label>
        <select id="property" className="rounded-lg border border-slate-400 px-3 py-2" value={selected?.id ?? ""}
          onChange={(e) => setSelected(properties.find((p) => p.id === Number(e.target.value)) ?? null)}>
          {properties.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
        </select>
        {selected ? <Link className="font-semibold text-emerald-800 underline" href={`/properties/${selected.id}/pricing`}>Giá &amp; giá theo ngày</Link> : null}
      </div>
      <div className="flex gap-2">
        <button type="button" className={btn} disabled={from <= today} onClick={() => setFrom(plus(from, -WINDOW))}>‹ 14 đêm trước</button>
        <button type="button" className={btn} onClick={() => setFrom(plus(from, WINDOW))}>14 đêm sau ›</button>
      </div>
      {availability && selected ? <AvailabilityTable availability={availability} roomCount={selected.roomCount} /> : null}
    </section>
  );
}
