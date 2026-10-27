import type { Metadata } from "next";
import Link from "next/link";
import type { ReactNode } from "react";
import { AuthProvider } from "../../features/auth/auth_context";

export const metadata: Metadata = {
  title: "VillaSync — Quản trị Host",
  description: "Lịch căn, báo cáo cọc, CTV, giá, tài khoản nhận tiền và TrustStay",
};

const NAV = [
  { href: "/", label: "Lịch" },
  { href: "/reports/deposits", label: "Báo cáo cọc" },
  { href: "/ctvs", label: "CTV" },
  { href: "/bank-accounts", label: "Tài khoản nhận tiền" },
  { href: "/truststay", label: "TrustStay" },
];

export default function AdminLayout({ children }: { children: ReactNode }) {
  return (
    <AuthProvider>
      <header className="bg-emerald-900 text-white">
        <nav className="mx-auto flex max-w-6xl gap-6 px-4 py-3 text-lg font-semibold">
          {NAV.map((n) => <Link key={n.href} href={n.href} className="hover:underline">{n.label}</Link>)}
        </nav>
      </header>
      <main className="mx-auto max-w-6xl px-4 py-6">{children}</main>
    </AuthProvider>
  );
}
