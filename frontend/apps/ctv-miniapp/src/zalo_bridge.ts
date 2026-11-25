import type { ZaloAuthPort } from "./auth/zalo_session";
import type { ScanPort } from "./features/guest-checkin/scan_port";

/**
 * zmp-sdk calls happen only after the app has mounted (readiness) and only inside Zalo: the SDK
 * fires its own `login` on load and leaves the rejection unhandled outside Zalo, so it is not even
 * imported there. Detection mirrors the SDK (appEnv/getEnv: /zalo/ in the user agent).
 * Failures are reported as `false`, never thrown into the UI.
 */
export function isInsideZalo(userAgent: string = globalThis.navigator?.userAgent ?? ""): boolean {
  return /zalo/i.test(userAgent);
}

export async function setZaloTitle(title: string): Promise<boolean> {
  if (!isInsideZalo()) return false;
  try {
    const { setNavigationBarTitle } = await import("zmp-sdk");
    await setNavigationBarTitle({ title });
    return true;
  } catch (e: unknown) {
    if (import.meta.env.DEV) console.info("zmp-sdk call failed:", e instanceof Error ? e.name : typeof e);
    return false;
  }
}

export async function saveZaloImage(imageBase64Data: string): Promise<boolean> {
  if (!isInsideZalo()) return false;
  try {
    const { saveImageToGallery } = await import("zmp-sdk");
    await saveImageToGallery({ imageBase64Data });
    return true;
  } catch (e: unknown) {
    if (import.meta.env.DEV) console.info("zmp-sdk call failed:", e instanceof Error ? e.name : typeof e);
    return false;
  }
}

export type ZaloCameraPermission = "granted" | "denied" | "unknown";

/**
 * Zalo's own camera gate (requestCameraPermission): inside Zalo the webview may refuse
 * getUserMedia until the Mini App has asked through the SDK. "unknown" = not inside Zalo, or the
 * SDK call itself failed (an older Zalo): the caller then still tries the camera directly.
 */
export async function requestZaloCamera(): Promise<ZaloCameraPermission> {
  if (!isInsideZalo()) return "unknown";
  try {
    const { requestCameraPermission } = await import("zmp-sdk");
    const { userAllow } = await requestCameraPermission({});
    return userAllow ? "granted" : "denied";
  } catch (e: unknown) {
    if (import.meta.env.DEV) console.info("zmp-sdk call failed:", e instanceof Error ? e.name : typeof e);
    return "unknown";
  }
}

/** getAccessToken() (zmp-sdk ≥ 2.35, no permission prompt); rejects outside Zalo. */
export const zmpAuthPort: ZaloAuthPort = {
  async getAccessToken() {
    if (!isInsideZalo()) throw new Error("zmp-sdk is only available inside Zalo");
    const { getAccessToken } = await import("zmp-sdk");
    return getAccessToken();
  },
};

/** scanQRCode() native (zaloOnly) -> QR content string; rejects outside Zalo. Unverified assumption:
 * Zalo does not persist images. Use WASM until verified. */
export const zmpScanPort: ScanPort = async () => {
  if (!isInsideZalo()) throw new Error("scanQRCode is only available inside Zalo");
  const { scanQRCode } = await import("zmp-sdk");
  const { content } = await scanQRCode();
  return content;
};
