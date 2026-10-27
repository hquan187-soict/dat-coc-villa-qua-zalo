/**
 * Night list: each row = one night with free/held/booked counts and room dots. Tap = choose the
 * stay range (first tap start, second tap last night). Colours are backed by text (not colour-only).
 */
import type { Availability } from "@villasync/api-contract";
import type { NightRange } from "./night_selection";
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
        const free = availability.allowedRooms.length - booked - held;
        const selected = range !== null && n.night >= range.first && n.night <= range.last;
        return (
          <li key={n.night}>
            <button
              type="button"
              className={`ctv-night${selected ? " ctv-night-selected" : ""}${free === 0 ? " ctv-night-full" : ""}`}
              aria-pressed={selected}
              onClick={() => onTapNight(n.night)}
            >
              <span className="ctv-night-label">{formatNightLabel(n.night)}</span>
              <span className="ctv-night-counts">
                Trống {free} · Giữ {held} · Đặt {booked}
              </span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}
