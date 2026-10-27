/**
 * Server clock (W11): the countdown never trusts the device clock. offset = serverTime minus the
 * request midpoint (half-RTT compensation), refreshed on every response that carries a time.
 */
export interface ServerClock {
  /** Estimated server time in ms. */
  now(): number;
  /** serverTimeMs null (no time in the response) keeps the previous offset. */
  sync(serverTimeMs: number | null, sentAtMs: number, receivedAtMs: number): void;
}

export function createServerClock(deviceNow: () => number = () => Date.now()): ServerClock {
  let offset = 0;
  return {
    now: () => deviceNow() + offset,
    sync(serverTimeMs, sentAtMs, receivedAtMs) {
      if (serverTimeMs === null) return;
      offset = serverTimeMs - (sentAtMs + receivedAtMs) / 2;
    },
  };
}
