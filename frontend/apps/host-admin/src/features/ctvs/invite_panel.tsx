"use client";
/**
 * One-time CTV invite: the code is shown once, kept only in component state (never
 * storage), and sent by the Host through Zalo chat. Expiry is shown in Vietnam time.
 */
import { useState } from "react";
import { createCtvInvite, normalizeInviteCode, type ApiClient, type CtvInvite } from "@villasync/api-contract";
import { formatVnDateTime } from "@villasync/vi-format";
import { adminErrorMessage } from "../shared/admin_error_message";
import { BUTTON_OUTLINE, BUTTON_PRIMARY, HINT, PANEL } from "../shared/control_classes";

const clipboardCopy = (text: string) => navigator.clipboard.writeText(text);

async function sha256Tail8(code: string): Promise<string | null> {
  const canonical = normalizeInviteCode(code) ?? code.replace(/[ -]/g, "").toUpperCase();
  const subtle = globalThis.crypto?.subtle;
  if (!subtle) return null;
  const buf = await subtle.digest("SHA-256", new TextEncoder().encode(canonical));
  return Array.from(new Uint8Array(buf), (b) => b.toString(16).padStart(2, "0")).join("").slice(-8);
}

export function InvitePanel({ api, copyText = clipboardCopy, onCreated, cancelledIds = [] }: {
  api: ApiClient; copyText?: (text: string) => Promise<void>; onCreated?: () => void; cancelledIds?: string[];
}) {
  const [invite, setInvite] = useState<(CtvInvite & { refTail?: string | null }) | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const create = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    setCopied(false);
    try {
      const created = await createCtvInvite(api);
      const refTail = await sha256Tail8(created.code).catch(() => null);
      setInvite({ ...created, refTail });
      onCreated?.();
    } catch (e: unknown) {
      setError(adminErrorMessage(e, "Không tạo được mã mời. Vui lòng thử lại."));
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

  // The pending list cancels by hash; the code shown here is the same invite when the hash tails match.
  const cancelled = invite?.refTail ? cancelledIds.some((id) => id.endsWith(invite.refTail as string)) : false;

  return (
    <div className={`${PANEL} space-y-3`}>
      <div className="space-y-1">
        <h2 className="text-lg font-semibold">Mời CTV mới</h2>
        <p className={HINT}>CTV nhập mã này trong Mini App để vào nhóm của bạn.</p>
      </div>
      <button type="button" disabled={busy} onClick={() => void create()} className={`${BUTTON_PRIMARY} w-full`}>Tạo mã mời</button>
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      {invite && cancelled ? (
        <p role="status" className="rounded-lg bg-slate-100 p-3 text-slate-800">Mã …{invite.refTail} đã bị hủy — không gửi mã này nữa. Tạo mã mới nếu cần.</p>
      ) : invite ? (
        <div className="space-y-2 rounded-lg bg-emerald-50 p-3">
          <p className="break-all font-mono text-2xl font-bold tracking-wider">{invite.code}</p>
          {invite.refTail ? <p className="text-sm text-slate-700">Mã đối chiếu trong danh sách chờ: <strong className="font-mono">…{invite.refTail}</strong></p> : null}
          <p>Hết hạn: {formatVnDateTime(invite.expiresAt)}. Mã chỉ hiện một lần và chỉ dùng được một lần — gửi cho CTV qua Zalo.</p>
          <button type="button" onClick={() => void copy(invite.code)} className={BUTTON_OUTLINE}>
            Sao chép mã
          </button>
          {copied ? <span className="ml-3 font-semibold text-emerald-800">Đã chép</span> : null}
        </div>
      ) : null}
    </div>
  );
}
