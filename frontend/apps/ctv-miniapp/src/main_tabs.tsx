/** CTV shell: two thumb-zone tabs — hold a room (giữ căn) and door check-in (khách đến). */
import { useState } from "react";
import { BottomNavigation, Box, Icon } from "zmp-ui";
import type { ApiClient } from "@villasync/api-contract";
import { CtvCalendarPage } from "./features/ctv-calendar/ctv_calendar_page";
import { vibrateOnce } from "./features/ctv-calendar/haptics";
import { newIdempotencyKey } from "./features/ctv-calendar/idempotency_key";
import type { ServerClock } from "./features/ctv-calendar/server_clock";
import { GuestCheckinScreen } from "./features/guest-checkin/guest_checkin_screen";
import type { ScanPort } from "./features/guest-checkin/scan_port";
import { vnToday } from "@villasync/vi-format";

export function MainTabs({ api, clock, scan }: { api: ApiClient; clock: ServerClock; scan: ScanPort }) {
  const [tab, setTab] = useState("hold");
  const today = () => vnToday(clock.now());
  return (
    <Box className="ctv-tabs">
      <div className="ctv-tab-body">
        {tab === "hold" ? (
          <CtvCalendarPage api={api} clock={clock} haptic={() => vibrateOnce()} newKey={() => newIdempotencyKey()} today={today} />
        ) : (
          <GuestCheckinScreen api={api} scan={scan} haptic={() => vibrateOnce()} today={today} />
        )}
      </div>
      <BottomNavigation fixed activeKey={tab} onChange={setTab}>
        <BottomNavigation.Item key="hold" label="Giữ căn" icon={<Icon icon="zi-calendar" />} />
        <BottomNavigation.Item key="checkin" label="Khách đến" icon={<Icon icon="zi-user" />} />
      </BottomNavigation>
    </Box>
  );
}
