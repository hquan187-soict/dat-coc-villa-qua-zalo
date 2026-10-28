"use client";
/**
 * Admin session (Week 5/TASK 6): on mount the rotating refresh cookie (set by the Zalo web OAuth
 * callback) is traded for a 15' JWT, kept ONLY in memory (ref), then GET /api/me routes the UI.
 * No cookie -> the login screen (Zalo link). A dev token pasted by hand stays as a fallback.
 */
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { ApiError, createApiClient, getMe, logoutSession, refreshSession, type ApiClient, type FetchFn, type Me } from "@villasync/api-contract";

interface AuthState {
  api: ApiClient;
  me: Me | null;
  error: string | null;
  busy: boolean;
  login: (token: string) => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthState | null>(null);

const browserFetch: FetchFn = (input, init) => fetch(input, init);

export function AuthProvider({ children, fetchFn = browserFetch }: { children: ReactNode; fetchFn?: FetchFn }) {
  const token = useRef<string | null>(null);
  const api = useMemo(() => createApiClient({ fetchFn, baseUrl: "", getToken: () => token.current }), [fetchFn]);
  const [me, setMe] = useState<Me | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  // On mount: try the refresh cookie once. Failure = no web session; fall through to the login
  // screen without an error (a missing cookie is the normal signed-out state, not a fault).
  const booted = useRef(false);
  useEffect(() => {
    if (booted.current) return;
    booted.current = true;
    let active = true;
    void (async () => {
      try {
        token.current = (await refreshSession(api)).data.token;
        const who = await getMe(api);
        if (active) setMe(who);
      } catch {
        token.current = null;
      }
    })();
    return () => {
      active = false;
    };
  }, [api]);

  const login = useCallback(
    async (raw: string) => {
      setBusy(true);
      setError(null);
      token.current = raw.trim();
      try {
        setMe(await getMe(api));
      } catch (e: unknown) {
        token.current = null;
        setError(e instanceof ApiError && e.status === 401 ? "Token không hợp lệ hoặc đã hết hạn (15 phút)." : "Không kết nối được máy chủ.");
      } finally {
        setBusy(false);
      }
    },
    [api],
  );

  const logout = useCallback(async () => {
    // Best-effort server revoke; the local session is dropped in finally either way.
    try {
      await logoutSession(api);
    } finally {
      token.current = null;
      setMe(null);
    }
  }, [api]);

  const value = useMemo(() => ({ api, me, error, busy, login, logout }), [api, me, error, busy, login, logout]);
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside <AuthProvider>");
  return ctx;
}
