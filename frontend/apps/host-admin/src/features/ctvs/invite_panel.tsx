"use client";
/**
 * One-time CTV invite (TASK 2/6): the code is shown once, kept only in component state (never
 * storage), and sent by the Host through Zalo chat. Expiry is shown in Vietnam time.
 */
import { useState } from "react";
import { ApiError, createCtvInvite, type ApiClient, type CtvInvite } from "@villasync/api-contract";
import { formatVnDateTime } from "@villasync/vi-format";

const clipboardCopy = (text: string) => navigator.clipboard.writeText(text);

function errorText(e: unknown): string {
  if (e instanceof ApiError && e.code === "too_many_invites") return "Đã có 20 mã chưa dùng. Chờ mã cũ hết hạn (48 giờ) rồi tạo tiếp.";
  return `Không tạo được mã (mã: ${e instanceof ApiError ? e.code : "network"}).`;
}

export function InvitePanel({ api, copyText = clipboardCopy }: { api: ApiClient; copyText?: (text: string) => Promise<void> }) {
  const [invite, setInvite] = useState<CtvInvite | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const create = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    setCopied(false);
    try {
      setInvite(await createCtvInvite(api));
    } catch (e: unknown) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  const copy = async (code: string) => {
    try {
      await copyText(code);
      setCopied(true);
    } catch (e: unknown) {
      setError(e instanceof Error ? "Không chép được, hãy chép tay." : "Không chép được.");
    }
  };

  return (
    <div className="space-y-3 rounded-lg border border-slate-300 p-4">
      <button type="button" disabled={busy} onClick={() => void create()}
        className="rounded-lg bg-emerald-800 px-5 py-2 font-semibold text-white disabled:opacity-60">Tạo mã mời</button>
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      {invite ? (
        <div className="space-y-2">
          <p className="font-mono text-3xl font-bold tracking-wider">{invite.code}</p>
          <p>Hết hạn: {formatVnDateTime(invite.expiresAt)}. Mã chỉ hiện một lần và chỉ dùng được một lần — gửi cho CTV qua Zalo.</p>
          <button type="button" onClick={() => void copy(invite.code)} className="rounded-lg border border-emerald-800 px-4 py-2 font-semibold text-emerald-900">
            Sao chép mã
          </button>
          {copied ? <span className="ml-3 font-semibold text-emerald-800">Đã chép</span> : null}
        </div>
      ) : null}
    </div>
  );
}
