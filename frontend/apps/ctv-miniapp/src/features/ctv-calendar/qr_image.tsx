/**
 * Renders a VietQR payload as an SVG image (no canvas: same output in Zalo webview and tests).
 * The payload is the server's string as-is; it is never logged.
 */
import { useEffect, useState } from "react";
import QRCode from "qrcode";

export function QrImage({ payload, alt }: { payload: string; alt: string }) {
  const [src, setSrc] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    QRCode.toString(payload, { type: "svg", errorCorrectionLevel: "M", margin: 2 })
      .then((svg) => {
        if (!cancelled) setSrc(`data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`);
      })
      .catch(() => {
        if (!cancelled) setFailed(true);
      });
    return () => {
      cancelled = true;
    };
  }, [payload]);

  if (failed) return <p role="alert">Không tạo được mã QR. Bấm "Giữ căn mới" để thử lại.</p>;
  if (!src) return <div className="ctv-qr-placeholder" aria-busy="true" />;
  return <img className="ctv-qr" src={src} alt={alt} width={240} height={240} />;
}
