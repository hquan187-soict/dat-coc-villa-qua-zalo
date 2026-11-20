"use client";
/**
 * Zero-image manual check-in: the Host types what the card shows, never an image. Name + 12-digit
 * CCCD are required; the four fields the residence report needs (ASM columns 3, 4, 8, 10) are
 * optional but all-or-none, like the payload a Mini App scan sends.
 */
import { useEffect, useState, type ChangeEvent, type FormEvent } from "react";
import {
  buildManualCheckinPayload,
  formatDateDigits,
  genderFromIdNumber,
  ManualEntryError,
  submitCheckin,
  type ApiClient,
} from "@villasync/api-contract";
import { adminErrorMessage } from "../shared/admin_error_message";
import { BUTTON_PRIMARY, BUTTON_QUIET, FIELD, LABEL, TEXT_ACTION } from "../shared/control_classes";

function errText(e: unknown): string {
  if (e instanceof ManualEntryError) return e.message;
  return adminErrorMessage(e, "Số CCCD phải đủ 12 số hợp lệ và tên không được trống.");
}

interface Props {
  api: ApiClient;
  bookingId: number;
  guestName: string;
  today?: string;
  onDone: () => void;
  onCancel: () => void;
}

export function CheckinForm({ api, bookingId, guestName, today, onDone, onCancel }: Props) {
  const [idNumber, setIdNumber] = useState("");
  const [fullName, setFullName] = useState(guestName);
  const [dateOfBirth, setDateOfBirth] = useState("");
  const [picked, setPicked] = useState<string | null>(null);
  const [permanentAddress, setPermanentAddress] = useState("");
  const [issueDate, setIssueDate] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [asmOpen, setAsmOpen] = useState(false);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") onCancel(); };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onCancel]);

  // The number itself encodes the gender, so it is suggested once 12 digits are in. A suggestion
  // alone does not start the profile: only something the Host typed or chose does.
  const gender = picked !== null ? picked : genderFromIdNumber(idNumber.trim()) ?? "";
  const profileStarted = (picked !== null && picked !== "") || dateOfBirth !== "" || permanentAddress.trim() !== "" || issueDate !== "";

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      const payload = buildManualCheckinPayload(
        {
          idNumber,
          fullName,
          dateOfBirth,
          gender: profileStarted ? gender : "",
          permanentAddress,
          issueDate,
        },
        today,
      );
      await submitCheckin(api, bookingId, payload);
      onDone();
    } catch (err: unknown) {
      setError(errText(err));
      if (profileStarted) setAsmOpen(true);
    } finally {
      setBusy(false);
    }
  };

  const digitsInto = (set: (v: string) => void, max: number) => (e: ChangeEvent<HTMLInputElement>) =>
    set(e.target.value.replace(/\D/g, "").slice(0, max));
  const date = `${FIELD} tabular-nums`;
  const third = `${LABEL} sm:col-span-2`;
  return (
    <form onSubmit={(e) => void submit(e)} className="space-y-4 rounded-lg border border-slate-300 bg-white p-4">
      <p className="text-sm text-slate-600">Gõ theo thẻ khách đưa tại quầy. Hệ thống không lưu ảnh giấy tờ.</p>
      <div className="grid gap-4 sm:grid-cols-6">
        <label className={`${LABEL} sm:col-span-4`}>Tên khách<input className={FIELD} value={fullName} onChange={(e) => setFullName(e.target.value)} /></label>
        <label className={third}>Số CCCD (12 số)<input className={`${FIELD} font-mono`} inputMode="numeric" value={idNumber} onChange={digitsInto(setIdNumber, 12)} /></label>
      </div>
      <details className="rounded-lg bg-slate-100 p-3" open={asmOpen} onToggle={(e) => setAsmOpen(e.currentTarget.open)}>
        <summary className="flex min-h-11 cursor-pointer items-center justify-between gap-2 text-sm font-semibold text-slate-800">
          <span>Báo cáo lưu trú — 4 mục tuỳ chọn (điền đủ hoặc bỏ trống)</span>
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
            <path d="M4 6l4 4 4-4" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
        </summary>
        <div className="mt-3 grid gap-4 sm:grid-cols-6">
          <label className={third}>Ngày sinh<input className={date} inputMode="numeric" placeholder="ngày/tháng/năm" autoComplete="off" value={formatDateDigits(dateOfBirth)} onChange={digitsInto(setDateOfBirth, 8)} /></label>
          <label className={third}>Giới tính
            <select className={FIELD} value={gender} onChange={(e) => setPicked(e.target.value)}>
              <option value="">Chưa chọn</option>
              <option value="Nam">Nam</option>
              <option value="Nữ">Nữ</option>
            </select>
          </label>
          <label className={third}>Ngày cấp<input className={date} inputMode="numeric" placeholder="ngày/tháng/năm" autoComplete="off" value={formatDateDigits(issueDate)} onChange={digitsInto(setIssueDate, 8)} /></label>
          <label className={`${LABEL} sm:col-span-6`}>Địa chỉ thường trú<input className={FIELD} maxLength={300} autoComplete="off" value={permanentAddress} onChange={(e) => setPermanentAddress(e.target.value)} /></label>
        </div>
        {profileStarted ? (
          <button type="button" className={`${TEXT_ACTION} mt-2`} onClick={() => { setDateOfBirth(""); setPicked(null); setPermanentAddress(""); setIssueDate(""); }}>
            Xóa 4 mục này
          </button>
        ) : null}
      </details>
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      <div className="flex flex-wrap gap-3">
        <button type="submit" disabled={busy} className={BUTTON_PRIMARY}>Xác nhận check-in</button>
        <button type="button" onClick={onCancel} className={BUTTON_QUIET}>Hủy</button>
      </div>
    </form>
  );
}
