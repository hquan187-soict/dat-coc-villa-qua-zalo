/** Typing the card by hand when the scanner is blocked: 2 required fields + 4 for the ASM report. */
import { useState } from "react";
import { Button, Input } from "zmp-ui";
import { buildManualCheckinPayload, formatDateDigits, genderFromIdNumber, ManualEntryError } from "@villasync/cccd-core";
import type { PendingCheckin } from "./confirm_card";

const GENDERS = ["Nam", "Nữ"] as const;
type Gender = (typeof GENDERS)[number];

/**
 * Fallback when the scanner is blocked/unavailable: the CTV reads the card and types it. Name
 * and number are required. The four fields the residence report needs (ASM columns 3, 4, 8, 10) are
 * optional but all-or-none, exactly like the payload a scan sends. Validation errors show right
 * here, next to the button, because the screen's own alert sits above the list and out of view.
 */
export function ManualEntryForm({ defaultFullName = "", onSubmit }: { defaultFullName?: string; onSubmit: (p: PendingCheckin) => void }) {
  const [idNumber, setIdNumber] = useState("");
  const [fullName, setFullName] = useState(defaultFullName);
  const [dateOfBirth, setDateOfBirth] = useState("");
  const [picked, setPicked] = useState<Gender | null>(null);
  const [permanentAddress, setPermanentAddress] = useState("");
  const [issueDate, setIssueDate] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [asmOpen, setAsmOpen] = useState(false);

  // The number itself encodes the gender, so it is suggested once 12 digits are in. A suggestion
  // alone does not start the profile: only something the CTV typed or tapped does.
  const gender = picked ?? genderFromIdNumber(idNumber) ?? "";
  const profileStarted = picked !== null || dateOfBirth !== "" || permanentAddress.trim() !== "" || issueDate !== "";

  const submit = () => {
    let payload: PendingCheckin;
    try {
      payload = buildManualCheckinPayload({
        idNumber,
        fullName,
        dateOfBirth,
        gender: profileStarted ? gender : "",
        permanentAddress,
        issueDate,
      });
    } catch (e: unknown) {
      setError(e instanceof ManualEntryError ? e.message : "Không kiểm tra được thông tin. Thử lại.");
      if (profileStarted) setAsmOpen(true);
      return;
    }
    setError(null);
    onSubmit(payload);
  };

  return (
    <div className="ctv-invite">
      <Input label="Họ tên" aria-label="Họ tên" value={fullName} maxLength={100} onChange={(e) => setFullName(e.target.value)} />
      <Input label="Số CCCD" aria-label="Số CCCD" className="ctv-mono" value={idNumber} inputMode="numeric"
        autoComplete="off" onChange={(e) => setIdNumber(e.target.value.replace(/\D/g, "").slice(0, 12))} />
      <details className="ctv-asm-details" open={asmOpen} onToggle={(e) => setAsmOpen(e.currentTarget.open)}>
        <summary className="ctv-section-head">
          <span>Cho báo cáo lưu trú <span className="ctv-section-meta">4 mục (tuỳ chọn)</span></span>
          <svg className="ctv-asm-caret" width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
            <path d="M4 6l4 4 4-4" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
        </summary>
        <div className="ctv-asm-body">
          <div className="ctv-asm-note">
            <p className="ctv-hint">Xem trên thẻ rồi điền đủ cả 4, hoặc để trống cả 4.</p>
            {profileStarted ? (
              <button type="button" className="ctv-retry" onClick={() => { setDateOfBirth(""); setPicked(null); setPermanentAddress(""); setIssueDate(""); }}>
                Xóa 4 mục này
              </button>
            ) : null}
          </div>
          <Input label="Ngày sinh" aria-label="Ngày sinh" value={formatDateDigits(dateOfBirth)} inputMode="numeric"
            placeholder="ngày/tháng/năm" autoComplete="off" onChange={(e) => setDateOfBirth(e.target.value.replace(/\D/g, "").slice(0, 8))} />
          <p className="ctv-field-label">Giới tính</p>
          <div className="ctv-gender" role="group" aria-label="Giới tính">
            {GENDERS.map((g) => (
              <Button key={g} size="large" variant={gender === g ? "primary" : "secondary"} aria-pressed={gender === g} onClick={() => setPicked(g)}>{g}</Button>
            ))}
          </div>
          <Input label="Địa chỉ thường trú" aria-label="Địa chỉ thường trú" value={permanentAddress} maxLength={300}
            autoComplete="off" onChange={(e) => setPermanentAddress(e.target.value)} />
          <Input label="Ngày cấp" aria-label="Ngày cấp" value={formatDateDigits(issueDate)} inputMode="numeric"
            placeholder="ngày/tháng/năm" autoComplete="off" onChange={(e) => setIssueDate(e.target.value.replace(/\D/g, "").slice(0, 8))} />
        </div>
      </details>
      {error ? <p role="alert" className="ctv-banner ctv-banner-warn">{error}</p> : null}
      <Button fullWidth size="large" disabled={idNumber === "" || fullName.trim() === ""} onClick={submit}>Tiếp tục</Button>
    </div>
  );
}
