/**
 * TrustStay check link for this deposit: fetch the ticket, copy the link for the CTV to
 * paste into the guest chat. If the webview blocks the clipboard, the link is shown for a manual
 * long-press copy. The link is valid until the hold's hard TTL.
 */
import { useState } from "react";
import { Button } from "zmp-ui";
import { ApiError, getHoldTicket, type ApiClient } from "@villasync/api-contract";

interface Props {
  api: ApiClient;
  holdId: number;
  copyText: (text: string) => Promise<void>;
}

export function ShareCheckLinkButton({ api, holdId, copyText }: Props) {
  const [busy, setBusy] = useState(false);
  const [url, setUrl] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const share = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    setCopied(false);
    try {
      const link = await getHoldTicket(api, holdId);
      setUrl(link.url);
      try {
        await copyText(link.url);
        setCopied(true);
      } catch (e: unknown) {
        // Clipboard blocked (some webviews): the link stays on screen for a manual copy.
        if (import.meta.env.DEV) console.info("clipboard write failed:", e instanceof Error ? e.name : typeof e);
        setCopied(false);
      }
    } catch (e: unknown) {
      setError(e instanceof ApiError && e.code === "hold_not_payable" ? "Giữ căn đã hết hạn trả cọc — không gửi link nữa."
        : e instanceof ApiError && e.status === 404 && e.code === "unknown" ? "Chủ nhà chưa bật TrustStay — gửi mã QR cho khách như bình thường."
        : "Không lấy được link. Thử lại.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="ctv-share">
      <Button fullWidth size="large" variant="secondary" loading={busy} onClick={() => void share()}>Gửi link kiểm tra cho khách</Button>
      {copied ? <p className="ctv-banner ctv-banner-ok" role="status">Đã chép link — dán vào tin nhắn cho khách.</p> : null}
      {url && !copied ? (
        <p className="ctv-banner">Giữ ngón tay lên link để chép: <span className="ctv-link">{url}</span></p>
      ) : null}
      {error ? <p role="alert">{error}</p> : null}
    </div>
  );
}
