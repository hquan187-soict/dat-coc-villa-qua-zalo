/**
 * QR screen after a successful hold: booking summary, VietQR image, amount (VND), transfer ref,
 * server-time countdown (15'), primary share/save actions in the thumb bar, and guarded exit/cancel.
 */
import { useCallback, useEffect, useState } from "react";
import { Box, Button } from "zmp-ui";
import { ApiError, NetworkError, cancelHold, requestPaymentQr, type ApiClient, type HoldQr } from "@villasync/api-contract";
import { formatMmSs, formatNightLabel, formatVnTime, formatVnd } from "@villasync/vi-format";
import { useThumbBarHeight } from "../../use_navbar_height";
import { HoldStatusBanner } from "./hold_status_banner";
import { clearStoredHold, loadStoredHold, saveStoredHold } from "./hold_storage";
import { QrImage } from "./qr_image";
import { reserveErrorMessage } from "./reserve_errors";
import { saveQrImage } from "./save_qr_image";
import type { ServerClock } from "./server_clock";
import { ShareCheckLinkButton } from "./share_check_link_button";
import { useCountdown } from "./use_countdown";
import { useHoldPolling } from "./use_hold_polling";

export interface HoldBookingContext {
  propertyName: string; rooms: number[]; checkIn: string; checkOut: string; guestName?: string;
}

export interface HoldQrScreenProps {
  api: ApiClient; clock: ServerClock; hold: HoldQr; hostId?: number; haptic: () => void;
  onNewHold: (keepActive?: boolean) => void; onChangeProperty?: (keepActive?: boolean) => void;
  onHoldChange?: (next: HoldQr) => void; summary?: HoldBookingContext;
  copyText?: (text: string) => Promise<void>; active?: boolean; immediatePoll?: boolean; onTerminal?: () => void;
}

const clipboardCopy = (text: string) => navigator.clipboard.writeText(text);
const toErrCode = (e: unknown) => (e instanceof ApiError ? e.code : e instanceof NetworkError ? "network" : "unknown");

