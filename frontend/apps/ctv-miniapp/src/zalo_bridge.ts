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
