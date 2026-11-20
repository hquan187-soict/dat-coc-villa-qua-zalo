"use client";
/** Deposit report: created-date or stay-night filter, keyset "Tải thêm", and early hold cancellation. */
import { useCallback, useEffect, useRef, useState } from "react";
import { cancelHold, getDepositReport, type ApiClient, type DepositRow } from "@villasync/api-contract";
import { adminErrorMessage } from "../shared/admin_error_message";
import { BUTTON_OUTLINE } from "../shared/control_classes";
import { ListEmpty, ListError, ListLoading } from "../shared/list_states";
import { useQueryParams } from "../shared/use_query_params";
import { DepositFilterControls, DepositSummary, type AppliedDepositFilter } from "./deposit_report_filters";
import { DepositTable, needsRefund } from "./deposit_table";

const PAGE = 50;
const ISO_DAY = /^\d{4}-\d{2}-\d{2}$/;

function parseInitialFilter(sp: URLSearchParams, today: string): { from: string; to: string; applied: AppliedDepositFilter } {
  const defFrom = `${today.slice(0, 8)}01`;
  const stay = sp.get("stay");
  const rawPid = Number(sp.get("propertyId"));
  const propertyId = Number.isSafeInteger(rawPid) && rawPid > 0 ? rawPid : undefined;
  if (stay && ISO_DAY.test(stay)) {
    return { from: defFrom, to: today, applied: { kind: "stay", stay, propertyId } };
  }
  const qFrom = sp.get("from");
  const qTo = sp.get("to");
  if (qFrom && qTo && ISO_DAY.test(qFrom) && ISO_DAY.test(qTo) && qFrom <= qTo) {
    return { from: qFrom, to: qTo, applied: { kind: "range", from: qFrom, to: qTo } };
  }
  return { from: defFrom, to: today, applied: { kind: "range", from: defFrom, to: today } };
}

