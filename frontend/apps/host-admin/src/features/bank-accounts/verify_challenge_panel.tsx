"use client";
/** The VF transfer the Host must make from any bank app to prove control of the STK. */
import { useEffect, useState } from "react";
import type { VerifyChallenge } from "@villasync/api-contract";
import { formatVnDateTime, formatVnd } from "@villasync/vi-format";
import { BUTTON_OUTLINE, BUTTON_QUIET } from "../shared/control_classes";
import { QrSvgImage } from "./qr_svg_image";

const clipboardCopy = (text: string) => navigator.clipboard.writeText(text);

export function VerifyChallengePanel({
  challenge,
  accountNo,
  copyText = clipboardCopy,
  onRefresh,
  onClose,
}: {
  challenge: VerifyChallenge;
  accountNo: string;
  copyText?: (text: string) => Promise<void>;
  onRefresh?: () => void;
  onClose?: () => void;
}) {
  const [copied, setCopied] = useState<"acct" | "code" | null>(null);
  const [checkedAt, setCheckedAt] = useState<string | null>(null);
  const [expired, setExpired] = useState(false);

  useEffect(() => {
    setExpired(Date.parse(challenge.expiresAt) <= Date.now());
    if (!onRefresh) return;
    const id = window.setInterval(() => {
      if (Date.parse(challenge.expiresAt) <= Date.now()) {
        setExpired(true);
        window.clearInterval(id);
        return;
      }
      if (typeof document !== "undefined" && document.hidden) return;
      onRefresh();
      setCheckedAt(formatVnDateTime(new Date().toISOString()));
    }, 5_000);
    return () => window.clearInterval(id);
  }, [challenge.expiresAt, onRefresh]);

  const copy = async (kind: "acct" | "code", value: string) => {
    try {
      await copyText(value);
      setCopied(kind);
    } catch {
      setCopied(null);
    }
  };
  return (
    <div className="flex flex-wrap items-center gap-6 rounded-lg border border-emerald-300 bg-emerald-50 p-4">
      <QrSvgImage payload={challenge.qr} alt={`QR xác minh tài khoản ${accountNo}`} />
      <div className="space-y-2">
        <p>Chuyển <strong>{formatVnd(challenge.amount)}</strong> vào chính tài khoản <span className="font-mono">{accountNo}</span> với nội dung:</p>
        <p className="break-all font-mono text-2xl font-bold tracking-wider">{challenge.code}</p>
        <div className="flex flex-wrap gap-2">
          <button type="button" onClick={() => void copy("acct", accountNo)} className={BUTTON_OUTLINE}>
            {copied === "acct" ? "Đã chép STK" : "Chép STK"}
          </button>
          <button type="button" onClick={() => void copy("code", challenge.code)} className={BUTTON_OUTLINE}>
            {copied === "code" ? "Đã chép mã VF" : "Chép mã VF"}
          </button>
          {onRefresh ? (
            <button type="button" onClick={() => { onRefresh(); setCheckedAt(formatVnDateTime(new Date().toISOString())); }} className={BUTTON_OUTLINE}>
              Kiểm tra trạng thái
            </button>
          ) : null}
          {onClose ? <button type="button" onClick={onClose} className={BUTTON_QUIET}>Đóng</button> : null}
        </div>
        <p className="text-sm text-slate-700">
          {expired ? "Mã xác minh này đã hết hạn — bấm Xác minh để lấy mã mới." : `Tự động kiểm tra mỗi 5 giây${checkedAt ? ` · vừa kiểm tra ${checkedAt}` : ""}. Hạn: ${formatVnDateTime(challenge.expiresAt)}. Tiền vẫn nằm trong tài khoản của bạn; hệ thống chỉ ghi nhận giao dịch để xác minh.`}
        </p>
      </div>
    </div>
  );
}
