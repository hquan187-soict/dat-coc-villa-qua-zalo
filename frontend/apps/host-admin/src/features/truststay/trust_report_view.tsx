/**
 * Public TrustStay result (no hooks: renders on the server for /v/[token]). Only a valid link
 * shows account numbers; revoked/expired/invalid links show a warning and nothing to pay to.
 */
import type { ReactNode } from "react";
import type { PublicCheck, TrustReport } from "@villasync/api-contract";
import { formatVnDateTime, formatVnd } from "@villasync/vi-format";
import { BUTTON_OUTLINE } from "../shared/control_classes";
import { CopyValueButton } from "./copy_value_button";

function ShieldSeal({ tone }: { tone: "ok" | "warn" | "bad" }) {
  const stroke = tone === "ok" ? "stroke-emerald-800" : tone === "warn" ? "stroke-amber-800" : "stroke-red-800";
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24" className={`h-7 w-7 shrink-0 fill-none ${stroke}`} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M12 2.5 4.5 5.3v5.9c0 4.9 3.2 8.9 7.5 10.3 4.3-1.4 7.5-5.4 7.5-10.3V5.3L12 2.5Z" />
      {tone === "ok" ? <path d="m8.8 12.2 2.2 2.2 4.4-4.6" /> : <path d="M12 8.5v4.5M12 16h.01" />}
    </svg>
  );
}

function Notice({ tone, title, children }: { tone: "ok" | "warn" | "bad"; title: string; children: ReactNode }) {
  const color = tone === "ok" ? "border-emerald-700 bg-emerald-50 text-emerald-950" : tone === "warn" ? "border-amber-600 bg-amber-50 text-amber-950" : "border-red-700 bg-red-50 text-red-950";
  return (
    <section className={`space-y-2 rounded-xl border-2 p-5 ${color}`}>
      <div className="flex items-start gap-3">
        <ShieldSeal tone={tone} />
        <h1 className="text-2xl font-bold leading-snug">{title}</h1>
      </div>
      {children}
    </section>
  );
}

function ValidReport({ r }: { r: TrustReport }) {
  return (
    <div className="space-y-4">
      <Notice tone="ok" title="Đã xác minh bởi VillaSync TrustStay">
        <p className="text-xl font-bold">{r.propertyName}</p>
        <p>Chủ nhà: <strong>{r.hostName}</strong></p>
        <p className="font-semibold">Chỉ chuyển cọc vào tài khoản bên dưới. Số tài khoản khác với danh sách này là KHÔNG phải của chủ nhà.</p>
        <p className="text-sm">VillaSync không giữ tiền hộ — tiền cọc chuyển thẳng vào tài khoản ngân hàng đã xác minh của chủ nhà.</p>
      </Notice>
      {r.hold ? (
        <section className="space-y-3 rounded-xl border border-slate-300 bg-white p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <p className="text-sm text-slate-600">Số tiền cọc</p>
              <p className="text-2xl font-bold tabular-nums text-emerald-900">{formatVnd(r.hold.amount)}</p>
            </div>
            <CopyValueButton value={String(r.hold.amount)} label="Chép số tiền" />
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 pt-3">
            <div>
              <p className="text-sm text-slate-600">Nội dung chuyển khoản</p>
              <p className="font-mono text-xl font-bold tracking-wider">{r.hold.paymentRef}</p>
            </div>
            <CopyValueButton value={r.hold.paymentRef} label="Chép mã CK" />
          </div>
          <p className="border-t border-slate-200 pt-2 text-sm text-slate-700">Chuyển trước: <strong>{formatVnDateTime(r.hold.payBefore)}</strong> (giờ Việt Nam)</p>
        </section>
      ) : null}
      <ul className="space-y-3">
        {r.banks.map((b) => (
          <li key={`${b.bin}-${b.accountNo}`} className="space-y-2 rounded-xl border border-slate-300 bg-white p-4">
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div>
                <p className="text-lg font-bold">{b.bankName}</p>
                {b.bankFullName ? <p className="text-sm text-slate-600">{b.bankFullName}</p> : null}
              </div>
              <CopyValueButton value={b.accountNo} label="Chép STK" />
            </div>
            <p className="font-mono text-2xl font-bold tracking-wider">{b.accountNo}</p>
            <p className="font-semibold">{b.accountName}</p>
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
    return (
      <Notice tone="warn" title="Bạn kiểm tra quá nhiều lần">
        <p>Vui lòng thử lại sau 1 phút.</p>
        <a href="" className={BUTTON_OUTLINE}>Thử lại</a>
      </Notice>
    );
  }
  if (check.kind === "unavailable") {
    return (
      <Notice tone="warn" title="Hệ thống tạm thời không kiểm tra được">
        <p>Chưa chuyển tiền. Thử lại sau ít phút.</p>
        <a href="" className={BUTTON_OUTLINE}>Thử lại</a>
      </Notice>
    );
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
