import { useState } from "react";
import { Button, Input } from "zmp-ui";
import type { PendingCheckin } from "./confirm_card";

/** Fallback when the scanner is blocked/unavailable (C6): same {idNumber, fullName} boundary. */
export function ManualEntryForm({ onSubmit }: { onSubmit: (p: PendingCheckin) => void }) {
  const [idNumber, setIdNumber] = useState("");
  const [fullName, setFullName] = useState("");
  return (
    <div className="ctv-invite">
      <Input label="Số CCCD" aria-label="Số CCCD" value={idNumber} inputMode="numeric" maxLength={12}
        autoComplete="off" onChange={(e) => setIdNumber(e.target.value.replace(/\D/g, ""))} />
      <Input label="Họ tên" aria-label="Họ tên" value={fullName} maxLength={100} onChange={(e) => setFullName(e.target.value)} />
      <Button fullWidth size="large" disabled={idNumber === "" || fullName.trim() === ""} onClick={() => onSubmit({ idNumber, fullName })}>Tiếp tục</Button>
    </div>
  );
}
