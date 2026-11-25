/**
 * Haptic nudge for the last minute of a hold. iOS WebKit has no navigator.vibrate: guarded, never
 * throws. Inside Zalo the zmp-sdk vibrate needs a per-app permission, so the web API is used.
 */
export interface VibrationTarget {
  vibrate?: (pattern: number) => boolean;
}

export function vibrateOnce(target: VibrationTarget = globalThis.navigator): void {
  if (typeof target.vibrate === "function") target.vibrate(100);
}
