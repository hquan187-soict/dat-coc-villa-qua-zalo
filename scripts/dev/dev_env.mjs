// Shared setup for the dev scripts: repo paths, addresses from the environment, the admin app's
// own Playwright, and the PASS/FAIL reporter. Nothing here reads a secret file.
import { createRequire } from "node:module";
import { mkdirSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
export const REPO = resolve(here, "../..");
export const ADMIN_APP = resolve(REPO, "frontend/apps/host-admin");

/** Packages (Playwright, qrcode) are resolved from host-admin, which already depends on them. */
export const requireFromAdmin = createRequire(resolve(ADMIN_APP, "package.json"));

/** Staging admin as this machine reaches it. */
export const ADMIN_URL = trimSlash(process.env.ADMIN_URL ?? "http://127.0.0.1:3000");
/** The public (Funnel) address. No default: it is this machine's own name, never written in the repo. */
export const PUBLIC_URL = trimSlash(process.env.PUBLIC_URL ?? "");
/** Mock API and the admin build served against it (mock_admin_serve.sh). */
export const MOCK_API_URL = trimSlash(process.env.MOCK_API_URL ?? "http://127.0.0.1:8181");
export const MOCK_ADMIN_URL = trimSlash(process.env.MOCK_ADMIN_URL ?? "http://127.0.0.1:3100");

function trimSlash(url) {
  return url.replace(/\/+$/, "");
}

/** Output folder: argv[2] when given, else scripts/dev/out/<name> (gitignored). */
export function outDir(name) {
  const dir = process.argv[2] ? resolve(process.argv[2]) : resolve(here, "out", name);
  mkdirSync(dir, { recursive: true });
  return dir;
}

export function requirePublicUrl() {
  if (!PUBLIC_URL) {
    console.log("PUBLIC_URL is not set. Example: PUBLIC_URL=https://<máy>.<tailnet>.ts.net");
    process.exit(2);
  }
  return PUBLIC_URL;
}

export function requireHostToken() {
  const token = process.env.HOST_TOKEN ?? "";
  if (!token) {
    console.log("HOST_TOKEN is not set. Run through staging_browser.sh, which mints it.");
    process.exit(2);
  }
  return token;
}

export async function launchChrome() {
  const { chromium } = requireFromAdmin("@playwright/test");
  // --no-proxy-server: macOS ships a PAC URL (http://wpad/wpad.dat) and WARP may be up; Chrome then
  // hangs on 127.0.0.1 and every goto times out. curl ignores the PAC, so only the browser is hit.
  return chromium.launch({ channel: "chrome", args: ["--no-proxy-server"] });
}

/** Collects PASS/FAIL lines; `exit()` prints the tally and sets the process exit code. */
export function reporter() {
  const results = [];
  return {
    check(name, ok, detail = "") {
      results.push(Boolean(ok));
      console.log(`${ok ? "PASS" : "FAIL"} ${name}${detail ? ` — ${detail}` : ""}`);
    },
    exit() {
      console.log(`${results.filter(Boolean).length}/${results.length} checks passed`);
      process.exit(results.every(Boolean) ? 0 : 1);
    },
  };
}

/** Pixels the page is wider than the viewport (0 = no horizontal scroll). */
export function horizontalOverflow(page) {
  return page.evaluate(() => Math.max(0, document.documentElement.scrollWidth - window.innerWidth));
}

/** Signs in on the admin login form with a dev token and waits for the calendar. */
export async function signInWithDevToken(page, baseUrl, token) {
  await page.goto(`${baseUrl}/`);
  await page.getByLabel("Dev token").fill(token);
  await page.getByRole("button", { name: "Đăng nhập" }).click();
  await page.getByRole("heading", { name: "Lịch căn" }).waitFor({ timeout: 15000 });
}
