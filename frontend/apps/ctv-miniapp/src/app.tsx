/** Mini App shell: zmp-ui App + router (Page needs it) -> dev token gate -> CTV calendar. */
import { useEffect, useMemo } from "react";
import { App, Page, ZMPRouter } from "zmp-ui";
import { z } from "zod";
import { DevTokenGate } from "./auth/dev_token_gate";
import { CtvCalendarPage } from "./features/ctv-calendar/ctv_calendar_page";
import { vibrateOnce } from "./features/ctv-calendar/haptics";
import { newIdempotencyKey } from "./features/ctv-calendar/idempotency_key";
import { createServerClock } from "./features/ctv-calendar/server_clock";
import { vnToday } from "./features/ctv-calendar/vi_format";
import { setZaloTitle } from "./zalo_bridge";

// Public API origin (not a secret). "" = same origin (dev proxy).
const apiOrigin = z.union([z.literal(""), z.url({ protocol: /^https?$/ })]).parse(import.meta.env.VITE_API_ORIGIN ?? "");
const browserFetch = (input: string, init: RequestInit) => fetch(input, init);

export function CtvApp() {
  const clock = useMemo(() => createServerClock(), []);
  useEffect(() => {
    void setZaloTitle("Lịch giữ căn");
  }, []);
  return (
    <App>
      <ZMPRouter memoryRouter>
        <Page className="ctv-root">
          <DevTokenGate fetchFn={browserFetch} baseUrl={apiOrigin}>
            {(api) => (
              <CtvCalendarPage api={api} clock={clock} haptic={() => vibrateOnce()} newKey={() => newIdempotencyKey()} today={() => vnToday(clock.now())} />
            )}
          </DevTokenGate>
        </Page>
      </ZMPRouter>
    </App>
  );
}
