/** One-tap resume banner when an unexpired active hold exists in sessionStorage after WebView reload. */
import { formatVnTime } from "@villasync/vi-format";
import type { StoredHold } from "./hold_storage";

export function ActiveHoldBanner({ stored, onResume }: { stored: StoredHold; onResume: () => void }) {
  return (
    <div className="ctv-active-hold" role="region" aria-label="Phiên giữ căn đang mở">
      <span>
        <strong>Đang giữ: {stored.summary?.propertyName ?? <span className="ctv-mono">{stored.hold.paymentRef}</span>}</strong>
        <br />
        <span className="ctv-pick-meta"><span className="ctv-mono">{stored.hold.paymentRef}</span> · tới {formatVnTime(stored.hold.softExpiresAt)}</span>
      </span>
      <button type="button" className="ctv-retry" onClick={onResume}>Mở lại mã QR</button>
    </div>
  );
}
