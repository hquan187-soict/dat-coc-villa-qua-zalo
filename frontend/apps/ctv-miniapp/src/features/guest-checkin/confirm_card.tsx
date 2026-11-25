/** The check-in confirmation: name + the four last CCCD digits + the stay, before saving. */
import type { Arrival } from "@villasync/api-contract";
import type { CheckinPayload } from "@villasync/cccd-core";
import { Box, Button } from "zmp-ui";
import { formatNightLabel } from "@villasync/vi-format";
import { maskCccd } from "./cccd_mask";

/**
 * What the CTV is about to submit. A scan also carries the four ASM profile fields; the
 * card still shows only name + masked CCCD, so a bystander cannot read the guest's address.
 */
export type PendingCheckin = CheckinPayload;

interface Props {
  pending: PendingCheckin;
  booking: Arrival;
  busy: boolean;
  error?: string | null;
  onConfirm: () => void;
  onCancel: () => void;
}

/**
 * The screen's one question: "đúng người đang đứng trước mặt không?". So the name is the biggest
 * thing on it and the four last digits sit right under it, labelled, for the CTV to read off the
 * physical card.
 */
export function ConfirmCard({ pending, booking, busy, error, onConfirm, onCancel }: Props) {
  return (
    <Box p={4} className="ctv-screen ctv-confirm ctv-page">
      <h1 className="ctv-title">Xác nhận khách</h1>
      <p className="ctv-confirm-name">{pending.fullName}</p>
      <p className="ctv-hint">4 số cuối trên thẻ</p>
      <p className="ctv-confirm-cccd" aria-label="Bốn số cuối CCCD">{maskCccd(pending.idNumber)}</p>
      <dl className="ctv-facts">
        <dt>Khách đặt</dt>
        <dd>{booking.guestName}</dd>
        <dt>Căn</dt>
        <dd>{booking.propertyName}</dd>
        <dt>Phòng</dt>
        <dd>{booking.rooms.map((r) => r + 1).join(", ")}</dd>
        <dt>Ở lại</dt>
        <dd>
          {formatNightLabel(booking.checkIn)} → {formatNightLabel(booking.checkOut)}
        </dd>
      </dl>
      {error ? <p role="alert" className="ctv-banner ctv-banner-warn">{error}</p> : null}
      <div className="ctv-thumb-bar">
        <Button fullWidth size="large" loading={busy} onClick={onConfirm}>Xác nhận check-in</Button>
        <Button fullWidth size="large" variant="secondary" disabled={busy} onClick={onCancel}>Hủy</Button>
      </div>
    </Box>
  );
}