export function HoldQrScreen({ api, clock, hold, hostId = 0, haptic, onNewHold, onChangeProperty, onHoldChange, summary, copyText = clipboardCopy, active = true, immediatePoll = false, onTerminal }: HoldQrScreenProps) {
  const thumbRef = useThumbBarHeight();
  const [qr, setQr] = useState(hold);
  const [qrError, setQrError] = useState<string | null>(null);
  const [loadingQr, setLoadingQr] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [copiedRef, setCopiedRef] = useState(false);
  const [savedHint, setSavedHint] = useState(false);
  const [confirmNew, setConfirmNew] = useState(false);
  const { status, stoppedCode } = useHoldPolling(api, hold.holdId, clock, { immediateOnMount: immediatePoll, active });
  const pending = status === null || status.status === "ACTIVE";
  // A confirmed/cancelled hold has no deadline: no "1 minute left" buzz, no countdown.
  const secondsLeft = useCountdown(qr.softExpiresAt, clock, () => { if (pending) haptic(); }, status?.serverTime);
  useEffect(() => { if (status && status.status !== "ACTIVE") onTerminal?.(); }, [status, onTerminal]);

  const live = secondsLeft > 0 && pending;
  const canCancel = live && (!status || status.receivedAmount === 0);
  const partial = status !== null && status.status === "ACTIVE" && status.receivedAmount > 0 && status.remainingAmount > 0;
  const pct = Math.max(0, Math.min(100, (secondsLeft / 900) * 100));
  const lowTime = secondsLeft > 0 && secondsLeft <= 60;

  const fetchRemainder = useCallback(async () => {
    setLoadingQr(true); setQrError(null);
    try {
      const out = await requestPaymentQr(api, hold.holdId);
      clock.sync(out.serverTimeMs, out.sentAtMs, out.receivedAtMs);
      setQr(out.data);
      const existing = loadStoredHold(hostId, clock.now());
      saveStoredHold(hostId, { hold: out.data, property: existing?.property, summary: existing?.summary ?? summary });
      onHoldChange?.(out.data);
    } catch (e: unknown) { setQrError(toErrCode(e)); } finally { setLoadingQr(false); }
  }, [api, clock, hold.holdId, hostId, onHoldChange, summary]);

  const handleCancelHold = async () => {
    if (cancelling) return;
    setCancelling(true); setQrError(null);
    try {
      await cancelHold(api, hold.holdId);
      clearStoredHold(hostId); onTerminal?.(); onNewHold(false);
    } catch (e: unknown) { setQrError(toErrCode(e)); } finally { setCancelling(false); }
  };

  const copyRef = async () => { try { await copyText(qr.paymentRef); setCopiedRef(true); } catch { setQrError("copy_failed"); } };
  const downloadQr = async () => { setQrError(null); try { await saveQrImage(qr.qr, qr.paymentRef); setSavedHint(true); } catch { setQrError("save_failed"); } };

  const errorText = qrError === "copy_failed" ? "Không chép được, hãy chọn mã CK để chép tay."
    : qrError === "save_failed" ? "Không lưu được ảnh QR. Chụp màn hình hoặc chạm giữ ảnh QR để lưu."
    : qrError ? reserveErrorMessage(qrError) : null;

  return (
    <Box className="ctv-screen" p={4}>
      {!live && onChangeProperty ? <button type="button" className="ctv-back" onClick={() => onChangeProperty(false)}>‹ Chọn căn khác</button> : null}
      <div className="ctv-qr-head">
        <h1 className="ctv-title">Mã cọc giữ căn</h1>
        {live && !confirmNew ? <button type="button" className="ctv-retry" onClick={() => setConfirmNew(true)}>Giữ căn mới</button> : null}
      </div>
      {summary ? (
        <p className="ctv-hold-meta">
          <strong>{summary.propertyName}</strong> · phòng {summary.rooms.map((r) => r + 1).join(", ")} · {formatNightLabel(summary.checkIn)} → {formatNightLabel(summary.checkOut)}
          {summary.guestName ? <> · Khách: <strong>{summary.guestName}</strong></> : null}
        </p>
      ) : null}
      <p className="ctv-amount">{formatVnd(qr.amount)}</p>
      <p>Nội dung CK: <strong className="ctv-ref">{qr.paymentRef}</strong></p>
      {live ? <QrImage payload={qr.qr} alt="Mã VietQR đặt cọc" /> : null}
      {pending ? (
        <div className={`ctv-countdown${lowTime ? " ctv-countdown-low" : ""}`}>
          <p>Giữ căn đến {formatVnTime(qr.softExpiresAt)} · còn <span role="timer" aria-live="off">{formatMmSs(secondsLeft)}</span></p>
          <span className="ctv-countdown-track" aria-hidden="true"><i style={{ width: `${pct}%` }} /></span>
        </div>
      ) : null}
      <HoldStatusBanner status={status} secondsLeft={secondsLeft} stoppedCode={stoppedCode} />
      {lowTime && live ? <span className="sr-only" role="status">Còn dưới 1 phút giữ căn</span> : null}
      {live ? <p className="ctv-hint">Có thể chuyển qua Zalo gửi ảnh; quay lại tab này mã QR vẫn giữ nguyên.</p> : null}
      {savedHint ? <p className="ctv-hint">Nếu máy chưa tự tải, chạm giữ trực tiếp vào ảnh QR để lưu.</p> : null}
      {errorText ? <p role="alert">{errorText}</p> : null}
      {live ? <ShareCheckLinkButton api={api} holdId={hold.holdId} copyText={copyText} /> : null}
      {canCancel && !confirmNew ? <button type="button" className="ctv-retry" onClick={() => setConfirmNew(true)}>Hủy giữ căn</button> : null}
      <div className="ctv-thumb-bar" ref={thumbRef}>
        {partial && !(confirmNew && live) ? (
          <Button fullWidth size="large" loading={loadingQr} disabled={!live || !status.payable || loadingQr} onClick={() => void fetchRemainder()}>QR phần còn lại</Button>
        ) : null}
        {confirmNew && live ? (
          <>
            <p className="ctv-hint">Mã giữ vẫn khóa phòng tới {formatVnTime(qr.softExpiresAt)} nếu khách chưa chuyển khoản.</p>
            <Button fullWidth size="large" disabled={cancelling} onClick={() => onNewHold(true)}>Thoát màn hình QR</Button>
            {canCancel ? <Button fullWidth size="large" variant="secondary" loading={cancelling} disabled={cancelling} onClick={() => void handleCancelHold()}>Xác nhận hủy giữ căn</Button> : null}
            <Button fullWidth size="large" variant="tertiary" disabled={cancelling} onClick={() => setConfirmNew(false)}>Quay lại</Button>
          </>
        ) : live ? (
          <div className="ctv-thumb-pair">
            <Button fullWidth size="large" variant="secondary" onClick={() => void copyRef()}>{copiedRef ? "Đã chép mã CK" : "Chép mã CK"}</Button>
            <Button fullWidth size="large" onClick={() => void downloadQr()}>Lưu ảnh QR</Button>
          </div>
        ) : (
          <Button fullWidth size="large" variant="secondary" onClick={() => onNewHold(false)}>Giữ căn mới</Button>
        )}
      </div>
    </Box>
  );
}
