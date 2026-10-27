/** Deposit rows: VND (vi-VN), Vietnam time, LATE_PAYMENT / OVERPAID highlighted with text badges. */
import type { DepositRow } from "@villasync/api-contract";
import { formatVnDateTime, formatVnd } from "@villasync/vi-format";

const STATUS: Record<DepositRow["status"], string> = {
  ACTIVE: "Đang giữ",
  CONFIRMED: "Đã xác nhận",
  LATE_PAYMENT: "Chờ xử lý tay",
  EXPIRED: "Hết hạn",
};

const FLAG = {
  LATE_PAYMENT: { label: "Tiền về trễ", row: "bg-red-50", badge: "bg-red-700 text-white" },
  OVERPAID: { label: "Chuyển thừa", row: "bg-amber-50", badge: "bg-amber-600 text-white" },
} as const;

const HEAD = ["Tạo lúc", "Mã CK", "Căn", "Lưu trú", "Phòng", "Cần cọc", "Đã nhận", "Tổng tiền", "Trạng thái", "Cờ", "Booking", "CTV"];

export function DepositTable({ rows }: { rows: DepositRow[] }) {
  return (
    <div className="overflow-x-auto">
      <table className="min-w-full border-collapse text-sm">
        <thead>
          <tr className="bg-slate-100 text-left">{HEAD.map((h) => <th key={h} className="px-2 py-2">{h}</th>)}</tr>
        </thead>
        <tbody>
          {rows.map((r) => {
            const flag = r.paymentFlag ? FLAG[r.paymentFlag] : null;
            return (
              <tr key={r.holdId} data-flag={r.paymentFlag ?? ""} className={`border-b border-slate-200 ${flag?.row ?? ""}`}>
                <td className="px-2 py-2 whitespace-nowrap">{formatVnDateTime(r.createdAt)}</td>
                <td className="px-2 py-2 font-mono">{r.paymentRef}</td>
                <td className="px-2 py-2">{r.propertyName}</td>
                <td className="px-2 py-2 whitespace-nowrap">{r.checkIn} → {r.checkOut}</td>
                <td className="px-2 py-2">{r.rooms.map((i) => i + 1).join(", ")}</td>
                <td className="px-2 py-2 text-right whitespace-nowrap">{formatVnd(r.requiredAmount)}</td>
                <td className="px-2 py-2 text-right whitespace-nowrap font-semibold">{formatVnd(r.receivedAmount)}</td>
                <td className="px-2 py-2 text-right whitespace-nowrap">{formatVnd(r.totalAmount)}</td>
                <td className="px-2 py-2">{STATUS[r.status]}</td>
                <td className="px-2 py-2">{flag ? <span className={`rounded px-2 py-1 font-bold ${flag.badge}`}>{flag.label}</span> : null}</td>
                <td className="px-2 py-2">{r.bookingId ?? "—"}</td>
                <td className="px-2 py-2">{r.createdBy ?? "—"}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
