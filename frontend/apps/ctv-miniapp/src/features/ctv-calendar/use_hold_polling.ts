/**
 * Polls GET /api/holds/{id} (W3): every 5s, network/5xx errors back off ×2 up to 30s, skipped
 * while the page is hidden, stops for good on a terminal state or a 4xx. Each answer re-syncs
 * the server clock so the countdown follows server time.
 */
import { useEffect, useState } from "react";
import { ApiError, NetworkError, getHoldStatus, type ApiClient, type HoldStatus } from "@villasync/api-contract";
import type { ServerClock } from "./server_clock";

export const POLL_BASE_MS = 5_000;
export const POLL_MAX_MS = 30_000;
const TERMINAL: ReadonlySet<HoldStatus["status"]> = new Set(["CONFIRMED", "LATE_PAYMENT", "EXPIRED"]);

export interface PollState {
  status: HoldStatus | null;
  /** Fixed error code once polling stopped on a client error (e.g. hold_not_found). */
  stoppedCode: string | null;
}

export function useHoldPolling(api: ApiClient, holdId: number, clock: ServerClock): PollState {
  const [state, setState] = useState<PollState>({ status: null, stoppedCode: null });

  useEffect(() => {
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let delay = POLL_BASE_MS;
    const schedule = (ms: number) => {
      timer = setTimeout(() => {
        tick().catch((e: unknown) => {
          if (!cancelled) setState((s) => ({ ...s, stoppedCode: e instanceof Error ? e.name : "unknown" }));
        });
      }, ms);
    };
    const tick = async () => {
      if (typeof document !== "undefined" && document.hidden) return schedule(POLL_BASE_MS);
      try {
        const out = await getHoldStatus(api, holdId);
        if (cancelled) return;
        clock.sync(out.serverTimeMs, out.sentAtMs, out.receivedAtMs);
        setState({ status: out.data, stoppedCode: null });
        if (TERMINAL.has(out.data.status)) return;
        delay = POLL_BASE_MS;
      } catch (e: unknown) {
        if (cancelled) return;
        const transient = e instanceof NetworkError || (e instanceof ApiError && e.status >= 500);
        if (!transient) {
          setState((s) => ({ ...s, stoppedCode: e instanceof ApiError ? e.code : "unknown" }));
          return;
        }
        delay = Math.min(delay * 2, POLL_MAX_MS);
      }
      schedule(delay);
    };
    schedule(POLL_BASE_MS);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [api, holdId, clock]);

  return state;
}
