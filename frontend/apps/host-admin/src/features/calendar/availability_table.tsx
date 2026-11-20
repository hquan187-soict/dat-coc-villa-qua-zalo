/** Rooms × nights grid; every cell carries text (Đặt / Giữ / Trống / Không bán), not colour alone. */
import { useEffect, useState } from "react";
import Link from "next/link";
import type { Availability } from "@villasync/api-contract";
import { formatNightLabel } from "@villasync/vi-format";
import { TEXT_ACTION } from "../shared/control_classes";

const CELL = {
  booked: { text: "Đặt", cls: "bg-red-100 text-red-900 font-semibold" },
  held: { text: "Giữ", cls: "bg-amber-100 text-amber-900 font-semibold" },
  free: { text: "Trống", cls: "bg-emerald-50 text-emerald-900" },
  closed: { text: "Không bán", cls: "bg-slate-100 text-slate-600" },
} as const;

type Inspected = { night: string; room: number; state: "booked" | "held" } | null;

export function AvailabilityTable({ availability, roomCount }: { availability: Availability; roomCount: number }) {
  const [inspected, setInspected] = useState<Inspected>(null);

  useEffect(() => {
    setInspected(null);
  }, [availability.propertyId, availability.from]);

  const rooms = Array.from({ length: roomCount }, (_, i) => i);
  return (
    <div className="space-y-3">
      <div className="overflow-x-auto">
        <table className="min-w-full border-collapse text-center">
          <thead>
            <tr className="border-b border-slate-200 text-sm text-slate-600">
              <th className="sticky left-0 z-10 bg-white px-3 pb-2 text-left font-normal">Đêm</th>
              {rooms.map((r) => <th key={r} className="px-3 pb-2 font-normal">{`Phòng ${r + 1}`}</th>)}
            </tr>
          </thead>
          <tbody>
            {availability.nights.map((n) => (
              <tr key={n.night} className="border-b border-slate-200">
                <th scope="row" className="sticky left-0 z-10 bg-white px-3 py-2.5 text-left font-semibold whitespace-nowrap tabular-nums">
                  {formatNightLabel(n.night)}
                </th>
                {rooms.map((r) => {
                  const state = n.bookedRooms.includes(r) ? "booked" : n.heldRooms.includes(r) ? "held"
                    : availability.allowedRooms.includes(r) ? "free" : "closed";
                  if (state === "booked" || state === "held") {
                    const active = inspected?.night === n.night && inspected.room === r;
                    return (
                      <td key={r} className={`p-1 ${CELL[state].cls}`}>
                        <button type="button" aria-pressed={active}
                          onClick={() => setInspected(active ? null : { night: n.night, room: r, state })}
                          className="min-h-11 w-full rounded px-2 py-1 font-semibold underline decoration-dotted underline-offset-4 focus-visible:outline-2 focus-visible:outline-emerald-700">
                          {CELL[state].text}
                        </button>
                      </td>
                    );
                  }
                  return <td key={r} className={`px-3 py-2.5 ${CELL[state].cls}`}>{CELL[state].text}</td>;
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {inspected ? (
        <div role="status" className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm text-slate-800">
          <span>
            <strong>Phòng {inspected.room + 1} · {formatNightLabel(inspected.night)}</strong> — {inspected.state === "held" ? "Đang giữ cọc 15 phút." : "Đã xác nhận đặt phòng."}
          </span>
          {/* The report by stay night shows the whole stay (check-in day, guest, deposit); a booked
              cell may be any night of a stay, so linking Arrivals by this night would miss the guest. */}
          <Link href={`/reports/deposits?stay=${inspected.night}&propertyId=${availability.propertyId}`} className={TEXT_ACTION}>
            Xem ở Báo cáo cọc ›
          </Link>
        </div>
      ) : null}
    </div>
  );
}
