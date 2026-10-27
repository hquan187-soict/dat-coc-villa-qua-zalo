"use client";
import { RequireHost } from "../../../features/auth/require_host";
import { CtvListScreen } from "../../../features/ctvs/ctv_list_screen";

export default function CtvsPage() {
  return <RequireHost>{(api) => <CtvListScreen api={api} />}</RequireHost>;
}
