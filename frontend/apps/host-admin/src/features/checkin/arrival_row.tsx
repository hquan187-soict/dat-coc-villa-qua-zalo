/**
 * One arriving booking: who, which villa and rooms, how long they stay, then either the check-in
 * time (+ Host overwrite action "Sửa CCCD") or the action.
 */
import type { ApiClient, Arrival } from "@villasync/api-contract";
import { formatDmy, formatVnDateTime } from "@villasync/vi-format";
import { BUTTON_OUTLINE, TAG_OK, TD, TEXT_ACTION } from "../shared/control_classes";
import { CheckinForm } from "./checkin_form";

const DAY_MS = 86_400_000;
const dayMs = (day: string) => Date.parse(`${day}T00:00:00Z`);

export const asDmy = formatDmy;
/** dd/mm for the phone line: the list only spans yesterday..tomorrow, so the year adds nothing there. */
const asDm = (day: string) => asDmy(day).slice(0, 5);

interface Props {
  api: ApiClient;
  arrival: Arrival;
  today?: string;
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
  onDone: () => void;
}

export function ArrivalRow({ api, arrival: a, today, open, onOpen, onClose, onDone }: Props) {
  const stay = `${asDmy(a.checkIn)} → ${asDmy(a.checkOut)}`;
  const nights = Math.round((dayMs(a.checkOut) - dayMs(a.checkIn)) / DAY_MS);
  return (
    <>
      <tr className={open ? "bg-emerald-50" : "border-b border-slate-200"}>
        <td className={TD}>
          <p className="font-semibold">{a.guestName}</p>
          <p className="text-sm text-slate-600">
            {a.propertyName} <span className="whitespace-nowrap">· phòng <span>{a.rooms.map((r) => r + 1).join(", ")}</span></span>
          </p>
          <p className="whitespace-nowrap text-sm tabular-nums text-slate-600 sm:hidden">{asDm(a.checkIn)} → {asDm(a.checkOut)} · {nights} đêm</p>
        </td>
        <td className={`${TD} hidden tabular-nums sm:table-cell`}>
          <p>{stay}</p>
          <p className="text-sm text-slate-600">{nights} đêm</p>
        </td>
        <td className={TD}>
          {open ? (
            <p className="flex h-11 items-center text-slate-700">Đang nhập</p>
          ) : a.checkedInAt ? (
            <div className="space-y-1">
              <span className={TAG_OK}>Đã check-in</span>
              <p className="text-sm tabular-nums text-slate-600">{formatVnDateTime(a.checkedInAt)}</p>
              <button type="button" onClick={onOpen} className={TEXT_ACTION}>Sửa CCCD</button>
            </div>
          ) : (
            <button type="button" onClick={onOpen} className={BUTTON_OUTLINE}>Check-in</button>
          )}
        </td>
      </tr>
      {open ? (
        <tr className="border-b border-slate-200 bg-emerald-50">
          <td colSpan={3} className="px-3 pb-4">
            <CheckinForm api={api} bookingId={a.bookingId} guestName={a.guestName} today={today} onDone={onDone} onCancel={onClose} />
          </td>
        </tr>
      ) : null}
    </>
  );
}
