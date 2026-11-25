/**
 * Saves a VietQR PNG to the phone gallery via zmp-sdk inside Zalo, falling back to an <a download>
 * link in plain browsers.
 */
import QRCode from "qrcode";
import { saveZaloImage } from "../../zalo_bridge";

export async function saveQrImage(payload: string, ref: string): Promise<void> {
  const url = await QRCode.toDataURL(payload, {
    width: 512,
    margin: 3,
    errorCorrectionLevel: "M",
    color: { dark: "#10201b", light: "#ffffff" },
  });
  if (await saveZaloImage(url)) return;
  const a = document.createElement("a");
  a.href = url;
  a.download = `vietqr-${ref}.png`;
  a.click();
}
