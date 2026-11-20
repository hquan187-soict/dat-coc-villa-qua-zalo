"use client";
import { RequireHost } from "../../../features/auth/require_host";
import { PropertiesScreen } from "../../../features/properties/properties_screen";

export default function PropertiesPage() {
  return <RequireHost>{(api) => <PropertiesScreen api={api} />}</RequireHost>;
}
