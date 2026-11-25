/** Fixed Vietnamese messages per API error code; nothing from the server body is shown raw. */
const MESSAGES: Record<string, string> = {
  room_held: "Phòng vừa có người giữ. Chọn phòng hoặc ngày khác.",
  rooms_unavailable: "Phòng đã được đặt trong khoảng ngày này.",
  pricing_not_configured: "Chủ nhà chưa cài giá cho căn này.",
  no_verified_bank_account: "Chủ nhà chưa có tài khoản nhận cọc đã xác minh.",
  hold_not_payable: "Lượt giữ căn này không còn nhận cọc.",
  hold_not_active: "Lượt giữ căn đã đổi trạng thái, không thể hủy.",
  hold_not_found: "Không tìm thấy lượt giữ căn.",
  unauthorized: "Phiên đăng nhập đã hết hạn. Đăng nhập lại.",
  invalid_token: "Phiên đăng nhập đã hết hạn. Đăng nhập lại.",
  invalid_input: "Thông tin chưa hợp lệ. Kiểm tra ngày, phòng và tên khách.",
  network: "Mất kết nối. Kiểm tra mạng rồi bấm Thử lại.",
  server: "Máy chủ đang bận. Bấm Thử lại.",
};

export function reserveErrorMessage(code: string): string {
  return MESSAGES[code] ?? `Không giữ được căn (mã: ${code}).`;
}

/** Codes after which the calendar is stale and must be reloaded. */
export const STALE_CALENDAR_CODES: ReadonlySet<string> = new Set(["room_held", "rooms_unavailable"]);
