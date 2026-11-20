"use client";
import { RequireHost } from "../auth/require_host";
import { adminToday } from "../vn_today";
import { PricingScreen } from "./pricing_screen";

export function PricingRoute({ propertyId }: { propertyId: number }) {
  return <RequireHost>{(api) => <PricingScreen api={api} propertyId={propertyId} today={adminToday()} />}</RequireHost>;
}
