/** No active membership (never invited, or revoked). Invite code entry arrives with TASK 2/6. */
import { Box, Button, Text } from "zmp-ui";

export function NotMemberScreen({ onRetry }: { onRetry: () => void }) {
  return (
    <Box p={4} className="ctv-login">
      <Text.Title size="large">Chưa có quyền vào lịch</Text.Title>
      <p className="ctv-summary">Tài khoản Zalo này chưa là CTV của chủ nhà nào. Nhờ chủ nhà gửi mã mời, rồi bấm “Thử lại”.</p>
      <Button fullWidth size="large" onClick={onRetry}>Thử lại</Button>
    </Box>
  );
}
