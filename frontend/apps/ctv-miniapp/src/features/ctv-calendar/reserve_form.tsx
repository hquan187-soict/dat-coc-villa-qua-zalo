/** Guest name + stay summary + the "Giữ căn" action pinned in the thumb zone; errors with retry. */
import { Button, Input } from "zmp-ui";
import { reserveErrorMessage } from "./reserve_errors";
import type { ReserveState } from "./use_reserve";
import { formatNightLabel } from "@villasync/vi-format";

interface Props {
  guestName: string;
  onGuestName: (v: string) => void;
  summary: { checkIn: string; checkOut: string; rooms: number[] } | null;
  state: ReserveState;
  onReserve: () => void;
  onRetry: () => void;
}

export function ReserveForm({ guestName, onGuestName, summary, state, onReserve, onRetry }: Props) {
  const submitting = state.phase === "submitting";
  const canReserve = summary !== null && summary.rooms.length > 0 && guestName.trim() !== "" && !submitting;
  return (
    <div className="ctv-thumb-bar">
      {summary ? (
        <p className="ctv-summary">
          {formatNightLabel(summary.checkIn)} → {formatNightLabel(summary.checkOut)} · {summary.rooms.length} phòng
        </p>
      ) : (
        <p className="ctv-summary">Chạm đêm nhận phòng rồi đêm cuối.</p>
      )}
      <Input label="Tên khách" aria-label="Tên khách" value={guestName} maxLength={100} onChange={(e) => onGuestName(e.target.value)} />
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
