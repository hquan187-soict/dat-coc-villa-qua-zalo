/** Deposit rows: VND (vi-VN), Vietnam time, flags marked with text tags, unpaid ACTIVE hold cancel. */
import type { DepositRow } from "@villasync/api-contract";
import { formatDmy, formatVnDateTime, formatVnd } from "@villasync/vi-format";
import { TAG_DANGER, TAG_NEUTRAL, TAG_WARN } from "../shared/control_classes";
import { TwoStepConfirmButton } from "../shared/two_step_confirm_button";

const STATUS: Record<DepositRow["status"], string> = {
  ACTIVE: "Đang giữ",
  CONFIRMED: "Đã xác nhận",
  LATE_PAYMENT: "Chờ xử lý tay",
  EXPIRED: "Hết hạn",
  CANCELLED: "Đã hủy",
};

export const FLAG = {
  LATE_PAYMENT: { label: "Tiền về trễ", tag: TAG_DANGER },
  OVERPAID: { label: "Chuyển thừa", tag: TAG_WARN },
  ROOM_UNAVAILABLE: { label: "Trùng phòng — cần hoàn cọc", tag: TAG_DANGER },
} as const;

/** Money arrived but the hold ended without a booking (partial then expired): the Host owes a refund. */
export const needsRefund = (r: DepositRow) => r.paymentFlag === null && r.receivedAmount > 0 && (r.status === "EXPIRED" || r.status === "CANCELLED");

const th = "px-3 pb-2 text-sm font-normal text-slate-600";
const money = "px-3 py-3 text-right align-top whitespace-nowrap tabular-nums";
const sub = "text-sm text-slate-600";
const dash = <span className="text-slate-500">—</span>;

export function DepositTable({ rows, onCancelHold }: { rows: DepositRow[]; onCancelHold?: (holdId: number) => Promise<void> }) {
  return (
    <div>
      <p className="mb-2 text-sm text-slate-600 lg:hidden">Kéo ngang bảng nếu màn hình hẹp.</p>
      <div className="overflow-x-auto">
        <table className="min-w-full border-collapse">
          <thead>
            <tr className="border-b border-slate-200">
              <th className={`${th} text-left`}>Tạo lúc · Mã CK</th>
              <th className={`${th} text-left`}>Căn · Phòng</th>
              <th className={`${th} text-left`}>Lưu trú</th>
              <th className={`${th} text-right`}>Đã nhận · Cần cọc</th>
              <th className={`${th} text-left`}>Trạng thái</th>
              <th className={`${th} text-left`}>Booking · CTV</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => {
              const flag = r.paymentFlag ? FLAG[r.paymentFlag] : null;
              const canCancel = r.status === "ACTIVE" && r.receivedAmount === 0 && onCancelHold;
              return (
                <tr key={r.holdId} data-flag={r.paymentFlag ?? ""} className="border-b border-slate-200">
                  <td className="px-3 py-3 align-top whitespace-nowrap">
                    <p className="tabular-nums">{formatVnDateTime(r.createdAt)}</p>
                    <p className="font-mono text-sm text-slate-600">{r.paymentRef}</p>
                  </td>
                  <td className="min-w-36 px-3 py-3 align-top">
                    <p className="font-semibold">{r.propertyName}</p>
                    <p className={sub}>phòng {r.rooms.map((i) => i + 1).join(", ")}</p>
                  </td>
                  <td className="px-3 py-3 align-top whitespace-nowrap tabular-nums">{formatDmy(r.checkIn)} → {formatDmy(r.checkOut)}</td>
                  <td className={money}>
                    <p className="font-semibold">{formatVnd(r.receivedAmount)}</p>
                    <p className={sub}>Cần {formatVnd(r.requiredAmount)} · Tổng {formatVnd(r.totalAmount)}</p>
                  </td>
                  <td className="space-y-1 px-3 py-3 align-top">
                    <p className="whitespace-nowrap">
                      {r.status === "CANCELLED" ? <span className={TAG_NEUTRAL}>{STATUS[r.status]}</span> : STATUS[r.status]}
                    </p>
                    {flag ? <span className={flag.tag}>{flag.label}</span> : null}
                    {needsRefund(r) ? <span className={TAG_DANGER}>Cần hoàn {formatVnd(r.receivedAmount)}</span> : null}
                    {canCancel ? (
                      <div className="pt-1">
                        <TwoStepConfirmButton
                          label="Hủy giữ"
                          confirmLabel="Xác nhận hủy"
                          confirmAriaLabel={`Xác nhận hủy giữ ${r.paymentRef}`}
                          onConfirm={() => onCancelHold(r.holdId)}
                        />
                      </div>
                    ) : null}
                  </td>
                  <td className="px-3 py-3 align-top whitespace-nowrap">
                    <p className="font-mono tabular-nums">{r.bookingId ?? dash}</p>
                    <p className={`font-mono ${sub}`}>{r.createdBy ?? dash}</p>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
