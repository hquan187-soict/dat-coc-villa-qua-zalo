/**
 * Zalo login state machine. The JWT is held in a ref (RAM only) and read by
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
  | { status: "ready"; hostId: number; role: "host" | "ctv"; hostName?: string; canSwitchHost?: boolean }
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
  const currentHostId = useRef<number | undefined>(undefined);
  const expiresAtRef = useRef<number>(0);
  const hostsRef = useRef<HostChoice[] | null>(null);
  const multiHostRef = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const attempt = useRef(0);
  const ready = useRef(false);
  const generation = useRef(0);
  const inFlightRef = useRef<{ gen: number; promise: Promise<string | null> } | null>(null);
  const exchangeRef = useRef<(gen: number, targetHost: number | undefined) => Promise<string | null>>(async () => null);
  const [view, setView] = useState<SessionView>({ status: "connecting" });

  const authedFetch: FetchFn = useCallback(async (url, init) => {
    const res = await fetchFn(url, init);
    const path = url.startsWith(baseUrl) ? url.slice(baseUrl.length) : url;
    if (res.status !== 401 || !path.startsWith("/api/") || init.signal?.aborted) return res;
    const fresh = await exchangeRef.current(generation.current, chosenHost.current ?? currentHostId.current);
    if (!fresh || init.signal?.aborted) return res;
    const retryHeaders = new Headers(init.headers);
    retryHeaders.set("Authorization", `Bearer ${fresh}`);
    return fetchFn(url, { ...init, headers: retryHeaders });
  }, [fetchFn, baseUrl]);

  const api: ApiClient = useMemo(() => createApiClient({ fetchFn: authedFetch, baseUrl, getToken: () => token.current }), [authedFetch, baseUrl]);

  const clearTimer = () => {
    if (timer.current !== null) clearTimeout(timer.current);
    timer.current = null;
  };
  const schedule = (ms: number, gen: number) => {
    clearTimer();
    timer.current = setTimeout(() => void exchangeRef.current(gen, chosenHost.current), ms);
  };
  const signOut = (next: SessionView) => {
    token.current = null;
    currentHostId.current = undefined;
    expiresAtRef.current = 0;
    ready.current = false;
    setView(next);
  };

  // A live session: JWT into RAM, server clock synced, re-exchange 2' before expiry.
  const applySession = (out: Timed<ZaloSession>, gen: number) => {
    clock.sync(out.serverTimeMs, out.sentAtMs, out.receivedAtMs);
    attempt.current = 0;
    token.current = out.data.token;
    currentHostId.current = out.data.hostId;
    const expiresAtMs = Date.parse(out.data.expiresAt);
    expiresAtRef.current = expiresAtMs;
    ready.current = true;
    const hostName = hostsRef.current?.find((h) => h.hostId === out.data.hostId)?.hostName;
    const canSwitchHost = multiHostRef.current || (hostsRef.current?.length ?? 0) > 1;
    setView({ status: "ready", hostId: out.data.hostId, role: out.data.role, hostName, canSwitchHost });
    schedule(refreshDelayMs(expiresAtMs, clock.now()), gen);
  };

  const singleFlightExchange = useCallback((gen: number, targetHost: number | undefined): Promise<string | null> => {
    if (inFlightRef.current && inFlightRef.current.gen === gen) return inFlightRef.current.promise;
    const promise = (async (): Promise<string | null> => {
      clearTimer();
      try {
        const zaloToken = await port.getAccessToken();
        if (gen !== generation.current) return null;
        const login = createApiClient({ fetchFn, baseUrl, getToken: () => null });
        const out = await exchangeZaloToken(login, zaloToken, targetHost);
        if (gen !== generation.current) return null;
        if (out.data.kind === "choose_host") {
          clock.sync(out.serverTimeMs, out.sentAtMs, out.receivedAtMs);
          attempt.current = 0;
          hostsRef.current = out.data.hosts;
          multiHostRef.current = out.data.hosts.length > 1;
          signOut({ status: "choose_host", hosts: out.data.hosts });
          return null;
        }
        applySession({ ...out, data: out.data }, gen);
        return out.data.token;
      } catch (e: unknown) {
        if (gen !== generation.current) return null;
        const kind = classifyExchangeError(e);
        if (kind === "retryable") {
          // A live session keeps working on its current JWT while the re-exchange retries.
          if (!ready.current) setView({ status: "failed", retrying: true });
          schedule(retryDelayMs(attempt.current++), gen);
          return null;
        }
        signOut(kind === "not_member" ? { status: "not_member" } : { status: "failed", retrying: false });
        return null;
      } finally {
        if (inFlightRef.current?.gen === gen) inFlightRef.current = null;
      }
    })();
    inFlightRef.current = { gen, promise };
    return promise;
  }, [port, fetchFn, baseUrl, clock]);
  exchangeRef.current = singleFlightExchange;

  useEffect(() => {
    const gen = ++generation.current;
    void singleFlightExchange(gen, chosenHost.current);
    return () => {
      generation.current++;
      inFlightRef.current = null;
      clearTimer();
      token.current = null;
    };
  }, [singleFlightExchange]);

  useEffect(() => {
    const onVis = () => {
      if (document.hidden || !ready.current) return;
      if (refreshDelayMs(expiresAtRef.current, clock.now()) <= 0) {
        void exchangeRef.current(generation.current, chosenHost.current ?? currentHostId.current);
      }
    };
    document.addEventListener("visibilitychange", onVis);
    return () => document.removeEventListener("visibilitychange", onVis);
  }, [clock]);

  const restart = (hostId?: number) => {
    if (hostId !== undefined) chosenHost.current = hostId;
    clearTimer();
    attempt.current = 0;
    const gen = ++generation.current;
    inFlightRef.current = null;
    setView({ status: "connecting" });
    void exchangeRef.current(gen, chosenHost.current);
  };
  // Redeem an invite with a fresh Zalo token. already_member -> plain exchange.
  const join = async (code: string, displayName: string): Promise<JoinOutcome> => {
    const gen = generation.current;
    const wasReady = ready.current;
    const prevHostId = currentHostId.current;
    try {
      const zaloToken = await port.getAccessToken();
      const login = createApiClient({ fetchFn, baseUrl, getToken: () => null });
      const out = await joinWithInvite(login, zaloToken, code, displayName);
      if (gen === generation.current) {
        if (wasReady && prevHostId !== undefined && prevHostId !== out.data.hostId) {
          chosenHost.current = out.data.hostId;
          multiHostRef.current = true;
          hostsRef.current = null;
        }
        applySession(out, gen);
      }
      return "ok";
    } catch (e: unknown) {
      if (e instanceof ApiError && e.code === "already_member") {
        chosenHost.current = undefined;
        restart();
        return "ok";
      }
      if ((e instanceof ApiError && e.code === "invite_invalid") || e instanceof RangeError) return "invite_invalid";
      return "retry_later";
    }
  };
  const switchHost = () => {
    clearTimer();
    if (hostsRef.current && hostsRef.current.length > 1) {
      signOut({ status: "choose_host", hosts: hostsRef.current });
      return;
    }
    chosenHost.current = undefined;
    restart();
  };
  return { view, api, choose: (hostId: number) => restart(hostId), retry: () => restart(), join, switchHost };
}
