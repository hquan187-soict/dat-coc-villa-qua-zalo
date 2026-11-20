"use client";
/** Toggle individual rooms (Phòng 1..roomCount) open or closed for CTV holds and save via PUT /api/properties/{id}. */
import { useState } from "react";
import { updateProperty, type ApiClient, type Property } from "@villasync/api-contract";
import { adminErrorMessage } from "../shared/admin_error_message";
import { BUTTON_OUTLINE, BUTTON_PRIMARY, BUTTON_QUIET } from "../shared/control_classes";

interface Props {
  api: ApiClient;
  property: Property;
  onSaved: () => void;
  onCancel: () => void;
}

export function PropertyRoomsEditor({ api, property: p, onSaved, onCancel }: Props) {
  const [openRooms, setOpenRooms] = useState<Set<number>>(() => new Set(p.allowedRooms));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const toggle = (room: number) => {
    setOpenRooms((prev) => {
      const next = new Set(prev);
      if (next.has(room)) next.delete(room);
      else next.add(room);
      return next;
    });
  };

  const save = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      const allowedRooms = Array.from(openRooms).sort((a, b) => a - b);
      await updateProperty(api, p.id, { name: p.name, address: p.address, allowedRooms });
      onSaved();
    } catch (err: unknown) {
      setError(adminErrorMessage(err, "Không lưu được trạng thái phòng."));
    } finally {
      setBusy(false);
    }
  };

  const rooms = Array.from({ length: p.roomCount }, (_, i) => i);
  return (
    <div className="space-y-4 rounded-lg border border-slate-300 bg-white p-4">
      <div className="space-y-1">
        <h2 className="text-lg font-semibold">Mở / khóa phòng — {p.name}</h2>
        <p className="text-sm text-slate-600">
          Đang mở bán {openRooms.size}/{p.roomCount} phòng. Phòng khóa sẽ không cho CTV giữ mới; các đặt phòng đã xác nhận vẫn giữ nguyên.
        </p>
      </div>
      <div className="flex flex-wrap gap-2">
        {rooms.map((room) => {
          const isOpen = openRooms.has(room);
          return (
            <button
              key={room}
              type="button"
              aria-pressed={isOpen}
              onClick={() => toggle(room)}
              className={
                isOpen
                  ? `${BUTTON_OUTLINE} border-emerald-700 bg-emerald-50 text-emerald-950`
                  : `${BUTTON_QUIET} bg-slate-100 text-slate-700`
              }
            >
              {`Phòng ${room + 1} · ${isOpen ? "Mở bán" : "Khóa"}`}
            </button>
          );
        })}
      </div>
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      <div className="flex flex-wrap gap-3">
        <button type="button" disabled={busy} onClick={() => void save()} className={BUTTON_PRIMARY}>
          {busy ? "Đang lưu..." : "Lưu phòng"}
        </button>
        <button type="button" disabled={busy} onClick={onCancel} className={BUTTON_QUIET}>Hủy</button>
      </div>
    </div>
  );
}
