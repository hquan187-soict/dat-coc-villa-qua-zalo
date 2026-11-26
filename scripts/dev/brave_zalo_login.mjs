// Brave stops the hop from the admin to Zalo's login page. This prints the
// pages the main frame went through and the requests Brave blocked, with a fresh profile.
// Run: PUBLIC_URL=https://<máy>.<tailnet>.ts.net node scripts/dev/brave_zalo_login.mjs [outDir]
// Brave path: BRAVE_PATH (default: the macOS app location). No token is needed or used.
import { outDir, reporter, requireFromAdmin, requirePublicUrl } from "./dev_env.mjs";

const base = requirePublicUrl();
const out = outDir("brave_zalo_login");
const { check, exit } = reporter();
const bravePath = process.env.BRAVE_PATH ?? "/Applications/Brave Browser.app/Contents/MacOS/Brave Browser";
const { chromium } = requireFromAdmin("@playwright/test");

let browser;
try {
  browser = await chromium.launch({ executablePath: bravePath });
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, locale: "vi-VN" });
  const failed = [];
  const hops = [];
  const where = (url) => { const u = new URL(url); return u.host + u.pathname; };
  page.on("requestfailed", (r) => failed.push(`${where(r.url())} :: ${r.failure()?.errorText}`));
  page.on("framenavigated", (f) => { if (f === page.mainFrame()) hops.push(where(f.url())); });
  await page.goto(`${base}/`);
  await page.getByRole("link", { name: "Đăng nhập bằng Zalo" }).click();
  await page.waitForTimeout(8000);
  console.log("các trang đã đi qua:", hops.join(" -> "));
  console.log("request hỏng:", failed.length ? failed.slice(0, 6).join(" | ") : "không có");
  await page.screenshot({ path: `${out}/brave-after-click.png` });
  check("Brave tới được trang Zalo", /zalo/.test(new URL(page.url()).host), where(page.url()));
} catch (e) {
  check("chạy được Brave tự động", false, e instanceof Error ? e.message.split("\n")[0] : String(e));
}
await browser?.close();
exit();
