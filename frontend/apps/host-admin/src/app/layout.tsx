import type { Metadata } from "next";
import Link from "next/link";
import type { ReactNode } from "react";
import "@fontsource/be-vietnam-pro/400.css";
import "@fontsource/be-vietnam-pro/700.css";
import "./globals.css";
import { AuthProvider } from "../features/auth/auth_context";

export const metadata: Metadata = {
  title: "VillaSync — Quản trị Host",
  description: "Lịch căn, báo cáo cọc, CTV, giá và tài khoản nhận tiền",
  robots: { index: false, follow: false },
};

const NAV = [
  { href: "/", label: "Lịch" },
  { href: "/reports/deposits", label: "Báo cáo cọc" },
  { href: "/ctvs", label: "CTV" },
  { href: "/bank-accounts", label: "Tài khoản nhận tiền" },
];

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="vi">
      <body className="min-h-screen font-sans">
        <AuthProvider>
          <header className="bg-emerald-900 text-white">
            <nav className="mx-auto flex max-w-6xl gap-6 px-4 py-3 text-lg font-semibold">
              {NAV.map((n) => <Link key={n.href} href={n.href} className="hover:underline">{n.label}</Link>)}
            </nav>
          </header>
          <main className="mx-auto max-w-6xl px-4 py-6">{children}</main>
        </AuthProvider>
      </body>
    </html>
  );
}
