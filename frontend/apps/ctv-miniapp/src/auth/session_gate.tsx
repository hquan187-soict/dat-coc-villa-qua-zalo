/**
 * Week 5 login shell: Zalo access token -> POST /auth/zalo/exchange -> JWT in RAM (see
 * use_zalo_session). Children render only with a live session; the Zalo token is never shown.
 */
import type { ReactNode } from "react";
import { Box, Button } from "zmp-ui";
import type { ApiClient, FetchFn } from "@villasync/api-contract";
import type { ServerClock } from "../features/ctv-calendar/server_clock";
import { ChooseHostScreen } from "./choose_host_screen";
import { NotMemberScreen } from "./not_member_screen";
import { useZaloSession } from "./use_zalo_session";
import type { ZaloAuthPort } from "./zalo_session";

export interface SessionInfo {
  hostId: number;
  role: "host" | "ctv";
}

interface Props {
  port: ZaloAuthPort;
  fetchFn: FetchFn;
  baseUrl: string;
  clock: ServerClock;
  children: (api: ApiClient, session: SessionInfo) => ReactNode;
}

export function ZaloSessionGate({ port, fetchFn, baseUrl, clock, children }: Props) {
  const { view, api, choose, retry, join } = useZaloSession({ port, fetchFn, baseUrl, clock });
  switch (view.status) {
    case "ready":
      return <>{children(api, { hostId: view.hostId, role: view.role })}</>;
    case "choose_host":
      return <ChooseHostScreen hosts={view.hosts} onChoose={choose} />;
    case "not_member":
      return <NotMemberScreen onRetry={retry} onJoin={join} />;
    case "failed":
      return (
        <Box p={4} className="ctv-login">
          {view.retrying ? (
            <p role="status" className="ctv-banner">Mất kết nối máy chủ. Đang thử lại…</p>
          ) : (
            <>
              <p role="alert">Không đăng nhập được bằng Zalo. Kiểm tra Zalo rồi thử lại.</p>
              <Button fullWidth size="large" onClick={retry}>Thử lại</Button>
            </>
          )}
        </Box>
      );
    default:
      return (
        <Box p={4} className="ctv-login">
          <p role="status" className="ctv-banner">Đang đăng nhập bằng Zalo…</p>
        </Box>
      );
  }
}
