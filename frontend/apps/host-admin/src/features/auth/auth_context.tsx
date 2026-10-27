"use client";
/**
 * Admin session (Week 4): a dev token pasted by the Host, kept ONLY in memory (ref), checked with
 * GET /api/me. Same-origin requests (/api/* is rewritten to the Go API by next.config.ts).
 * Reload = log in again; Zalo/real login is Week 5.
 */
import { createContext, useCallback, useContext, useMemo, useRef, useState, type ReactNode } from "react";
import { ApiError, createApiClient, getMe, type ApiClient, type FetchFn, type Me } from "@villasync/api-contract";

interface AuthState {
  api: ApiClient;
  me: Me | null;
  error: string | null;
  busy: boolean;
  login: (token: string) => Promise<void>;
  logout: () => void;
}

const AuthContext = createContext<AuthState | null>(null);

const browserFetch: FetchFn = (input, init) => fetch(input, init);

export function AuthProvider({ children, fetchFn = browserFetch }: { children: ReactNode; fetchFn?: FetchFn }) {
  const token = useRef<string | null>(null);
  const api = useMemo(() => createApiClient({ fetchFn, baseUrl: "", getToken: () => token.current }), [fetchFn]);
  const [me, setMe] = useState<Me | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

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

  const logout = useCallback(() => {
    token.current = null;
    setMe(null);
  }, []);

  const value = useMemo(() => ({ api, me, error, busy, login, logout }), [api, me, error, busy, login, logout]);
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside <AuthProvider>");
  return ctx;
}
