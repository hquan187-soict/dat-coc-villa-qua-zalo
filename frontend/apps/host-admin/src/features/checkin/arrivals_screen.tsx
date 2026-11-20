"use client";
/**
 * Arrivals for one day + per-row zero-image check-in, with the residence-report export beside
 * the list. Date bounded [yesterday, tomorrow]. Bookings still waiting are listed first.
 */
import { useEffect, useRef, useState } from "react";
import { listArrivals, type ApiClient, type Arrival } from "@villasync/api-contract";
import { adminErrorMessage } from "../shared/admin_error_message";
import { FIELD, TH } from "../shared/control_classes";
import { ListEmpty, ListError, ListLoading } from "../shared/list_states";
import { useQueryParams } from "../shared/use_query_params";
import { ArrivalRow, asDmy } from "./arrival_row";
import { AsmExportButton } from "./asm_export_button";

const plus = (day: string, n: number) => new Date(Date.parse(`${day}T00:00:00Z`) + n * 86_400_000).toISOString().slice(0, 10);
const waitingFirst = (list: Arrival[]) => [...list].sort((x, y) => Number(x.checkedInAt !== null) - Number(y.checkedInAt !== null));

function parseQueryDate(sp: URLSearchParams, today: string): string {
  const d = sp.get("date");
  const valid = [plus(today, -1), today, plus(today, 1)];
  return d && valid.includes(d) ? d : today;
}

/** The line under the title: the answer to "who is still waiting?", counted from the rows shown. */
function Summary({ arrivals }: { arrivals: Arrival[] }) {
  const total = arrivals.length;
  const waiting = arrivals.filter((a) => a.checkedInAt === null).length;
  if (waiting === 0) return <p className="text-slate-700">{total}/{total} booking đã check-in.</p>;
  return <p className="font-semibold">Còn {waiting}/{total} booking chưa check-in.</p>;
}

export function ArrivalsScreen({ api, today }: { api: ApiClient; today: string }) {
  const sp = useQueryParams();
  const queryKey = sp.toString();
  const [date, setDate] = useState(() => parseQueryDate(sp, today));
  const [query, setQuery] = useState("");
  const [arrivals, setArrivals] = useState<Arrival[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);
  const [openId, setOpenId] = useState<number | null>(null);

  const prevQueryKey = useRef(queryKey);
  useEffect(() => {
    if (prevQueryKey.current === queryKey) return;
    prevQueryKey.current = queryKey;
    setDate(parseQueryDate(new URLSearchParams(queryKey), today));
  }, [queryKey, today]);

  useEffect(() => {
    let cancelled = false;
    setArrivals(null);
    listArrivals(api, date)
      .then((list) => !cancelled && setArrivals(list))
      .catch((e: unknown) => !cancelled && setError(adminErrorMessage(e, "Không tải được danh sách khách đến.")));
    return () => { cancelled = true; };
  }, [api, date, reload]);

  const done = () => { setOpenId(null); setReload((n) => n + 1); };
  const retry = () => { setError(null); setReload((n) => n + 1); };
  const tab = (d: string, label: string) => (
    <button type="button" aria-pressed={d === date} onClick={() => {
      setError(null); setOpenId(null); setDate(d);
      // Drop a deep-link ?date= once the Host picks a tab, so a reload never reopens a stale day.
      if (window.location.search) window.history.replaceState(null, "", window.location.pathname);
    }}
      className={`-mb-px h-11 whitespace-nowrap border-b-2 px-4 font-semibold focus-visible:outline-2 focus-visible:outline-emerald-700 ${d === date ? "border-emerald-800 text-slate-900" : "border-transparent text-slate-600 hover:text-slate-900"}`}>
      {label}
    </button>
  );

  return (
    <section className="space-y-5">
      <div className="space-y-1">
        <h1 className="text-2xl font-bold">Khách đến — check-in</h1>
        {arrivals && arrivals.length > 0 ? <Summary arrivals={arrivals} /> : null}
      </div>
      <div className="grid gap-8 lg:grid-cols-3 lg:items-start">
        <div className="space-y-4 lg:col-span-2">
          <div className="flex items-end justify-between gap-3 border-b border-slate-300">
            <div className="flex">
              {tab(plus(today, -1), "Hôm qua")}
              {tab(today, "Hôm nay")}
              {tab(plus(today, 1), "Ngày mai")}
            </div>
            <p className="hidden pb-2 text-sm tabular-nums text-slate-600 sm:block">Ngày {asDmy(date)}</p>
          </div>
          {error ? <ListError message={error} onRetry={retry} /> : null}
          {!arrivals && !error ? <ListLoading /> : null}
          {arrivals && arrivals.length === 0 ? <ListEmpty>Không có khách đến ngày {asDmy(date)}.</ListEmpty> : null}
          {arrivals && arrivals.length > 0 ? (() => {
            const q = query.trim().toLowerCase();
            const filtered = q ? arrivals.filter((a) => a.guestName.toLowerCase().includes(q) || a.propertyName.toLowerCase().includes(q)) : arrivals;
            return (
              <>
                <input type="search" aria-label="Tìm khách hoặc căn" placeholder="Tìm khách hoặc căn…" value={query}
                  onChange={(e) => setQuery(e.target.value)} className={`${FIELD} placeholder:text-slate-600`} />
                {filtered.length === 0 ? <ListEmpty>Không có khách khớp “{query.trim()}”.</ListEmpty> : (
                  <div className="overflow-x-auto">
                    <table className="min-w-full border-collapse">
                      <thead>
                        <tr className="border-b border-slate-200">
                          <th className={TH}>Khách</th>
                          <th className={`${TH} hidden sm:table-cell`}>Lưu trú</th>
                          <th className={TH}>Trạng thái</th>
                        </tr>
                      </thead>
                      <tbody>
                        {waitingFirst(filtered).map((a) => (
                          <ArrivalRow
                            key={a.bookingId}
                            api={api}
                            arrival={a}
                            today={today}
                            open={openId === a.bookingId}
                            onOpen={() => setOpenId(a.bookingId)}
                            onClose={() => setOpenId(null)}
                            onDone={done}
                          />
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </>
            );
          })() : null}
        </div>
        <AsmExportButton api={api} defaultDay={today} />
      </div>
    </section>
  );
}
