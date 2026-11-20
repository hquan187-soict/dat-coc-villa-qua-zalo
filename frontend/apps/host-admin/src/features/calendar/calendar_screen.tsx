"use client";
/** Host calendar: pick a property, 14 nights per page (rooms × nights), link to its pricing. */
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { getAvailability, listProperties, type ApiClient, type Availability, type Property } from "@villasync/api-contract";
import { formatNightLabel } from "@villasync/vi-format";
import { adminErrorMessage } from "../shared/admin_error_message";
import { BUTTON_OUTLINE, FIELD_INLINE, TEXT_ACTION } from "../shared/control_classes";
import { HostReadinessBar } from "../shared/host_readiness_bar";
import { ListEmpty, ListError, ListLoading } from "../shared/list_states";
import { AvailabilityTable } from "./availability_table";

const WINDOW = 14;
const plus = (day: string, n: number) => new Date(Date.parse(`${day}T00:00:00Z`) + n * 86_400_000).toISOString().slice(0, 10);

/** The line under the title: free rooms on the first night shown, then how many nights are full. */
function Summary({ a }: { a: Availability }) {
  const first = a.nights[0];
  if (!first) return null;
  const freeOn = (n: Availability["nights"][number]) => a.allowedRooms.filter((r) => !n.bookedRooms.includes(r) && !n.heldRooms.includes(r)).length;
  const full = a.nights.filter((n) => freeOn(n) === 0).length;
  return (
    <p className="text-slate-700">
      <span className="font-semibold text-slate-900">{formatNightLabel(first.night)}: còn {freeOn(first)}/{a.allowedRooms.length} phòng trống.</span>
      {full > 0 ? ` ${full} trong ${a.nights.length} đêm này đã kín phòng.` : null}
    </p>
  );
}

export function CalendarScreen({ api, today }: { api: ApiClient; today: string }) {
  const [properties, setProperties] = useState<Property[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [selected, setSelected] = useState<Property | null>(null);
  const [from, setFrom] = useState(today);
  const [availability, setAvailability] = useState<Availability | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);
  const fail = useCallback((e: unknown) => setError(adminErrorMessage(e, "Không tải được lịch căn. Vui lòng thử lại.")), []);

  useEffect(() => {
    let cancelled = false;
    listProperties(api).then((list) => {
      if (cancelled) return;
      setProperties(list);
      setLoaded(true);
      setSelected((s) => s ?? list[0] ?? null);
    }).catch((e) => { if (!cancelled) fail(e); });
    return () => { cancelled = true; };
  }, [api, fail, reload]);

  useEffect(() => {
    if (!selected) return;
    let cancelled = false;
    getAvailability(api, selected.id, from, plus(from, WINDOW)).then((a) => !cancelled && setAvailability(a)).catch((e) => { if (!cancelled) fail(e); });
    return () => {
      cancelled = true;
    };
  }, [api, selected, from, fail, reload]);

  const current = availability && selected && availability.propertyId === selected.id ? availability : null;
  const stale = current !== null && current.from !== from;
  const retry = () => { setError(null); setReload((n) => n + 1); };
  return (
    <section className="space-y-5">
      <div className="space-y-1">
        <h1 className="text-2xl font-bold">Lịch căn</h1>
        {current ? <Summary a={current} /> : null}
      </div>
      <HostReadinessBar api={api} properties={properties} />
      {error ? <ListError message={error} onRetry={retry} /> : null}
      {!loaded && !error ? <ListLoading rows={4} /> : null}
      {loaded && properties.length === 0 && !error ? <ListEmpty>Chưa có căn nào. Thêm căn ở mục Thiết lập → Căn hộ trước.</ListEmpty> : null}
      {properties.length > 0 ? (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-3">
            <label className="font-semibold" htmlFor="property">Căn</label>
            <select id="property" className={FIELD_INLINE} value={selected?.id ?? ""}
              onChange={(e) => setSelected(properties.find((p) => p.id === Number(e.target.value)) ?? null)}>
              {properties.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
            {selected ? <Link className={TEXT_ACTION} href={`/properties/${selected.id}/pricing`}>Giá &amp; giá theo ngày</Link> : null}
          </div>
          <div className="flex flex-wrap gap-2">
            {from > today ? <button type="button" className={BUTTON_OUTLINE} onClick={() => setFrom(today)}>Hôm nay</button> : null}
            <button type="button" className={BUTTON_OUTLINE} disabled={from <= today} onClick={() => setFrom(plus(from, -WINDOW))}>‹ 14 đêm trước</button>
            <button type="button" className={BUTTON_OUTLINE} onClick={() => setFrom(plus(from, WINDOW))}>14 đêm sau ›</button>
          </div>
        </div>
      ) : null}
      {!current && !error && selected ? <ListLoading rows={4} /> : null}
      {current && selected ? (
        <div className={stale ? "opacity-60 transition-opacity" : undefined} aria-busy={stale || undefined}>
          <AvailabilityTable availability={current} roomCount={selected.roomCount} />
        </div>
      ) : null}
    </section>
  );
}
