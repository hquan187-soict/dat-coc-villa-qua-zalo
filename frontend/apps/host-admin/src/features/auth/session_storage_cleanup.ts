/**
 * Host admin session helpers: server-clock refresh scheduling and clearing host-scoped UI state
 * from sessionStorage on logout.
 */
export const RETRY_REFRESH_MS = 15_000;

export function nextRefreshDelayMs(expiresAtIso: string, serverTimeMs: number | null): number {
  const nowMs = serverTimeMs ?? Date.now();
  return Math.max(30_000, Date.parse(expiresAtIso) - nowMs - 120_000);
}

export function clearHostSessionStorage(): void {
  try {
    const storage = globalThis.sessionStorage;
    if (!storage) return;
    const keys: string[] = [];
    for (let i = 0; i < storage.length; i += 1) {
      const k = storage.key(i);
      if (k?.startsWith("villasync.host.")) keys.push(k);
    }
    for (const k of keys) storage.removeItem(k);
  } catch (e: unknown) {
    if (!(e instanceof Error)) throw e;
  }
}
