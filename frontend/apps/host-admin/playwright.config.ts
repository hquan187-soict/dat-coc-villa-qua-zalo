import { defineConfig, devices } from "@playwright/test";

// Smoke against a running stack (Go API + `next start`), not part of `pnpm -r test`.
// Env: ADMIN_BASE_URL, HOST_TOKEN, CTV_TOKEN (from cmd/devtoken; never committed).
export default defineConfig({
  testDir: "e2e",
  timeout: 30_000,
  use: { baseURL: process.env.ADMIN_BASE_URL ?? "http://127.0.0.1:3000", ...devices["Desktop Chrome"], timezoneId: "America/New_York" },
});
