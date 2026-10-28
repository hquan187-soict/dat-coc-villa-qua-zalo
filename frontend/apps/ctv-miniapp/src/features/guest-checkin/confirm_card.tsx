import { Box, Button, Text } from "zmp-ui";
import { maskCccd } from "./cccd_mask";

export interface PendingCheckin {
  idNumber: string;
  fullName: string;
}

interface Props {
  pending: PendingCheckin;
  propertyName: string;
  busy: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

/** Shows the name + masked CCCD for the CTV to eyeball against the physical card before saving. */
export function ConfirmCard({ pending, propertyName, busy, onConfirm, onCancel }: Props) {
  return (
    <Box p={4} className="ctv-screen ctv-confirm">
      <Text.Title size="large">Xác nhận khách</Text.Title>
      <p className="ctv-confirm-name">{pending.fullName}</p>
      <p className="ctv-confirm-cccd" aria-label="Bốn số cuối CCCD">{maskCccd(pending.idNumber)}</p>
      <p className="ctv-summary">{propertyName}</p>
      <div className="ctv-thumb-bar">
        <Button fullWidth size="large" loading={busy} onClick={onConfirm}>Xác nhận check-in</Button>
        <Button fullWidth size="large" variant="secondary" disabled={busy} onClick={onCancel}>Hủy</Button>
      </div>
    </Box>
  );
}
