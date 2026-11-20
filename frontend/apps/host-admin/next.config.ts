import path from "node:path";
import { fileURLToPath } from "node:url";
import type { NextConfig } from "next";
import { z } from "zod";

// pnpm workspace root (frontend/): standalone output must trace workspace deps up two levels.
const workspaceRoot = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "..");

// Server-only (never NEXT_PUBLIC_*): the browser calls same-origin /api/*, Next proxies it to the
// Go API. Rewrites are resolved at build time -> set API_ORIGIN for `next build`.
const apiOrigin = z.url({ protocol: /^https?$/ }).parse(process.env.API_ORIGIN ?? "http://127.0.0.1:8080").replace(/\/$/, "");
const isDev = process.env.NODE_ENV !== "production";

const contentSecurityPolicy = [
  "default-src 'self'",
  `script-src 'self' 'unsafe-inline'${isDev ? " 'unsafe-eval'" : ""}`,
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: blob:",
  "font-src 'self' data:",
  "connect-src 'self'",
  "object-src 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "frame-ancestors 'none'",
]
  .join("; ")
  .replace(/\r?\n/g, "");

const securityHeaders = [
  { key: "Content-Security-Policy", value: contentSecurityPolicy },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "Referrer-Policy", value: "no-referrer" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
  ...(isDev ? [] : [{ key: "Strict-Transport-Security", value: "max-age=31536000; includeSubDomains" }]),
];

const nextConfig: NextConfig = {
  experimental: {
    agentUpgrade: "security",
  },
  reactStrictMode: true,
  poweredByHeader: false,
  // Self-contained server bundle for the Docker runtime; trace from the workspace root.
  output: "standalone",
  outputFileTracingRoot: workspaceRoot,
  transpilePackages: ["@villasync/api-contract", "@villasync/vi-format"],
  // No next/image in this app: keep the /_next/image optimizer off (attack surface, see 16.4.0 GHSAs).
  images: { unoptimized: true },
  async rewrites() {
    // /api/* = bearer JSON; /auth/* = the Host OAuth web login + rotating refresh cookie:
    // start/callback redirects and the Set-Cookie must flow back through this same origin.
    return [
      { source: "/api/:path*", destination: `${apiOrigin}/api/:path*` },
      { source: "/auth/:path*", destination: `${apiOrigin}/auth/:path*` },
    ];
  },
  async headers() {
    return [{ source: "/:path*", headers: securityHeaders }];
  },
};

export default nextConfig;
