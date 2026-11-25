/** CTV shell: two thumb-zone tabs — hold a room (giữ căn) and door check-in (khách đến). */
import { useEffect, useState } from "react";
import { BottomNavigation, Box, Icon } from "zmp-ui";
import type { ApiClient } from "@villasync/api-contract";
import { CtvCalendarPage } from "./features/ctv-calendar/ctv_calendar_page";
import { vibrateOnce } from "./features/ctv-calendar/haptics";
import { newIdempotencyKey } from "./features/ctv-calendar/idempotency_key";
import type { ServerClock } from "./features/ctv-calendar/server_clock";
import { GuestCheckinScreen } from "./features/guest-checkin/guest_checkin_screen";
import type { Scanner } from "./features/guest-checkin/scan_port";
import { useNavbarHeight } from "./use_navbar_height";
import { setZaloTitle } from "./zalo_bridge";
import { vnToday } from "@villasync/vi-format";

export function MainTabs({ api, clock, scan, hostId = 0 }: { api: ApiClient; clock: ServerClock; scan: Scanner; hostId?: number }) {
  const [tab, setTab] = useState("hold");
  useNavbarHeight(".zaui-bottom-navigation", tab);
  useEffect(() => {
    void setZaloTitle(tab === "hold" ? "Lịch giữ căn" : "Khách đến");
  }, [tab]);
  const today = () => vnToday(clock.now());
  return (
    <Box className="ctv-tabs">
      <div className="ctv-tab-body" hidden={tab !== "hold"} aria-hidden={tab !== "hold"}>
        <CtvCalendarPage key={hostId} api={api} clock={clock} hostId={hostId} active={tab === "hold"} haptic={() => vibrateOnce()} newKey={() => newIdempotencyKey()} today={today} />
      </div>
      <div className="ctv-tab-body" hidden={tab !== "checkin"} aria-hidden={tab !== "checkin"}>
        <GuestCheckinScreen key={hostId} api={api} scan={scan} active={tab === "checkin"} haptic={() => vibrateOnce()} today={today} />
      </div>
      <BottomNavigation fixed activeKey={tab} onChange={setTab}>
        <BottomNavigation.Item key="hold" label="Giữ căn" icon={<Icon icon="zi-calendar" />} />
        <BottomNavigation.Item key="checkin" label="Khách đến" icon={<Icon icon="zi-user" />} />
      </BottomNavigation>
    </Box>
  );
}
