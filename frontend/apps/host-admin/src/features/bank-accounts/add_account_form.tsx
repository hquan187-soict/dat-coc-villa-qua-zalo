"use client";
/** Declare an STK (unverified until the VF transfer arrives). Checked locally like the server. */
import { useState, type FormEvent } from "react";
import { ApiError, addBankAccount, type ApiClient } from "@villasync/api-contract";
import { BUTTON_PRIMARY, FIELD, HINT, LABEL, PANEL } from "../shared/control_classes";
import { NAPAS_BANKS } from "./napas_banks";

const ERRORS: Record<string, string> = {
  already_exists: "Tài khoản này đã có trong danh sách.",
  too_many_accounts: "Tối đa 10 tài khoản đang dùng. Thu hồi bớt rồi thêm.",
};

export function AddAccountForm({ api, onAdded }: { api: ApiClient; onAdded: () => void }) {
  const [bin, setBin] = useState("");
  const [acct, setAcct] = useState("");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      await addBankAccount(api, { bankBin: bin.trim(), accountNo: acct.trim().toUpperCase(), accountName: name });
      setBin("");
      setAcct("");
      setName("");
      onAdded();
    } catch (err: unknown) {
      if (err instanceof RangeError) setError("Mã BIN gồm 6 chữ số, số tài khoản 1–19 ký tự chữ số/chữ in hoa, tên chủ tài khoản 1–100 ký tự.");
      else setError(err instanceof ApiError ? (ERRORS[err.code] ?? `Không thêm được (mã: ${err.code}).`) : "Không kết nối được máy chủ.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={(e) => void submit(e)} className={`${PANEL} space-y-4`}>
      <div className="space-y-1">
        <h2 className="text-lg font-semibold">Thêm tài khoản</h2>
        <p className={HINT}>Tiền cọc vào thẳng tài khoản của bạn. Hệ thống không giữ tiền.</p>
      </div>
      <label className={LABEL}>
        Ngân hàng
        <select className={FIELD} value={NAPAS_BANKS.some((b) => b.bin === bin) ? bin : ""} onChange={(e) => { if (e.target.value) setBin(e.target.value); }}>
          <option value="">Chọn ngân hàng để điền mã BIN…</option>
          {NAPAS_BANKS.map((b) => <option key={b.bin} value={b.bin}>{b.shortName} — {b.bin}</option>)}
        </select>
      </label>
      <details open={bin !== "" && !NAPAS_BANKS.some((b) => b.bin === bin)} className="border-t border-slate-200 pt-2">
        <summary className="flex min-h-10 cursor-pointer items-center py-1 text-sm font-semibold text-slate-700">Ngân hàng khác (nhập tay mã BIN)</summary>
        <label className={`${LABEL} mt-2`}>
          Mã BIN ngân hàng
          <input list="napas-bank-bins" className={`${FIELD} font-mono`} inputMode="numeric" value={bin} onChange={(e) => setBin(e.target.value)} />
        </label>
        <datalist id="napas-bank-bins">
          {NAPAS_BANKS.map((b) => <option key={b.bin} value={b.bin}>{b.shortName}</option>)}
        </datalist>
      </details>
      <label className={LABEL}>Số tài khoản<input className={`${FIELD} font-mono`} value={acct} onChange={(e) => setAcct(e.target.value)} /></label>
      <label className={LABEL}>Tên chủ tài khoản<input className={FIELD} value={name} onChange={(e) => setName(e.target.value)} /></label>
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      <button type="submit" disabled={busy} className={`${BUTTON_PRIMARY} w-full`}>Thêm tài khoản</button>
    </form>
  );
}
