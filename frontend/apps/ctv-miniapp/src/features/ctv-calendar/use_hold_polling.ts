/**
 * Polls GET /api/holds/{id}: every 5s, network/5xx errors back off ×2 up to 30s, skipped
 * while the page is hidden, stops for good on a terminal state or a 4xx. Each answer re-syncs
 * the server clock so the countdown follows server time.
 */
import { useEffect, useRef, useState } from "react";
import { ApiError, NetworkError, getHoldStatus, type ApiClient, type HoldStatus } from "@villasync/api-contract";
import type { ServerClock } from "./server_clock";

export const POLL_BASE_MS = 5_000;
export const POLL_MAX_MS = 30_000;
const TERMINAL: ReadonlySet<HoldStatus["status"]> = new Set(["CONFIRMED", "LATE_PAYMENT", "EXPIRED", "CANCELLED"]);

export interface PollState {
  status: HoldStatus | null;
  /** Fixed error code once polling stopped on a client error (e.g. hold_not_found). */
  stoppedCode: string | null;
}

export interface PollOptions {
  immediateOnMount?: boolean;
  active?: boolean;
}

export function useHoldPolling(api: ApiClient, holdId: number, clock: ServerClock, opts: PollOptions = {}): PollState {
  const { immediateOnMount = false, active = true } = opts;
  const [state, setState] = useState<PollState>({ status: null, stoppedCode: null });
  const pokeRef = useRef<(() => void) | null>(null);
  const wasActive = useRef(active);

  useEffect(() => {
    let cancelled = false;
    let finished = false;
    let inFlight = false;
    const ac = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    let delay = POLL_BASE_MS;
    const schedule = (ms: number) => {
      if (timer !== undefined) clearTimeout(timer);
      timer = setTimeout(() => {
        tick().catch((e: unknown) => {
          if (!cancelled) setState((s) => ({ ...s, stoppedCode: e instanceof Error ? e.name : "unknown" }));
        });
      }, ms);
    };
    const tick = async () => {
      if (inFlight || cancelled || finished) return;
      if (typeof document !== "undefined" && document.hidden) return schedule(POLL_BASE_MS);
      inFlight = true;
      try {
        const out = await getHoldStatus(api, holdId, ac.signal);
        if (cancelled) return;
        clock.sync(out.serverTimeMs, out.sentAtMs, out.receivedAtMs);
        setState({ status: out.data, stoppedCode: null });
        if (TERMINAL.has(out.data.status)) { finished = true; return; }
        delay = POLL_BASE_MS;
      } catch (e: unknown) {
        if (cancelled || (e instanceof Error && e.name === "AbortError")) return;
        const transient = e instanceof NetworkError || (e instanceof ApiError && e.status >= 500);
        if (!transient) {
          finished = true;
          setState((s) => ({ ...s, stoppedCode: e instanceof ApiError ? e.code : "unknown" }));
          return;
        }
        delay = Math.min(delay * 2, POLL_MAX_MS);
      } finally {
        inFlight = false;
      }
      if (!cancelled && !finished) schedule(delay);
    };
    const poke = () => {
      if (!cancelled && !finished && !inFlight && !(typeof document !== "undefined" && document.hidden)) schedule(0);
    };
    pokeRef.current = poke;
    const onVis = () => { if (!document.hidden) poke(); };
    if (typeof document !== "undefined") document.addEventListener("visibilitychange", onVis);
    schedule(immediateOnMount ? 0 : POLL_BASE_MS);
    return () => {
      cancelled = true;
      ac.abort();
      pokeRef.current = null;
      if (timer !== undefined) clearTimeout(timer);
      if (typeof document !== "undefined") document.removeEventListener("visibilitychange", onVis);
    };
  }, [api, holdId, clock, immediateOnMount]);

  useEffect(() => {
    if (active && !wasActive.current) pokeRef.current?.();
    wasActive.current = active;
  }, [active]);

  return state;
}
