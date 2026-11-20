"use client";
/** Host-only gate: no session -> login; CTV (or any non-host) -> 403, never the admin content. */
import type { ReactNode } from "react";
import type { ApiClient, Me } from "@villasync/api-contract";
import { BUTTON_DANGER_OUTLINE } from "../shared/control_classes";
import { ListLoading } from "../shared/list_states";
import { useAuth } from "./auth_context";
import { LoginForm } from "./login_form";

export function RequireHost({ children }: { children: (api: ApiClient, me: Me) => ReactNode }) {
  const { api, me, booting, logout } = useAuth();
  if (!me) {
    return booting
      ? <div aria-busy="true" className="mx-auto mt-10 max-w-md"><ListLoading rows={3} /></div>
      : <LoginForm />;
  }
  if (me.role !== "host") {
    return (
      <section className="mx-auto mt-16 max-w-md space-y-3 rounded-xl border border-red-300 bg-red-50 p-6">
        <h1 className="text-2xl font-bold text-red-800">403 — Không có quyền</h1>
        <p>Trang quản trị chỉ dành cho chủ nhà. Tài khoản CTV dùng Zalo Mini App để giữ căn.</p>
        <button type="button" onClick={() => void logout()} className={BUTTON_DANGER_OUTLINE}>Đăng xuất</button>
      </section>
    );
  }
  return <>{children(api, me)}</>;
}
