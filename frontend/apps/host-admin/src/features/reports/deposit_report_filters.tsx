/** Summary, stay-filter banner, and date-range filter controls for DepositReportScreen. */
import type { DepositRow } from "@villasync/api-contract";
import { formatDmy } from "@villasync/vi-format";
import { BUTTON_OUTLINE, BUTTON_PRIMARY, BUTTON_QUIET, BUTTON_TOGGLE_ON, LABEL } from "../shared/control_classes";
import { DateField } from "../shared/date_field";

export type AppliedDepositFilter =
  | { kind: "stay"; stay: string; propertyId?: number }
  | { kind: "range"; from: string; to: string };

export function shiftDay(day: string, delta: number): string {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + delta);
  return d.toISOString().slice(0, 10);
}

export function DepositSummary({ rows, more }: { rows: DepositRow[]; more: boolean }) {
  const late = rows.filter((r) => r.paymentFlag === "LATE_PAYMENT").length;
  const over = rows.filter((r) => r.paymentFlag === "OVERPAID").length;
  const unavail = rows.filter((r) => r.paymentFlag === "ROOM_UNAVAILABLE").length;
  const parts = [
    late > 0 ? `${late} tiền về trễ` : "",
    over > 0 ? `${over} chuyển thừa` : "",
    unavail > 0 ? `${unavail} trùng phòng` : "",
  ].filter(Boolean);
  const total = late + over + unavail;
  return (
    <p className="text-slate-700">
      Đang hiện {rows.length} lượt giữ căn{more ? " (còn nữa)" : ""}.
      {parts.length > 0 ? <span className="font-semibold text-slate-900"> {total} lượt cần xem: {parts.join(", ")}.</span> : null}
    </p>
  );
}

interface ControlsProps {
  today: string;
  from: string;
  to: string;
  applied: AppliedDepositFilter;
  onlyFlagged: boolean;
  flaggedCount: number;
  badRange: boolean;
  onFromChange: (iso: string) => void;
  onToChange: (iso: string) => void;
  onSubmitRange: () => void;
  onApplyPreset: (from: string, to: string) => void;
  onClearStay: () => void;
  onToggleFlagged: () => void;
}

export function DepositFilterControls(p: ControlsProps) {
  return (
    <div className="space-y-3">
      {p.applied.kind === "stay" ? (
        <div role="status" className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-emerald-300 bg-emerald-50 px-4 py-2 text-sm text-emerald-950">
          <span className="font-semibold">Đang lọc các lượt giữ/đặt có đêm ở {formatDmy(p.applied.stay)}</span>
          <button type="button" onClick={p.onClearStay} className={BUTTON_OUTLINE}>Xem theo ngày tạo</button>
        </div>
      ) : null}
      <form className="space-y-2" onSubmit={(e) => { e.preventDefault(); p.onSubmitRange(); }}>
        <div className="flex flex-wrap items-end gap-3">
          <label className={`${LABEL} min-w-36 flex-1 sm:w-44 sm:flex-none`}>
            Từ ngày
            <DateField value={p.from} onChange={p.onFromChange} />
          </label>
          <label className={`${LABEL} min-w-36 flex-1 sm:w-44 sm:flex-none`}>
            Đến ngày
            <DateField value={p.to} max={p.today} onChange={p.onToChange} />
          </label>
          <button type="submit" className={BUTTON_PRIMARY}>Lọc</button>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button type="button" onClick={() => p.onApplyPreset(p.today, p.today)} className={BUTTON_QUIET}>Hôm nay</button>
          <button type="button" onClick={() => p.onApplyPreset(shiftDay(p.today, -6), p.today)} className={BUTTON_QUIET}>7 ngày</button>
          <button type="button" onClick={() => p.onApplyPreset(`${p.today.slice(0, 8)}01`, p.today)} className={BUTTON_QUIET}>Tháng này</button>
          <button type="button" aria-pressed={p.onlyFlagged} onClick={p.onToggleFlagged} className={p.onlyFlagged ? BUTTON_TOGGLE_ON : BUTTON_OUTLINE}>
            Cần xem ({p.flaggedCount})
          </button>
        </div>
      </form>
    </div>
  );
}
