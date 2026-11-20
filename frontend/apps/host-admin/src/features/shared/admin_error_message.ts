/**
 * Maps backend ApiError codes and NetworkError to clear Vietnamese messages so raw snake_case
 * error codes or "(mã: network)" never leak into Host admin screens.
 */
import { ApiError, NetworkError } from "@villasync/api-contract";

const CODE_MESSAGES: Record<string, string> & { network: string; unauthorized: string; forbidden: string; too_many_rows: string; rate_limited: string } = {
  network: "Không kết nối được máy chủ. Kiểm tra mạng rồi thử lại.",
  unauthorized: "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.",
  invalid_token: "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.",
  no_session: "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.",
  forbidden: "Tài khoản này không có quyền thực hiện thao tác này.",
  rate_limited: "Thao tác quá nhanh. Vui lòng thử lại sau ít phút.",
  export_deadline_passed: "Đã quá hạn 23:00 giờ Việt Nam của ngày khách đến. Vui lòng kiểm tra lại khoảng ngày xuất.",
  too_many_rows: "Khoảng ngày này có hơn 5.000 lượt khách. Chọn khoảng ngày ngắn hơn rồi tải từng phần.",
  invalid_range: "Khoảng ngày không hợp lệ (tối đa 366 ngày, Từ ngày không sau Đến ngày).",
  export_failed: "Không tải được tệp báo cáo lưu trú. Vui lòng thử lại.",
  hold_not_cancellable: "Lượt giữ căn này đã nhận tiền hoặc không còn ở trạng thái đang giữ nên không thể hủy.",
  hold_not_found: "Không tìm thấy lượt giữ căn.",
  already_exists: "Tài khoản này đã có trong danh sách.",
  already_verified: "Tài khoản này đã được xác minh rồi.",
  too_many_accounts: "Tối đa 10 tài khoản đang dùng. Thu hồi bớt rồi thêm.",
  no_verified_bank_account: "Cần ít nhất 1 tài khoản nhận tiền đã xác minh (mục Tài khoản nhận tiền).",
  too_many_invites: "Đã có 20 mã chưa dùng. Chờ mã cũ hết hạn (48 giờ) rồi tạo tiếp.",
  property_not_found: "Không tìm thấy căn hộ.",
  invalid_rooms: "Danh sách phòng mở bán không hợp lệ.",
  invalid_room_count: "Số phòng phải từ 1 đến 64.",
  invalid_name: "Tên căn 1–120 ký tự, không chứa ký tự điều khiển.",
  invalid_address: "Địa chỉ tối đa 300 ký tự, không chứa ký tự điều khiển.",
  invalid_rate: "Mức giá không hợp lệ (phải từ 1 đến 1.000.000.000 ₫).",
  invalid_percent: "Phần trăm cọc phải từ 1 đến 100%.",
  already_checked_in: "Khách này đã check-in rồi.",
  booking_not_found: "Không tìm thấy booking.",
  checkin_not_allowed: "Chưa thể check-in booking này.",
  invalid_cccd: "Số CCCD không hợp lệ.",
  invalid_full_name: "Tên khách không hợp lệ.",
  invalid_guest_profile: "Thông tin hồ sơ không hợp lệ.",
  bad_response: "Dữ liệu phản hồi từ máy chủ không hợp lệ.",
};

export function adminErrorMessage(err: unknown, fallback = "Máy chủ đang bận hoặc gặp sự cố. Vui lòng thử lại."): string {
  if (err instanceof NetworkError) return CODE_MESSAGES.network;
  if (err instanceof ApiError) {
    const known = CODE_MESSAGES[err.code];
    if (known) return known;
    if (err.status === 401) return CODE_MESSAGES.unauthorized;
    if (err.status === 403) return CODE_MESSAGES.forbidden;
    if (err.status === 413) return CODE_MESSAGES.too_many_rows;
    if (err.status === 429) return CODE_MESSAGES.rate_limited;
  }
  return fallback;
}
