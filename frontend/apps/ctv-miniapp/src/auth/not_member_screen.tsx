/** No active membership (never invited, or revoked): join with an invite code, or retry. */
import { Box, Button } from "zmp-ui";
import { InviteJoinForm, type JoinOutcome } from "./invite_join_form";

interface Props {
  onRetry: () => void;
  onJoin: (code: string, displayName: string) => Promise<JoinOutcome>;
}

export function NotMemberScreen({ onRetry, onJoin }: Props) {
  return (
    <Box p={4} className="ctv-login">
      <h1 className="ctv-title">Chưa có quyền vào lịch</h1>
      <p className="ctv-sub">Tài khoản Zalo này chưa là CTV của chủ nhà nào. Nhập mã mời chủ nhà gửi qua Zalo.</p>
      <InviteJoinForm onJoin={onJoin} />
      <Button fullWidth size="large" variant="tertiary" onClick={onRetry}>Thử lại</Button>
    </Box>
  );
}
