/** One Zalo account works for several Hosts: pick one; big buttons in the thumb zone. */
import { Box } from "zmp-ui";
import type { HostChoice } from "@villasync/api-contract";

const ROLE_LABEL: Record<HostChoice["role"], string> = { host: "Chủ nhà", ctv: "CTV" };

export function ChooseHostScreen({ hosts, onChoose }: { hosts: HostChoice[]; onChoose: (hostId: number) => void }) {
  return (
    <Box p={4} className="ctv-login">
      <h1 className="ctv-title">Bạn làm việc cho chủ nhà nào?</h1>
      <ul className="ctv-host-list">
        {hosts.map((h) => (
          <li key={h.hostId}>
            <button type="button" className="ctv-pick" onClick={() => onChoose(h.hostId)}>
              <span className="ctv-pick-name">{h.hostName}</span>
              <span className="ctv-pick-meta">{ROLE_LABEL[h.role]}</span>
            </button>
          </li>
        ))}
      </ul>
    </Box>
  );
}
