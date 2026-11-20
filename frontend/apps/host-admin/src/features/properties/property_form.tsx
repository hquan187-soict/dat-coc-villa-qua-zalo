"use client";
/** Shared form for create + edit property. Validates locally then delegates to onSubmit. */
import { useId, useState, type FormEvent } from "react";
import { createPropertyInputSchema, updatePropertyInputSchema } from "@villasync/api-contract";
import { adminErrorMessage } from "../shared/admin_error_message";
import { BUTTON_PRIMARY, BUTTON_QUIET, FIELD, LABEL } from "../shared/control_classes";

const ERRORS: Record<string, string> = {
  invalid_name: "Tên căn 1–120 ký tự, không chứa ký tự điều khiển.",
  invalid_room_count: "Số phòng phải từ 1 đến 64.",
  invalid_address: "Địa chỉ tối đa 300 ký tự, không chứa ký tự điều khiển.",
};

export type FormData = { name: string; roomCount: number; address: string };

interface Props {
  mode: "create" | "edit";
  initial?: { name: string; roomCount: number; address: string };
  onSubmit: (data: FormData) => Promise<void>;
  onCancel: () => void;
}

export function PropertyForm({ mode, initial, onSubmit, onCancel }: Props) {
  const [name, setName] = useState(initial?.name ?? "");
  const [roomCount, setRoomCount] = useState(String(initial?.roomCount ?? 4));
  const [address, setAddress] = useState(initial?.address ?? "");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const roomsHint = useId();
  const addressHint = useId();

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    const rc = roomCount.trim() === "" ? Number.NaN : Number(roomCount);
    const schema = mode === "create" ? createPropertyInputSchema : updatePropertyInputSchema;
    const parsed = schema.safeParse(mode === "create" ? { name, roomCount: rc, address } : { name, address });
    if (!parsed.success) {
      const code = parsed.error.issues[0]?.message ?? "invalid_name";
      setError(ERRORS[code] ?? "Dữ liệu căn không hợp lệ.");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await onSubmit({ name: name.trim(), roomCount: rc, address: address.trim() });
    } catch (err: unknown) {
      setError(adminErrorMessage(err, "Không lưu được thông tin căn."));
    } finally {
      setBusy(false);
    }
  };

  const hint = "mt-1 text-sm text-slate-600";
  return (
    <form onSubmit={(e) => void submit(e)} onChange={() => setError(null)} className="space-y-4 rounded-lg border border-slate-300 bg-white p-4">
      <h2 className="text-lg font-semibold">{mode === "create" ? "Căn mới" : "Sửa thông tin căn"}</h2>
      <div className="grid gap-4 lg:grid-cols-12">
        <label className={`${LABEL} lg:col-span-4`}>Tên căn<input className={FIELD} value={name} onChange={(e) => setName(e.target.value)} /></label>
        {mode === "create" ? (
          <div className="lg:col-span-2">
            <label className={LABEL}>Số phòng<input className={FIELD} type="number" min={1} max={64} aria-describedby={roomsHint} value={roomCount} onChange={(e) => setRoomCount(e.target.value)} /></label>
            <p id={roomsHint} className={hint}>Cố định sau khi tạo.</p>
          </div>
        ) : null}
        <div className={mode === "create" ? "lg:col-span-6" : "lg:col-span-8"}>
          <label className={LABEL}>Địa chỉ (cho ASM)<input className={FIELD} aria-describedby={addressHint} value={address} onChange={(e) => setAddress(e.target.value)} /></label>
          <p id={addressHint} className={hint}>In vào cột địa chỉ nơi ở của báo cáo lưu trú công an (ASM).</p>
        </div>
      </div>
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      <div className="flex flex-wrap gap-3">
        <button type="submit" disabled={busy} className={BUTTON_PRIMARY}>{mode === "create" ? "Thêm căn" : "Lưu"}</button>
        <button type="button" onClick={onCancel} className={BUTTON_QUIET}>Hủy</button>
      </div>
    </form>
  );
}
