"use client";
import { Suspense } from "react";
import { RequireHost } from "../../../../features/auth/require_host";
import { DepositReportScreen } from "../../../../features/reports/deposit_report_screen";
import { ListLoading } from "../../../../features/shared/list_states";
import { adminToday } from "../../../../features/vn_today";

export default function DepositsPage() {
  return (
    <RequireHost>
      {(api) => (
        <Suspense fallback={<ListLoading />}>
          <DepositReportScreen api={api} today={adminToday()} />
        </Suspense>
      )}
    </RequireHost>
  );
}