export function DepositReportScreen({ api, today }: { api: ApiClient; today: string }) {
  const sp = useQueryParams();
  const queryKey = sp.toString();
  const [initial] = useState(() => parseInitialFilter(sp, today));
  const [from, setFrom] = useState(initial.from);
  const [to, setTo] = useState(initial.to);
  const [applied, setApplied] = useState<AppliedDepositFilter>(initial.applied);
  const [onlyFlagged, setOnlyFlagged] = useState(false);
  const [rows, setRows] = useState<DepositRow[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const prevQueryKey = useRef(queryKey);
  useEffect(() => {
    if (prevQueryKey.current === queryKey) return;
    prevQueryKey.current = queryKey;
    const next = parseInitialFilter(new URLSearchParams(queryKey), today);
    setFrom(next.from);
    setTo(next.to);
    setApplied(next.applied);
  }, [queryKey, today]);

  const abortRef = useRef<AbortController | null>(null);
  const seqRef = useRef(0);

  const load = useCallback(async (f: AppliedDepositFilter, after: string | null) => {
    const seq = ++seqRef.current;
    abortRef.current?.abort();
    const ctrl = new AbortController();
    abortRef.current = ctrl;
    setLoading(true);
    setError(null);
    try {
      const query = f.kind === "stay"
        ? { stay: f.stay, ...(f.propertyId ? { propertyId: f.propertyId } : {}) }
        : { from: f.from, to: f.to };
      const page = await getDepositReport(api, { ...query, limit: PAGE, ...(after ? { cursor: after } : {}), signal: ctrl.signal });
      if (seq !== seqRef.current || ctrl.signal.aborted) return;
      setRows((prev) => (after ? [...prev, ...page.items] : page.items));
      setCursor(page.nextCursor);
    } catch (e: unknown) {
      if (seq !== seqRef.current || ctrl.signal.aborted || (e instanceof DOMException && e.name === "AbortError")) return;
      setError(adminErrorMessage(e, "Không tải được báo cáo cọc. Vui lòng thử lại."));
    } finally {
      if (seq === seqRef.current) setLoading(false);
    }
  }, [api]);

  useEffect(() => {
    void load(applied, null);
    return () => { abortRef.current?.abort(); };
  }, [load, applied]);

  const applyRange = (nextFrom: string, nextTo: string) => {
    setFrom(nextFrom);
    setTo(nextTo);
    setApplied({ kind: "range", from: nextFrom, to: nextTo });
  };

  const handleCancelHold = async (holdId: number) => {
    setActionError(null);
    try {
      await cancelHold(api, holdId);
      await load(applied, null);
    } catch (e: unknown) {
      setActionError(adminErrorMessage(e, "Không hủy được lượt giữ căn."));
    }
  };

  const needsReview = (r: DepositRow) => r.paymentFlag !== null || needsRefund(r);
  const flaggedCount = rows.filter(needsReview).length;
  const shown = onlyFlagged ? rows.filter(needsReview) : rows;
  const badRange = !ISO_DAY.test(from) || !ISO_DAY.test(to) || from > to;
  const invertedRange = ISO_DAY.test(from) && ISO_DAY.test(to) && from > to;

  return (
    <section className="space-y-5">
      <div className="space-y-1">
        <h1 className="text-2xl font-bold">Báo cáo cọc</h1>
        {rows.length > 0 ? <DepositSummary rows={rows} more={cursor !== null} /> : null}
      </div>
      <DepositFilterControls
        today={today} from={from} to={to} applied={applied} onlyFlagged={onlyFlagged} flaggedCount={flaggedCount} badRange={badRange}
        onFromChange={setFrom} onToChange={setTo}
        onSubmitRange={() => { if (!badRange) setApplied({ kind: "range", from, to }); }}
        onApplyPreset={applyRange}
        onClearStay={() => setApplied({ kind: "range", from, to })}
        onToggleFlagged={() => setOnlyFlagged((v) => !v)}
      />
      {onlyFlagged && cursor ? (
        <p className="rounded-lg border border-amber-300 bg-amber-50 px-4 py-2 text-sm text-amber-950">
          Đang lọc trên các dòng đã tải; bấm <strong>Tải thêm</strong> ở cuối bảng để kiểm tra các trang sau.
        </p>
      ) : null}
      {flaggedCount > 0 ? (
        <p className="rounded-lg border border-amber-300 bg-amber-50 px-4 py-2 text-sm text-amber-950">
          <strong>Hướng dẫn:</strong> <em>Tiền về trễ</em> = xác minh tiền đã vào STK trước khi xác nhận giữ phòng hoặc hoàn tiền thủ công; <em>Chuyển thừa</em> = đối chiếu sao kê STK để hoàn phần chênh lệch; <em>Trùng phòng</em> = phòng đã có booking khác, cần liên hệ hoàn cọc; <em>Cần hoàn</em> = khách đã chuyển một phần nhưng lượt giữ hết hạn, hoàn lại số đã nhận.
        </p>
      ) : null}
      {invertedRange ? <p role="alert" className="font-semibold text-red-700">Từ ngày phải trước hoặc bằng Đến ngày.</p> : null}
      {actionError ? <p role="alert" className="font-semibold text-red-700">{actionError}</p> : null}
      {error ? <ListError message={error} onRetry={() => void load(applied, null)} /> : null}
      {loading && rows.length === 0 ? <ListLoading /> : null}
      {!loading && shown.length === 0 && !error ? (
        <ListEmpty>{onlyFlagged ? "Không có lượt nào cần xem trong khoảng ngày này." : "Không có lượt giữ căn nào trong khoảng ngày này."}</ListEmpty>
      ) : null}
      {shown.length > 0 ? <DepositTable rows={shown} onCancelHold={handleCancelHold} /> : null}
      {cursor ? (
        <button type="button" disabled={loading} onClick={() => void load(applied, cursor)} className={BUTTON_OUTLINE}>
          Tải thêm
        </button>
      ) : null}
    </section>
  );
}
