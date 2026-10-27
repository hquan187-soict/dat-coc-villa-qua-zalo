"use client";
/** Paste a token from `cmd/devtoken -role host`; the field is cleared right after submit. */
import { useState } from "react";
import { useAuth } from "./auth_context";

export function LoginForm() {
  const { login, error, busy } = useAuth();
  const [draft, setDraft] = useState("");
  const submit = () => {
    const value = draft;
    setDraft("");
    void login(value);
  };
  return (
    <section className="mx-auto mt-16 max-w-md space-y-4 rounded-xl border border-slate-300 bg-white p-6 shadow-sm">
      <h1 className="text-2xl font-bold">Đăng nhập Host</h1>
      <label htmlFor="dev-token" className="block font-semibold">Dev token</label>
      <textarea id="dev-token" rows={4} value={draft} autoComplete="off" spellCheck={false}
        className="w-full rounded-lg border border-slate-400 p-2 font-mono text-sm" onChange={(e) => setDraft(e.target.value)} />
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      <button type="button" disabled={busy || draft.trim() === ""} onClick={submit}
        className="w-full rounded-lg bg-emerald-800 px-4 py-3 text-lg font-semibold text-white disabled:bg-slate-400">
        Đăng nhập
      </button>
    </section>
  );
}
