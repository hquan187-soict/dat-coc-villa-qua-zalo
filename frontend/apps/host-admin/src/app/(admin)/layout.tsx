import type { Metadata } from "next";
import type { ReactNode } from "react";
import { AuthProvider } from "../../features/auth/auth_context";
import { AdminHeader } from "../../features/shared/admin_header";
import { DemoBanner } from "../../features/shared/demo_banner";

export const metadata: Metadata = {
  title: "VillaSync — Quản trị Host",
  description: "Lịch căn, báo cáo cọc, CTV, giá, tài khoản nhận tiền và TrustStay",
};

export default function AdminLayout({ children }: { children: ReactNode }) {
  return (
    <AuthProvider>
      {process.env.NEXT_PUBLIC_DEMO_MODE === "true" && <DemoBanner />}
      <AdminHeader />
      <main className="mx-auto max-w-6xl px-4 py-6">{children}</main>
    </AuthProvider>
  );
}
