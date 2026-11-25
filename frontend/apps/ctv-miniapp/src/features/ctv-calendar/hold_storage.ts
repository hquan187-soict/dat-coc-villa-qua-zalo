/**
 * Short-lived sessionStorage backup of an in-progress hold, scoped per hostId, so reloading the
 * Zalo WebView after switching to guest chat keeps a one-tap way back to the live VietQR screen.
 * Strips guestName before persisting so zero guest PII touches Web Storage.
 */
import { holdQrSchema, type HoldQr, type Property } from "@villasync/api-contract";
import type { HoldBookingContext } from "./hold_qr_screen";

const keyFor = (hostId: number) => `villasync.ctv.activeHold.${hostId}`;

export type StoredHoldSummary = Omit<HoldBookingContext, "guestName">;

export interface StoredHold {
  hold: HoldQr;
  property?: Property;
  summary?: StoredHoldSummary;
}

function stripSummary(summary?: HoldBookingContext): StoredHoldSummary | undefined {
  if (!summary) return undefined;
  return {
    propertyName: summary.propertyName,
    rooms: summary.rooms,
    checkIn: summary.checkIn,
    checkOut: summary.checkOut,
  };
}

export function loadStoredHold(hostId: number, nowMs: number): StoredHold | null {
  const key = keyFor(hostId);
  try {
    const raw = globalThis.sessionStorage?.getItem(key);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as { hold?: unknown; property?: Property; summary?: HoldBookingContext };
    const hold = holdQrSchema.parse(parsed.hold);
    if (Date.parse(hold.hardExpiresAt) <= nowMs) {
      globalThis.sessionStorage?.removeItem(key);
      return null;
    }
    return { hold, property: parsed.property, summary: stripSummary(parsed.summary) };
  } catch {
    return null;
  }
}

export function saveStoredHold(hostId: number, item: { hold: HoldQr; property?: Property; summary?: HoldBookingContext }): void {
  const safe: StoredHold = { hold: item.hold, property: item.property, summary: stripSummary(item.summary) };
  try {
    globalThis.sessionStorage?.setItem(keyFor(hostId), JSON.stringify(safe));
  } catch {
    // WebView storage quota/disabled: active hold stays in component state without crashing.
  }
}

export function clearStoredHold(hostId: number): void {
  try {
    globalThis.sessionStorage?.removeItem(keyFor(hostId));
  } catch {
    // Ignore restricted WebView storage errors on cleanup.
  }
}

export function watchStoredHold(stored: StoredHold, nowMs: number, sync: () => void): () => void {
  const msLeft = Math.max(0, Date.parse(stored.hold.hardExpiresAt) - nowMs);
  const id = window.setTimeout(sync, msLeft + 250);
  document.addEventListener("visibilitychange", sync);
  return () => {
    window.clearTimeout(id);
    document.removeEventListener("visibilitychange", sync);
  };
}
