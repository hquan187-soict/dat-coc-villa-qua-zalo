/**
 * Week 4 login: paste a token from cmd/devtoken (Zalo login exchange = Week 5). The token lives
 * only in this component's memory (no localStorage, never in the bundle, never rendered back);
 * GET /api/me decides whether the app opens.
 */
import { useMemo, useRef, useState, type ReactNode } from "react";
import { Box, Button, Text } from "zmp-ui";
import { ApiError, createApiClient, getMe, type ApiClient, type FetchFn, type Me } from "@villasync/api-contract";

interface Props {
  fetchFn: FetchFn;
  baseUrl: string;
  children: (api: ApiClient, me: Me) => ReactNode;
}

export function DevTokenGate({ fetchFn, baseUrl, children }: Props) {
  const token = useRef<string | null>(null);
  const api = useMemo(() => createApiClient({ fetchFn, baseUrl, getToken: () => token.current }), [fetchFn, baseUrl]);
  const [draft, setDraft] = useState("");
  const [me, setMe] = useState<Me | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  if (me) return <>{children(api, me)}</>;

  const login = async () => {
    setBusy(true);
    setError(null);
    token.current = draft.trim();
    setDraft(""); // the token is never kept on screen
    try {
      setMe(await getMe(api));
    } catch (e: unknown) {
      token.current = null;
      setError(e instanceof ApiError && e.status === 401 ? "Token không hợp lệ hoặc đã hết hạn (15 phút)." : "Không kết nối được máy chủ.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Box p={4} className="ctv-login">
      <Text.Title size="large">Đăng nhập CTV</Text.Title>
      <label htmlFor="dev-token">Dev token</label>
      <textarea id="dev-token" className="ctv-token" rows={4} value={draft} autoComplete="off" spellCheck={false}
        onChange={(e) => setDraft(e.target.value)} />
      {error ? <p role="alert">{error}</p> : null}
      <Button fullWidth size="large" loading={busy} disabled={busy || draft.trim() === ""} onClick={() => void login()}>
        Đăng nhập
      </Button>
    </Box>
  );
}
