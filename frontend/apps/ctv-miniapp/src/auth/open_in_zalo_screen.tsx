/** Production build opened in a plain browser: login exists only inside Zalo. */
import { Box, Text } from "zmp-ui";

export function OpenInZaloScreen() {
  return (
    <Box p={4} className="ctv-login">
      <Text.Title size="large">Mở trong Zalo</Text.Title>
      <p className="ctv-summary">Lịch giữ căn chỉ dùng được trong ứng dụng Zalo. Hãy mở Mini App từ Zalo.</p>
    </Box>
  );
}
