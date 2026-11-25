/** One status line for the QR screen: confirmed / cancelled / late / expired / waiting. */
import type { HoldStatus } from "@villasync/api-contract";
import { formatVnd } from "@villasync/vi-format";

const STOPPED_MESSAGES: Record<string, string> = {
  unauthorized: "Phiên đăng nhập đã hết hạn — đóng và mở lại Mini App để tiếp tục theo dõi mã QR.",
  invalid_token: "Phiên đăng nhập đã hết hạn — đóng và mở lại Mini App để tiếp tục theo dõi mã QR.",
  forbidden: "Bạn không còn quyền xem lượt giữ căn này. Kiểm tra với chủ nhà trước khi giữ lại.",
  not_member: "Bạn không còn quyền xem lượt giữ căn này. Kiểm tra với chủ nhà trước khi giữ lại.",
  hold_not_found: "Không tìm thấy lượt giữ căn này. Hãy kiểm tra với chủ nhà trước khi giữ lại.",
};

export function HoldStatusBanner({ status, secondsLeft, stoppedCode = null }: { status: HoldStatus | null; secondsLeft: number; stoppedCode?: string | null }) {
  if (status?.paymentFlag === "ROOM_UNAVAILABLE") {
    return <p className="ctv-banner ctv-banner-warn" role="status">Phòng vừa có đơn khác xác nhận trước — báo chủ nhà kiểm tra hoàn cọc.</p>;
  }
  if (status?.status === "CONFIRMED") {
    const extra = status.paymentFlag === "OVERPAID" ? " (khách chuyển thừa — chủ nhà xử lý)" : "";
    return <p className="ctv-banner ctv-banner-ok" role="status">Đã nhận đủ cọc — booking #{status.bookingId ?? "?"}{extra}</p>;
  }
  if (status?.status === "CANCELLED") {
    return <p className="ctv-banner ctv-banner-warn" role="status">Đã hủy giữ căn — phòng đã mở lại.</p>;
  }
  if (status?.status === "LATE_PAYMENT") {
    return <p className="ctv-banner ctv-banner-warn" role="status">Tiền về sau hạn giữ căn — chủ nhà sẽ xử lý tay (hệ thống không tự hoàn tiền).</p>;
  }
  if (status?.status === "EXPIRED" || secondsLeft === 0) {
    return <p className="ctv-banner ctv-banner-warn" role="status">Hết giờ giữ căn — mã QR đã khóa.</p>;
  }
  if (stoppedCode) {
    return (
      <p className="ctv-banner ctv-banner-warn" role="alert">
        {STOPPED_MESSAGES[stoppedCode] ?? "Đã dừng tự động kiểm tra cọc. Hãy kiểm tra trên Host Admin trước khi giữ lại."}
      </p>
    );
  }
  if (status && status.receivedAmount > 0) {
    return <p className="ctv-banner" role="status">Đã nhận {formatVnd(status.receivedAmount)}, còn thiếu {formatVnd(status.remainingAmount)}.</p>;
  }
  return <p className="ctv-banner" role="status">Đang chờ khách chuyển khoản…</p>;
}
