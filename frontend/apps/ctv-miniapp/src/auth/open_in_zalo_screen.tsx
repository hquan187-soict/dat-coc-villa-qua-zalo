/** Production build opened in a plain browser: login exists only inside Zalo. */
import { Box } from "zmp-ui";

export function OpenInZaloScreen() {
  return (
    <Box p={4} className="ctv-login">
      <h1 className="ctv-title">Mở trong Zalo</h1>
      <p className="ctv-sub">Lịch giữ căn chỉ dùng được trong ứng dụng Zalo. Hãy mở Mini App từ Zalo.</p>
    </Box>
  );
}
