/**
 * Public TrustStay result (no hooks: renders on the server for /v/[token]). Only a valid link
 * shows account numbers; revoked/expired/invalid links show a warning and nothing to pay to.
 */
import type { ReactNode } from "react";
import type { PublicCheck, TrustReport } from "@villasync/api-contract";
import { formatVnDateTime, formatVnd } from "@villasync/vi-format";

function Notice({ tone, title, children }: { tone: "ok" | "warn" | "bad"; title: string; children: ReactNode }) {
  const color = tone === "ok" ? "border-emerald-700 bg-emerald-50 text-emerald-900" : tone === "warn" ? "border-amber-600 bg-amber-50 text-amber-900" : "border-red-700 bg-red-50 text-red-900";
  return (
    <section className={`space-y-2 rounded-xl border-2 p-5 ${color}`}>
      <h1 className="text-2xl font-bold">{title}</h1>
      {children}
    </section>
  );
}

function ValidReport({ r }: { r: TrustReport }) {
  return (
    <div className="space-y-4">
      <Notice tone="ok" title="Đã xác minh bởi VillaSync TrustStay">
        <p className="text-xl font-bold">{r.propertyName}</p>
        <p>Chủ nhà: {r.hostName}</p>
        <p className="font-semibold">Chỉ chuyển cọc vào tài khoản bên dưới. Số tài khoản khác với danh sách này là KHÔNG phải của chủ nhà.</p>
      </Notice>
      {r.hold ? (
        <section className="space-y-1 rounded-xl border border-slate-300 p-4">
          <p>Số tiền cọc: <strong className="text-xl">{formatVnd(r.hold.amount)}</strong></p>
          <p>Nội dung chuyển khoản: <strong className="font-mono text-xl">{r.hold.paymentRef}</strong></p>
          <p>Chuyển trước: <strong>{formatVnDateTime(r.hold.payBefore)}</strong> (giờ Việt Nam)</p>
        </section>
      ) : null}
      <ul className="space-y-3">
        {r.banks.map((b) => (
          <li key={`${b.bin}-${b.accountNo}`} className="rounded-xl border border-slate-300 p-4">
            <p className="text-lg font-bold">{b.bankName}</p>
            {b.bankFullName ? <p className="text-sm text-slate-600">{b.bankFullName}</p> : null}
            <p className="font-mono text-2xl font-bold tracking-wider">{b.accountNo}</p>
            <p>{b.accountName}</p>
            <p className="text-sm text-slate-600">Xác minh lúc {formatVnDateTime(b.verifiedAt)}</p>
          </li>
        ))}
      </ul>
      <p className="text-sm text-slate-600">Kiểm tra lúc {formatVnDateTime(r.checkedAt)}.</p>
    </div>
  );
}

export function TrustReportView({ check }: { check: PublicCheck }) {
  if (check.kind === "not_found") {
    return <Notice tone="bad" title="Link kiểm tra không hợp lệ"><p>Link sai hoặc bị sửa. Không chuyển tiền theo link này; hỏi lại chủ nhà qua kênh chính thức.</p></Notice>;
  }
  if (check.kind === "rate_limited") {
    return <Notice tone="warn" title="Bạn kiểm tra quá nhiều lần"><p>Vui lòng thử lại sau 1 phút.</p></Notice>;
  }
  if (check.kind === "unavailable") {
    return <Notice tone="warn" title="Hệ thống tạm thời không kiểm tra được"><p>Chưa chuyển tiền. Thử lại sau ít phút.</p></Notice>;
  }
  const r = check.report;
  if (r.status === "revoked") {
    return <Notice tone="bad" title="Xác minh đã bị thu hồi"><p>{r.propertyName}: không chuyển tiền theo link này. Liên hệ chủ nhà qua kênh chính thức.</p></Notice>;
  }
  if (r.status === "expired") {
    return <Notice tone="warn" title="Phiếu cọc đã hết hạn"><p>{r.propertyName}: phiếu này không còn dùng để chuyển cọc. Nhờ người bán tạo phiếu mới.</p></Notice>;
  }
  return <ValidReport r={r} />;
}
