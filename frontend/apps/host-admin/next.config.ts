import type { NextConfig } from "next";
import { z } from "zod";

// Server-only (never NEXT_PUBLIC_*): the browser calls same-origin /api/*, Next proxies it to the
// Go API. Rewrites are resolved at build time -> set API_ORIGIN for `next build`.
const apiOrigin = z.url({ protocol: /^https?$/ }).parse(process.env.API_ORIGIN ?? "http://127.0.0.1:8080").replace(/\/$/, "");

const securityHeaders = [
  { key: "X-Frame-Options", value: "DENY" },
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "Referrer-Policy", value: "no-referrer" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
];

const nextConfig: NextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  transpilePackages: ["@villasync/api-contract", "@villasync/vi-format"],
  // No next/image in this app: keep the /_next/image optimizer off (attack surface, see 16.4.0 GHSAs).
  images: { unoptimized: true },
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${apiOrigin}/api/:path*` }];
  },
  async headers() {
    return [{ source: "/:path*", headers: securityHeaders }];
  },
};

export default nextConfig;
