/**
 * Mini App login shell: Zalo access token -> POST /auth/zalo/exchange -> JWT in RAM (see
 * use_zalo_session). Children render only with a live session; the Zalo token is never shown.
 */
import { useEffect, useState, type ReactNode } from "react";
import { Box, Button } from "zmp-ui";
import type { ApiClient, FetchFn } from "@villasync/api-contract";
import type { ServerClock } from "../features/ctv-calendar/server_clock";
import { ChooseHostScreen } from "./choose_host_screen";
import { InviteJoinForm } from "./invite_join_form";
import { NotMemberScreen } from "./not_member_screen";
import { useZaloSession } from "./use_zalo_session";
import type { ZaloAuthPort } from "./zalo_session";

export interface SessionInfo {
  hostId: number;
  role: "host" | "ctv";
  hostName?: string;
  onSwitchHost?: () => void;
}

interface Props {
  port: ZaloAuthPort;
  fetchFn: FetchFn;
  baseUrl: string;
  clock: ServerClock;
  children: (api: ApiClient, session: SessionInfo) => ReactNode;
}

export function ZaloSessionGate({ port, fetchFn, baseUrl, clock, children }: Props) {
  const { view, api, choose, retry, join, switchHost } = useZaloSession({ port, fetchFn, baseUrl, clock });
  const [joinOpen, setJoinOpen] = useState(false);
  const activeHostId = view.status === "ready" ? view.hostId : null;

  useEffect(() => {
    setJoinOpen(false);
  }, [activeHostId]);

  switch (view.status) {
    case "ready":
      return (
        <>
          <div className="ctv-host-bar">
            {view.hostName ? <span>Chủ nhà: <strong>{view.hostName}</strong></span> : <span />}
            <div className="ctv-host-actions">
              <button type="button" className="ctv-retry" aria-expanded={joinOpen} onClick={() => setJoinOpen((v) => !v)}>
                {joinOpen ? "Đóng mã mời" : "Nhập mã mời"}
              </button>
              {view.canSwitchHost ? <button type="button" className="ctv-retry" onClick={switchHost}>Đổi chủ nhà</button> : null}
            </div>
          </div>
          {joinOpen ? (
            <Box p={4} className="ctv-join-drawer" role="region" aria-label="Tham gia chủ nhà mới">
              <InviteJoinForm
                onJoin={async (code, name) => {
                  const out = await join(code, name);
                  if (out === "ok") setJoinOpen(false);
                  return out;
                }}
              />
            </Box>
          ) : null}
          {children(api, { hostId: view.hostId, role: view.role, hostName: view.hostName, onSwitchHost: view.canSwitchHost ? switchHost : undefined })}
        </>
      );
    case "choose_host":
      return <ChooseHostScreen hosts={view.hosts} onChoose={choose} />;
    case "not_member":
      return <NotMemberScreen onRetry={retry} onJoin={join} />;
    case "failed":
      return (
        <Box p={4} className="ctv-login">
          <h1 className="ctv-title">Đăng nhập</h1>
          {view.retrying ? (
            <>
              <p role="status" className="ctv-banner">Mất kết nối máy chủ. Đang thử lại…</p>
              <Button fullWidth size="large" variant="secondary" onClick={retry}>Thử lại ngay</Button>
            </>
          ) : (
            <>
              <p role="alert" className="ctv-banner ctv-banner-warn">Không đăng nhập được bằng Zalo. Kiểm tra Zalo rồi thử lại.</p>
              <Button fullWidth size="large" onClick={retry}>Thử lại</Button>
            </>
          )}
        </Box>
      );
    default:
      return (
        <Box p={4} className="ctv-login">
          <h1 className="ctv-title">Đăng nhập</h1>
          <p role="status" className="ctv-banner">Đang đăng nhập bằng Zalo…</p>
        </Box>
      );
  }
}
