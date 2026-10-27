/**
 * Zalo login state machine (Week 5 V1/V2/X2). The JWT is held in a ref (RAM only) and read by
 * the API client per request; nothing is written to storage. Each exchange asks the port for a
 * fresh Zalo token. Results of a superseded run (unmount, StrictMode re-mount) are dropped.
 */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ApiError, createApiClient, exchangeZaloToken, joinWithInvite, type ApiClient, type FetchFn, type HostChoice, type Timed, type ZaloSession } from "@villasync/api-contract";
import type { ServerClock } from "../features/ctv-calendar/server_clock";
import type { JoinOutcome } from "./invite_join_form";
import { classifyExchangeError, refreshDelayMs, retryDelayMs, type ZaloAuthPort } from "./zalo_session";

export type SessionView =
  | { status: "connecting" }
  | { status: "ready"; hostId: number; role: "host" | "ctv" }
  | { status: "choose_host"; hosts: HostChoice[] }
  | { status: "not_member" }
  | { status: "failed"; retrying: boolean };

export interface ZaloSessionOptions {
  port: ZaloAuthPort;
  fetchFn: FetchFn;
  baseUrl: string;
  clock: ServerClock;
}

export function useZaloSession({ port, fetchFn, baseUrl, clock }: ZaloSessionOptions) {
  const token = useRef<string | null>(null);
  const chosenHost = useRef<number | undefined>(undefined);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const attempt = useRef(0);
  const ready = useRef(false);
  const generation = useRef(0);
  const runRef = useRef<(gen: number) => Promise<void>>(async () => undefined);
  const [view, setView] = useState<SessionView>({ status: "connecting" });
  const api: ApiClient = useMemo(() => createApiClient({ fetchFn, baseUrl, getToken: () => token.current }), [fetchFn, baseUrl]);

  const clearTimer = () => {
    if (timer.current !== null) clearTimeout(timer.current);
    timer.current = null;
  };
  const schedule = (ms: number, gen: number) => {
    clearTimer();
    timer.current = setTimeout(() => void runRef.current(gen), ms);
  };
  const signOut = (next: SessionView) => {
    token.current = null;
    ready.current = false;
    setView(next);
  };

  // A live session: JWT into RAM, server clock synced, re-exchange 2' before expiry.
  const applySession = (out: Timed<ZaloSession>, gen: number) => {
    clock.sync(out.serverTimeMs, out.sentAtMs, out.receivedAtMs);
    attempt.current = 0;
    token.current = out.data.token;
    ready.current = true;
    setView({ status: "ready", hostId: out.data.hostId, role: out.data.role });
    schedule(refreshDelayMs(Date.parse(out.data.expiresAt), clock.now()), gen);
  };

  const run = useCallback(async (gen: number) => {
    clearTimer();
    try {
      const zaloToken = await port.getAccessToken();
      if (gen !== generation.current) return;
      const login = createApiClient({ fetchFn, baseUrl, getToken: () => null });
      const out = await exchangeZaloToken(login, zaloToken, chosenHost.current);
      if (gen !== generation.current) return;
      if (out.data.kind === "choose_host") {
        clock.sync(out.serverTimeMs, out.sentAtMs, out.receivedAtMs);
        attempt.current = 0;
        signOut({ status: "choose_host", hosts: out.data.hosts });
        return;
      }
      applySession({ ...out, data: out.data }, gen);
    } catch (e: unknown) {
      if (gen !== generation.current) return;
      const kind = classifyExchangeError(e);
      if (kind === "retryable") {
        // A live session keeps working on its current JWT while the re-exchange retries.
        if (!ready.current) setView({ status: "failed", retrying: true });
        schedule(retryDelayMs(attempt.current++), gen);
        return;
      }
      signOut(kind === "not_member" ? { status: "not_member" } : { status: "failed", retrying: false });
    }
  }, [port, fetchFn, baseUrl, clock]);
  runRef.current = run;

  useEffect(() => {
    const gen = ++generation.current;
    void run(gen);
    return () => {
      generation.current++;
      clearTimer();
      token.current = null;
    };
  }, [run]);

  const restart = (hostId?: number) => {
    if (hostId !== undefined) chosenHost.current = hostId;
    attempt.current = 0;
    setView({ status: "connecting" });
    void runRef.current(generation.current);
  };
  // Redeem an invite with a fresh Zalo token (TASK 2/6). already_member -> plain exchange.
  const join = async (code: string, displayName: string): Promise<JoinOutcome> => {
    const gen = generation.current;
    try {
      const zaloToken = await port.getAccessToken();
      const login = createApiClient({ fetchFn, baseUrl, getToken: () => null });
      const out = await joinWithInvite(login, zaloToken, code, displayName);
      if (gen === generation.current) applySession(out, gen);
      return "ok";
    } catch (e: unknown) {
      if (e instanceof ApiError && e.code === "already_member") {
        restart();
        return "ok";
      }
      if ((e instanceof ApiError && e.code === "invite_invalid") || e instanceof RangeError) return "invite_invalid";
      return "retry_later";
    }
  };
  return { view, api, choose: (hostId: number) => restart(hostId), retry: () => restart(), join };
}
