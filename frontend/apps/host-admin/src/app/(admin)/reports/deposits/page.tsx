"use client";
import { RequireHost } from "../../../../features/auth/require_host";
import { DepositReportScreen } from "../../../../features/reports/deposit_report_screen";
import { adminToday } from "../../../../features/vn_today";

export default function DepositsPage() {
  return <RequireHost>{(api) => <DepositReportScreen api={api} today={adminToday()} />}</RequireHost>;
}
