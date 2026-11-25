/**
 * Renders a VietQR payload as a PNG data URL so long-press on iOS/Android saves directly to Photos.
 * The payload is the server's string as-is; it is never logged.
 */
import { useEffect, useState } from "react";
import QRCode from "qrcode";

export function QrImage({ payload, alt }: { payload: string; alt: string }) {
  const [src, setSrc] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    setSrc(null);
    setFailed(false);
    QRCode.toDataURL(payload, { width: 480, margin: 2, errorCorrectionLevel: "M", color: { dark: "#10201b", light: "#ffffff" } })
      .then((url) => {
        if (!cancelled) setSrc(url);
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
