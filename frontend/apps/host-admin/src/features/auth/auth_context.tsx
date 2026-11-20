"use client";
/**
 * Admin session: on mount the rotating refresh cookie (set by the Zalo web OAuth
 * callback) is traded for a 15' JWT, kept ONLY in memory (ref), then GET /api/me routes the UI.
 * No cookie -> the login screen (Zalo link). A dev token pasted by hand stays as a fallback.
 */
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { ApiError, NetworkError, createApiClient, getMe, logoutSession, refreshSession, type ApiClient, type FetchFn, type Me } from "@villasync/api-contract";
import { RETRY_REFRESH_MS, clearHostSessionStorage, nextRefreshDelayMs } from "./session_storage_cleanup";

interface AuthState {
  api: ApiClient;
  me: Me | null;
  booting: boolean;
  error: string | null;
  busy: boolean;
  login: (token: string) => Promise<boolean>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthState | null>(null);
const browserFetch: FetchFn = (input, init) => fetch(input, init);

export function AuthProvider({ children, fetchFn = browserFetch }: { children: ReactNode; fetchFn?: FetchFn }) {
  const token = useRef<string | null>(null);
  const cookieSession = useRef(false);
  const refreshTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const inFlightRefresh = useRef<Promise<string | null> | null>(null);
  const [me, setMe] = useState<Me | null>(null);
  const [booting, setBooting] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const rawApi = useMemo(() => createApiClient({ fetchFn, baseUrl: "", getToken: () => token.current }), [fetchFn]);
  const clearTimer = () => {
    if (refreshTimer.current !== null) clearTimeout(refreshTimer.current);
    refreshTimer.current = null;
  };

  const doRefresh = useCallback(async (silentOnFail: boolean): Promise<string | null> => {
    if (inFlightRefresh.current) return inFlightRefresh.current;
    const p = (async () => {
      try {
        const out = await refreshSession(rawApi);
        token.current = out.data.token;
        cookieSession.current = true;
        clearTimer();
        refreshTimer.current = setTimeout(() => { void doRefresh(false); }, nextRefreshDelayMs(out.data.expiresAt, out.serverTimeMs));
        return out.data.token;
      } catch (e: unknown) {
        if (!silentOnFail && e instanceof NetworkError) {
          clearTimer();
          refreshTimer.current = setTimeout(() => { void doRefresh(false); }, RETRY_REFRESH_MS);
          return null;
        }
        token.current = null;
        cookieSession.current = false;
        clearTimer();
        if (!silentOnFail) {
          setMe(null);
          if (e instanceof ApiError && e.status === 401) setError("Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.");
        }
        return null;
      } finally {
        inFlightRefresh.current = null;
      }
    })();
    inFlightRefresh.current = p;
    return p;
  }, [rawApi]);

  const wrappedFetch: FetchFn = useCallback(async (input, init) => {
    const res = await fetchFn(input, init);
    if (res.status !== 401 || !cookieSession.current || input.includes("/auth/session/")) return res;
    const nextToken = await doRefresh(false);
    if (!nextToken) return res;
    const headers = new Headers(init?.headers);
    headers.set("Authorization", `Bearer ${nextToken}`);
    return fetchFn(input, { ...init, headers });
  }, [fetchFn, doRefresh]);

  const api = useMemo(() => createApiClient({ fetchFn: wrappedFetch, baseUrl: "", getToken: () => token.current }), [wrappedFetch]);

  const booted = useRef(false);
  useEffect(() => {
    if (!booted.current) {
      booted.current = true;
      void (async () => {
        try {
          if (await doRefresh(true)) setMe(await getMe(rawApi));
        } catch {
          token.current = null;
          cookieSession.current = false;
        } finally {
          setBooting(false);
        }
      })();
    }
    return () => clearTimer();
  }, [rawApi, doRefresh]);

  const login = useCallback(async (raw: string): Promise<boolean> => {
    setBusy(true);
    setError(null);
    cookieSession.current = false;
    clearTimer();
    token.current = raw.trim();
    try {
      setMe(await getMe(rawApi));
      return true;
    } catch (e: unknown) {
      token.current = null;
      setError(e instanceof ApiError && e.status === 401 ? "Token không hợp lệ hoặc đã hết hạn (15 phút)." : "Không kết nối được máy chủ.");
      return false;
    } finally {
      setBusy(false);
    }
  }, [rawApi]);

  const logout = useCallback(async () => {
    const wasCookie = cookieSession.current;
    try {
      setError(null);
      if (wasCookie) await logoutSession(rawApi);
    } catch (e: unknown) {
      if (e instanceof Error) setError("Đã xóa phiên trên trình duyệt; máy chủ chưa xác nhận hủy phiên.");
    } finally {
      clearTimer();
      cookieSession.current = false;
      token.current = null;
      setMe(null);
      clearHostSessionStorage();
    }
  }, [rawApi]);

  const value = useMemo(() => ({ api, me, booting, error, busy, login, logout }), [api, me, booting, error, busy, login, logout]);
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside <AuthProvider>");
  return ctx;
}

export function useOptionalAuth(): AuthState | null {
  return useContext(AuthContext);
}
