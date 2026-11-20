import type { Metadata } from "next";
import type { ReactNode } from "react";
import "@fontsource/be-vietnam-pro/400.css";
import "@fontsource/be-vietnam-pro/600.css";
import "@fontsource/be-vietnam-pro/700.css";
import "./globals.css";

// Root: shared by the Host admin (route group "(admin)") and the public TrustStay page /v/[token].
// Zalo console "Xác thực domain" (meta-tag method): proves this origin belongs to the app before
// Zalo accepts it as a login Callback URL. Public by design (it is served in the page head) and
// tied to one hostname: replace it when the admin moves to another domain.
const ZALO_SITE_VERIFICATION = "ICFk3u_iDGHQx9ivWTyO3bFyW2Y_YbjmCZKq";

export const metadata: Metadata = {
  title: "VillaSync",
  robots: { index: false, follow: false },
  other: { "zalo-platform-site-verification": ZALO_SITE_VERIFICATION },
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="vi">
      <body className="min-h-screen font-sans">{children}</body>
    </html>
  );
}
