"use client";
import { RequireHost } from "../../../features/auth/require_host";
import { TrustStayScreen } from "../../../features/truststay/truststay_screen";

export default function TrustStayPage() {
  return <RequireHost>{(api) => <TrustStayScreen api={api} />}</RequireHost>;
}
