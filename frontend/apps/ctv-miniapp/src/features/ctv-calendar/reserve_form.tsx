/** Stay summary + the "Giữ căn" action pinned in the thumb zone; errors with retry. */
import { Button } from "zmp-ui";
import { useThumbBarHeight } from "../../use_navbar_height";
import { reserveErrorMessage } from "./reserve_errors";
import type { ReserveState } from "./use_reserve";
import { formatNightLabel } from "@villasync/vi-format";

interface Props {
  guestName: string;
  pendingNight: string | null;
  summary: { checkIn: string; checkOut: string; rooms: number[] } | null;
  state: ReserveState;
  onReserve: () => void;
  onRetry: () => void;
}

/** Nights in a half-open stay [checkIn, checkOut): the figure a CTV reads back to the guest. */
function nightsBetween(checkIn: string, checkOut: string): number {
  return Math.round((Date.parse(`${checkOut}T00:00:00Z`) - Date.parse(`${checkIn}T00:00:00Z`)) / 86_400_000);
}

export function ReserveForm({ guestName, pendingNight, summary, state, onReserve, onRetry }: Props) {
  const thumbRef = useThumbBarHeight();
  const submitting = state.phase === "submitting";
  const canReserve = summary !== null && summary.rooms.length > 0 && guestName.trim() !== "" && !submitting;
  const missingHint = summary === null
    ? null
    : summary.rooms.length === 0
      ? "Chọn ít nhất 1 phòng ở trên."
      : guestName.trim() === ""
        ? "Nhập tên khách ở trên để giữ căn."
        : null;
  return (
    <div className="ctv-thumb-bar" ref={thumbRef}>
      {summary ? (
        <div className="ctv-summary">
          <span className="ctv-summary-key">
            <b className="ctv-free">{nightsBetween(summary.checkIn, summary.checkOut)}</b> đêm ·{" "}
            <b className={summary.rooms.length > 0 ? "ctv-free" : "ctv-zero"}>{summary.rooms.length}</b> phòng
          </span>
          <span className="ctv-summary-dates">
            Nhận {formatNightLabel(summary.checkIn)} → Trả {formatNightLabel(summary.checkOut)}
          </span>
          {missingHint ? <span className="ctv-summary-dates">{missingHint}</span> : null}
        </div>
      ) : pendingNight ? (
        <p className="ctv-summary">Đã chọn nhận {formatNightLabel(pendingNight)} — chạm lại đêm này để giữ 1 đêm, hoặc chạm đêm cuối.</p>
      ) : (
        <p className="ctv-summary">Chạm đêm nhận phòng rồi đêm cuối.</p>
      )}
      {state.phase === "failed" ? (
        <div role="alert" className="ctv-error">
          {reserveErrorMessage(state.code)}
        </div>
      ) : null}
      {state.phase === "failed" && state.retryable ? (
        <Button fullWidth size="large" disabled={submitting} onClick={onRetry}>
          Thử lại
        </Button>
      ) : (
        <Button fullWidth size="large" loading={submitting} disabled={!canReserve} onClick={onReserve}>
          Giữ căn
        </Button>
      )}
    </div>
  );
}
