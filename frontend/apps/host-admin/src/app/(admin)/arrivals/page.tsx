"use client";
import { Suspense } from "react";
import { RequireHost } from "../../../features/auth/require_host";
import { ArrivalsScreen } from "../../../features/checkin/arrivals_screen";
import { ListLoading } from "../../../features/shared/list_states";
import { adminToday } from "../../../features/vn_today";

export default function ArrivalsPage() {
  return (
    <RequireHost>
      {(api) => (
        <Suspense fallback={<ListLoading />}>
          <ArrivalsScreen api={api} today={adminToday()} />
        </Suspense>
      )}
    </RequireHost>
  );
}
