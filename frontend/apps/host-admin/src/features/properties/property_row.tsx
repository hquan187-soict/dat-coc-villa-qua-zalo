/**
 * One villa in the Host's list: its name over the address the residence report prints, its rooms
 * as a strip (one square per room, hollow = not on sale), and pricing / room-toggle / edit actions.
 */
import Link from "next/link";
import type { ReactNode } from "react";
import type { Property } from "@villasync/api-contract";
import { BUTTON_OUTLINE, TAG_WARN, TD, TEXT_ACTION } from "../shared/control_classes";

function RoomStrip({ property }: { property: Property }) {
  const onSale = new Set(property.allowedRooms);
  return (
    <span aria-hidden="true" className="hidden max-w-52 shrink-0 flex-wrap gap-1 sm:flex">
      {Array.from({ length: property.roomCount }, (_, room) => (
        <span key={room} className={`h-3 w-3 rounded-[3px] ${onSale.has(room) ? "bg-emerald-700" : "border border-slate-500"}`} />
      ))}
    </span>
  );
}

interface Props {
  property: Property;
  editing: boolean;
  panel?: ReactNode;
  onEdit: () => void;
  onEditRooms: () => void;
}

export function PropertyRow({ property: p, editing, panel, onEdit, onEditRooms }: Props) {
  const notOnSale = p.roomCount - p.allowedRooms.length;
  return (
    <>
      <tr className={`border-b border-slate-200 ${editing ? "bg-emerald-50" : ""}`}>
        <td className={TD}>
          <p className="font-semibold">{p.name}</p>
          {p.address ? (
            <p className="text-sm text-slate-600">{p.address}</p>
          ) : (
            <p className="text-sm text-slate-600">Địa chỉ <span className={TAG_WARN}>chưa có</span></p>
          )}
        </td>
        <td className={TD}>
          <div className="flex items-center gap-3">
            <span className="w-6 text-right font-semibold tabular-nums">{p.roomCount}</span>
            <RoomStrip property={p} />
          </div>
          {notOnSale > 0 ? <p className="text-sm text-slate-600">{notOnSale} phòng không bán</p> : null}
        </td>
        <td className={TD}>
          <div className="flex flex-col items-end gap-2 sm:flex-row sm:flex-wrap sm:items-center sm:justify-end sm:gap-3">
            <Link href={`/properties/${p.id}/pricing`} className={`${TEXT_ACTION} min-w-10 justify-center`}>Giá</Link>
            <button type="button" onClick={onEditRooms} className={BUTTON_OUTLINE}>Mở/khóa phòng</button>
            <button type="button" onClick={onEdit} className={BUTTON_OUTLINE}>Sửa</button>
          </div>
        </td>
      </tr>
      {editing && panel ? (
        <tr className="border-b border-slate-200 bg-emerald-50">
          <td colSpan={3} className="px-3 pb-4">{panel}</td>
        </tr>
      ) : null}
    </>
  );
}
