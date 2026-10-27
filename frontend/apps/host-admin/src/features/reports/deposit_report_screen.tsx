"use client";
/** Deposit report: date filter (Vietnam days, inclusive), keyset "Tải thêm" via nextCursor. */
import { useCallback, useEffect, useState } from "react";
import { ApiError, getDepositReport, type ApiClient, type DepositRow } from "@villasync/api-contract";
import { DepositTable } from "./deposit_table";

const PAGE = 50;
const field = "rounded-lg border border-slate-400 px-3 py-2";

export function DepositReportScreen({ api, today }: { api: ApiClient; today: string }) {
  const [from, setFrom] = useState(`${today.slice(0, 8)}01`);
  const [to, setTo] = useState(today);
  const [rows, setRows] = useState<DepositRow[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const load = useCallback(
    async (q: { from: string; to: string }, after: string | null) => {
      setLoading(true);
      setError(null);
      try {
        const page = await getDepositReport(api, { ...q, limit: PAGE, ...(after ? { cursor: after } : {}) });
        setRows((prev) => (after ? [...prev, ...page.items] : page.items));
        setCursor(page.nextCursor);
      } catch (e: unknown) {
        setError(`Không tải được báo cáo (mã: ${e instanceof ApiError ? e.code : "network"}).`);
      } finally {
        setLoading(false);
      }
    },
    [api],
  );

  // The filter actually applied: "Tải thêm" pages through it even if the inputs were edited since.
  const [applied, setApplied] = useState({ from, to });
  useEffect(() => {
    void load(applied, null);
  }, [load, applied]);

  return (
    <section className="space-y-4">
      <h1 className="text-2xl font-bold">Báo cáo cọc</h1>
      <form className="flex flex-wrap items-end gap-3" onSubmit={(e) => { e.preventDefault(); setApplied({ from, to }); }}>
        <label className="flex flex-col font-semibold">Từ ngày<input type="date" className={field} value={from} onChange={(e) => setFrom(e.target.value)} /></label>
        <label className="flex flex-col font-semibold">Đến ngày<input type="date" className={field} value={to} max={today} onChange={(e) => setTo(e.target.value)} /></label>
        <button type="submit" className="rounded-lg bg-emerald-800 px-5 py-2 font-semibold text-white">Lọc</button>
      </form>
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      {!loading && rows.length === 0 && !error ? <p>Không có lượt giữ căn nào trong khoảng ngày này.</p> : <DepositTable rows={rows} />}
      {cursor ? (
        <button type="button" disabled={loading} onClick={() => void load(applied, cursor)} className="rounded-lg border border-emerald-800 px-5 py-2 font-semibold text-emerald-800">
          Tải thêm
        </button>
      ) : null}
    </section>
  );
}
