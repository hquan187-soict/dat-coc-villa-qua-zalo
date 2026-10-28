"use client";
import { RequireHost } from "../../features/auth/require_host";
import { CalendarScreen } from "../../features/calendar/calendar_screen";
import { adminToday } from "../../features/vn_today";

export default function CalendarPage() {
  return <RequireHost>{(api) => <CalendarScreen api={api} today={adminToday()} />}</RequireHost>;
}
