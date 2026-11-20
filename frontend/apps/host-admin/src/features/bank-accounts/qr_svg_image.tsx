"use client";
/** VietQR payload -> SVG data URL (no canvas). The payload comes from the server as-is. */
import { useEffect, useState } from "react";
import QRCode from "qrcode";

export function QrSvgImage({ payload, alt }: { payload: string; alt: string }) {
  const [src, setSrc] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    setSrc(null);
    setFailed(false);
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

  if (failed) return <p className="font-semibold text-red-700">Không tạo được mã QR — chuyển khoản tay theo thông tin bên cạnh.</p>;
  if (!src) return <div className="h-56 w-56 bg-slate-100" aria-busy="true" />;
  return <img src={src} alt={alt} width={224} height={224} className="h-56 w-56" />;
}
