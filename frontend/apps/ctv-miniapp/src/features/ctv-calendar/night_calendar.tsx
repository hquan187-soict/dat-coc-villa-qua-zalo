/**
 * The night ledger: one row per night, the free-room count as the row's one key figure (ink,
 * tabular, the one hue when the night is picked); held and booked stay grey behind it. Tap = choose
 * the stay range (first tap start, second tap last night). A night with nothing free is disabled and
 * says "Hết phòng", so a full night is never a red row you can still tap. Colour is never alone.
 */
import type { Availability } from "@villasync/api-contract";
import { freeRoomsOnNight, type NightRange } from "./night_selection";
import { formatNightLabel } from "@villasync/vi-format";

interface Props {
  availability: Availability;
  range: NightRange | null;
  onTapNight: (night: string) => void;
}

export function NightCalendar({ availability, range, onTapNight }: Props) {
  return (
    <ul className="ctv-nights" aria-label="Lịch theo đêm">
      {availability.nights.map((n) => {
        const booked = n.bookedRooms.length;
        const held = n.heldRooms.filter((r) => !n.bookedRooms.includes(r)).length;
        const free = freeRoomsOnNight(availability, n);
        const selected = range !== null && n.night >= range.first && n.night <= range.last;
        const full = free <= 0;
        return (
          <li key={n.night}>
            <button
              type="button"
              className={`ctv-night${selected ? " ctv-night-selected" : ""}${full ? " ctv-night-full" : ""}`}
              aria-pressed={selected}
              disabled={full}
              onClick={() => onTapNight(n.night)}
            >
              <span className="ctv-night-label">{formatNightLabel(n.night)}</span>
              {full ? (
                <span className="ctv-pill ctv-pill-neg">Hết phòng</span>
              ) : (
                <span className="ctv-night-counts">
                  Trống <b className="ctv-free">{free}</b> · Giữ {held} · Đặt {booked}
                </span>
              )}
            </button>
          </li>
        );
      })}
    </ul>
  );
}
