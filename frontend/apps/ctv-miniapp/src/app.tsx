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
import { createWasmScanController } from "./features/guest-checkin/wasm_scan_port";
import { zaloGatedCamera } from "./features/guest-checkin/zalo_camera_gate";
import type { Scanner } from "./features/guest-checkin/scan_port";
import { MainTabs } from "./main_tabs";
import { isInsideZalo, requestZaloCamera, setZaloTitle, zmpAuthPort, zmpScanPort } from "./zalo_bridge";

// Zero-image policy (NĐ 356/2025): default to the in-app WASM camera; zmp-sdk scanQRCode may persist
// an image. Enable only after confirming that scanQRCode never writes an image to disk/cloud.
const ALLOW_NATIVE_SCAN = false;

// Public API origin (not a secret). "" = same origin (dev proxy).
const apiOrigin = z.union([z.literal(""), z.url({ protocol: /^https?$/ })]).parse(import.meta.env.VITE_API_ORIGIN ?? "");
// Dev builds only (constant-folded away in production): fake Zalo token for a fake Graph.
const devZaloToken = import.meta.env.DEV ? z.string().optional().parse(import.meta.env.VITE_DEV_ZALO_ACCESS_TOKEN) : undefined;
// Dev builds only: a fixed CCCD QR so the scan button works outside Zalo for local E2E.
const devScanQr = import.meta.env.DEV ? z.string().optional().parse(import.meta.env.VITE_DEV_CCCD_QR) : undefined;
// Default = WASM camera with a live viewfinder and a multi-frame decode loop.
const scanPort: Scanner = devScanQr
  ? () => Promise.resolve(devScanQr)
  : ALLOW_NATIVE_SCAN
    ? zmpScanPort
    : createWasmScanController({ openSource: zaloGatedCamera(requestZaloCamera) });
const browserFetch = (input: string, init: RequestInit) => fetch(input, init);

function Shell({ api, clock, hostId }: { api: ApiClient; clock: ServerClock; hostId?: number }) {
  return <MainTabs api={api} clock={clock} scan={scanPort} hostId={hostId} />;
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
    body = <ZaloSessionGate port={port} fetchFn={browserFetch} baseUrl={apiOrigin} clock={clock}>{(api, s) => <Shell api={api} clock={clock} hostId={s.hostId} />}</ZaloSessionGate>;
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
