"use client";
/** Host-only gate: no session -> login; CTV (or any non-host) -> 403, never the admin content. */
import type { ReactNode } from "react";
import type { ApiClient, Me } from "@villasync/api-contract";
import { useAuth } from "./auth_context";
import { LoginForm } from "./login_form";

export function RequireHost({ children }: { children: (api: ApiClient, me: Me) => ReactNode }) {
  const { api, me, logout } = useAuth();
  if (!me) return <LoginForm />;
  if (me.role !== "host") {
    return (
      <section className="mx-auto mt-16 max-w-md space-y-3 rounded-xl border border-red-300 bg-red-50 p-6">
        <h1 className="text-2xl font-bold text-red-800">403 — Không có quyền</h1>
        <p>Trang quản trị chỉ dành cho chủ nhà. Tài khoản CTV dùng Zalo Mini App để giữ căn.</p>
        <button type="button" onClick={logout} className="rounded-lg border border-red-700 px-4 py-2 font-semibold text-red-800">Đăng xuất</button>
      </section>
    );
  }
  return <>{children(api, me)}</>;
}
