"use client";
/** Declare an STK (unverified until the VF transfer arrives). Checked locally like the server. */
import { useState, type FormEvent } from "react";
import { ApiError, addBankAccount, type ApiClient } from "@villasync/api-contract";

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

  const field = "rounded-lg border border-slate-400 px-3 py-2";
  return (
    <form onSubmit={(e) => void submit(e)} className="flex flex-wrap items-end gap-3 rounded-lg border border-slate-300 p-4">
      <label className="flex flex-col">Mã BIN ngân hàng<input className={field} inputMode="numeric" value={bin} onChange={(e) => setBin(e.target.value)} /></label>
      <label className="flex flex-col">Số tài khoản<input className={field} value={acct} onChange={(e) => setAcct(e.target.value)} /></label>
      <label className="flex flex-col">Tên chủ tài khoản<input className={field} value={name} onChange={(e) => setName(e.target.value)} /></label>
      <button type="submit" disabled={busy} className="rounded-lg bg-emerald-800 px-5 py-2 font-semibold text-white disabled:opacity-60">Thêm tài khoản</button>
      {error ? <p role="alert" className="w-full font-semibold text-red-700">{error}</p> : null}
    </form>
  );
}
