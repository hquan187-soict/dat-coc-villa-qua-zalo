/**
 * QR screen after a successful hold: VietQR image, amount (VND), transfer ref, server-time
 * countdown to soft TTL (15'), one vibration at 60s, polling until a terminal state, and the
 * "QR phần còn lại" button after a partial deposit. Expired -> QR hidden + button locked.
 */
import { useCallback, useState } from "react";
import { Box, Button, Text } from "zmp-ui";
import { ApiError, NetworkError, requestPaymentQr, type ApiClient, type HoldQr } from "@villasync/api-contract";
import { HoldStatusBanner } from "./hold_status_banner";
import { QrImage } from "./qr_image";
import { ShareCheckLinkButton } from "./share_check_link_button";
import { reserveErrorMessage } from "./reserve_errors";
import type { ServerClock } from "./server_clock";
import { useCountdown } from "./use_countdown";
import { useHoldPolling } from "./use_hold_polling";
import { formatMmSs, formatVnTime, formatVnd } from "@villasync/vi-format";

export interface HoldQrScreenProps {
  api: ApiClient;
  clock: ServerClock;
  hold: HoldQr;
  haptic: () => void;
  onNewHold: () => void;
  /** Clipboard port (tests inject one); default navigator.clipboard. */
  copyText?: (text: string) => Promise<void>;
}

const clipboardCopy = (text: string) => navigator.clipboard.writeText(text);

export function HoldQrScreen({ api, clock, hold, haptic, onNewHold, copyText = clipboardCopy }: HoldQrScreenProps) {
  const [qr, setQr] = useState(hold);
  const [qrError, setQrError] = useState<string | null>(null);
  const [loadingQr, setLoadingQr] = useState(false);
  const { status } = useHoldPolling(api, hold.holdId, clock);
  const secondsLeft = useCountdown(qr.softExpiresAt, clock, haptic, status?.serverTime);
  const live = secondsLeft > 0 && (status === null || status.status === "ACTIVE");
  const partial = status !== null && status.status === "ACTIVE" && status.receivedAmount > 0 && status.remainingAmount > 0;

  const fetchRemainder = useCallback(async () => {
    setLoadingQr(true);
    setQrError(null);
    try {
      const out = await requestPaymentQr(api, hold.holdId);
      clock.sync(out.serverTimeMs, out.sentAtMs, out.receivedAtMs);
      setQr(out.data);
    } catch (e: unknown) {
      setQrError(e instanceof ApiError ? e.code : e instanceof NetworkError ? "network" : "unknown");
    } finally {
      setLoadingQr(false);
    }
  }, [api, clock, hold.holdId]);

  return (
    <Box className="ctv-screen" p={4}>
      <Text.Title size="large">Mã cọc giữ căn</Text.Title>
      <p className="ctv-amount">{formatVnd(qr.amount)}</p>
      <p>
        Nội dung CK: <strong className="ctv-ref">{qr.paymentRef}</strong>
      </p>
      {live ? <QrImage payload={qr.qr} alt="Mã VietQR đặt cọc" /> : null}
      <p className="ctv-countdown">
        Giữ căn đến {formatVnTime(qr.softExpiresAt)} · còn <span role="timer" aria-live="off">{formatMmSs(secondsLeft)}</span>
      </p>
      <HoldStatusBanner status={status} secondsLeft={secondsLeft} />
      {qrError ? <p role="alert">{reserveErrorMessage(qrError)}</p> : null}
      {live ? <ShareCheckLinkButton api={api} holdId={hold.holdId} copyText={copyText} /> : null}
      <div className="ctv-thumb-bar">
        {partial ? (
          <Button fullWidth size="large" loading={loadingQr} disabled={!live || !status.payable || loadingQr} onClick={() => void fetchRemainder()}>
            QR phần còn lại
          </Button>
        ) : null}
        <Button fullWidth size="large" variant="secondary" onClick={onNewHold}>
          Giữ căn mới
        </Button>
      </div>
    </Box>
  );
}
