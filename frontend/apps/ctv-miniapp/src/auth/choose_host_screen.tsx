/** One Zalo account works for several Hosts (V2/X2): pick one; big buttons in the thumb zone. */
import { Box, Button, Text } from "zmp-ui";
import type { HostChoice } from "@villasync/api-contract";

const ROLE_LABEL: Record<HostChoice["role"], string> = { host: "Chủ nhà", ctv: "CTV" };

export function ChooseHostScreen({ hosts, onChoose }: { hosts: HostChoice[]; onChoose: (hostId: number) => void }) {
  return (
    <Box p={4} className="ctv-login">
      <Text.Title size="large">Bạn làm việc cho chủ nhà nào?</Text.Title>
      <ul className="ctv-host-list">
        {hosts.map((h) => (
          <li key={h.hostId}>
            <Button fullWidth size="large" variant="secondary" onClick={() => onChoose(h.hostId)}>
              {h.hostName} — {ROLE_LABEL[h.role]}
            </Button>
          </li>
        ))}
      </ul>
    </Box>
  );
}
