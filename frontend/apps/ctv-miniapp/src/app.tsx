/** Mini App shell: zmp-ui App + router (Page needs it) -> login (pickLoginMode) -> CTV calendar. */
import { useEffect, useMemo } from "react";
import { App, Page, ZMPRouter } from "zmp-ui";
import { z } from "zod";
import type { ApiClient } from "@villasync/api-contract";
import { DevTokenGate } from "./auth/dev_token_gate";
import { fixedTokenPort, pickLoginMode } from "./auth/login_mode";
import { OpenInZaloScreen } from "./auth/open_in_zalo_screen";
import { ZaloSessionGate } from "./auth/session_gate";
import { createServerClock, type ServerClock } from "./features/ctv-calendar/server_clock";
import type { ScanPort } from "./features/guest-checkin/scan_port";
import { MainTabs } from "./main_tabs";
import { isInsideZalo, setZaloTitle, zmpAuthPort, zmpScanPort } from "./zalo_bridge";

// Public API origin (not a secret). "" = same origin (dev proxy).
const apiOrigin = z.union([z.literal(""), z.url({ protocol: /^https?$/ })]).parse(import.meta.env.VITE_API_ORIGIN ?? "");
// Dev builds only (constant-folded away in production): fake Zalo token for a fake Graph.
const devZaloToken = import.meta.env.DEV ? z.string().optional().parse(import.meta.env.VITE_DEV_ZALO_ACCESS_TOKEN) : undefined;
// Dev builds only: a fixed CCCD QR so the scan button works outside Zalo for local E2E.
const devScanQr = import.meta.env.DEV ? z.string().optional().parse(import.meta.env.VITE_DEV_CCCD_QR) : undefined;
const scanPort: ScanPort = devScanQr ? () => Promise.resolve(devScanQr) : zmpScanPort;
const browserFetch = (input: string, init: RequestInit) => fetch(input, init);

function Shell({ api, clock }: { api: ApiClient; clock: ServerClock }) {
  return <MainTabs api={api} clock={clock} scan={scanPort} />;
}

export function CtvApp() {
  const clock = useMemo(() => createServerClock(), []);
  const mode = useMemo(() => pickLoginMode({ insideZalo: isInsideZalo(), dev: import.meta.env.DEV, devZaloToken }), []);
  const port = useMemo(() => (mode === "dev_zalo" && devZaloToken ? fixedTokenPort(devZaloToken) : zmpAuthPort), [mode]);
  useEffect(() => {
    void setZaloTitle("Lịch giữ căn");
  }, []);
  let body = <OpenInZaloScreen />;
  if (mode === "zalo" || mode === "dev_zalo") {
    body = <ZaloSessionGate port={port} fetchFn={browserFetch} baseUrl={apiOrigin} clock={clock}>{(api) => <Shell api={api} clock={clock} />}</ZaloSessionGate>;
  } else if (import.meta.env.DEV && mode === "dev_token") {
    // Literal DEV guard: production builds drop this branch and the dev gate with it.
    body = <DevTokenGate fetchFn={browserFetch} baseUrl={apiOrigin}>{(api) => <Shell api={api} clock={clock} />}</DevTokenGate>;
  }
  return (
    <App>
      <ZMPRouter memoryRouter>
        <Page className="ctv-root">{body}</Page>
      </ZMPRouter>
    </App>
  );
}
