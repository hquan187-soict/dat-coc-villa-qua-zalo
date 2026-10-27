/** Rooms × nights grid; every cell carries text (Đặt / Giữ / Trống / Không bán), not colour alone. */
import type { Availability } from "@villasync/api-contract";
import { formatNightLabel } from "@villasync/vi-format";

const CELL = {
  booked: { text: "Đặt", cls: "bg-red-100 text-red-900 font-semibold" },
  held: { text: "Giữ", cls: "bg-amber-100 text-amber-900 font-semibold" },
  free: { text: "Trống", cls: "bg-emerald-50 text-emerald-900" },
  closed: { text: "Không bán", cls: "bg-slate-100 text-slate-500" },
} as const;

export function AvailabilityTable({ availability, roomCount }: { availability: Availability; roomCount: number }) {
  const rooms = Array.from({ length: roomCount }, (_, i) => i);
  return (
    <div className="overflow-x-auto">
      <table className="min-w-full border-collapse text-center">
        <thead>
          <tr className="bg-slate-100">
            <th className="px-3 py-2 text-left">Đêm</th>
            {rooms.map((r) => <th key={r} className="px-3 py-2">{`Phòng ${r + 1}`}</th>)}
          </tr>
        </thead>
        <tbody>
          {availability.nights.map((n) => (
            <tr key={n.night} className="border-b border-slate-200">
              <th scope="row" className="px-3 py-2 text-left whitespace-nowrap">{formatNightLabel(n.night)}</th>
              {rooms.map((r) => {
                const state = n.bookedRooms.includes(r) ? "booked" : n.heldRooms.includes(r) ? "held"
                  : availability.allowedRooms.includes(r) ? "free" : "closed";
                return <td key={r} className={`px-3 py-2 ${CELL[state].cls}`}>{CELL[state].text}</td>;
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
