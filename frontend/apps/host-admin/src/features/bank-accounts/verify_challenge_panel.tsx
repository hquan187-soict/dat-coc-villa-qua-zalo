"use client";
/** The VF transfer the Host must make from any bank app to prove control of the STK (V5). */
import type { VerifyChallenge } from "@villasync/api-contract";
import { formatVnDateTime, formatVnd } from "@villasync/vi-format";
import { QrSvgImage } from "./qr_svg_image";

export function VerifyChallengePanel({ challenge, accountNo }: { challenge: VerifyChallenge; accountNo: string }) {
  return (
    <div className="flex flex-wrap items-center gap-6 rounded-lg border border-emerald-700 bg-emerald-50 p-4">
      <QrSvgImage payload={challenge.qr} alt={`QR xác minh tài khoản ${accountNo}`} />
      <div className="space-y-2">
        <p>Chuyển <strong>{formatVnd(challenge.amount)}</strong> vào chính tài khoản <span className="font-mono">{accountNo}</span> với nội dung:</p>
        <p className="font-mono text-3xl font-bold tracking-wider">{challenge.code}</p>
        <p>Hạn: {formatVnDateTime(challenge.expiresAt)}. Tiền vẫn nằm trong tài khoản của bạn; hệ thống chỉ ghi nhận giao dịch để xác minh.</p>
      </div>
    </div>
  );
}
