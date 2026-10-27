/** One status line for the QR screen: confirmed / late / expired / waiting. */
import type { HoldStatus } from "@villasync/api-contract";
import { formatVnd } from "@villasync/vi-format";

export function HoldStatusBanner({ status, secondsLeft }: { status: HoldStatus | null; secondsLeft: number }) {
  if (status?.status === "CONFIRMED") {
    const extra = status.paymentFlag === "OVERPAID" ? " (khách chuyển thừa — chủ nhà xử lý)" : "";
    return <p className="ctv-banner ctv-banner-ok" role="status">Đã nhận đủ cọc — booking #{status.bookingId ?? "?"}{extra}</p>;
  }
  if (status?.status === "LATE_PAYMENT") {
    return <p className="ctv-banner ctv-banner-warn" role="status">Tiền về sau hạn giữ căn — chủ nhà sẽ xử lý tay (hệ thống không tự hoàn tiền).</p>;
  }
  if (status?.status === "EXPIRED" || secondsLeft === 0) {
    return <p className="ctv-banner ctv-banner-warn" role="status">Hết giờ giữ căn — mã QR đã khóa.</p>;
  }
  if (status && status.receivedAmount > 0) {
    return <p className="ctv-banner" role="status">Đã nhận {formatVnd(status.receivedAmount)}, còn thiếu {formatVnd(status.remainingAmount)}.</p>;
  }
  return <p className="ctv-banner" role="status">Đang chờ khách chuyển khoản…</p>;
}
