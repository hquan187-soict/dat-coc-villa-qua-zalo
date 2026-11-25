// Layout regression test. Serves the real CTV shell (layout_harness) on a Vite
// dev server, walks it like a CTV would (pick a villa -> nights -> room -> name -> hold -> QR ->
// "Khách đến") and checks every state at 390 and 1440: nothing past the screen edge, no control stuck
// under another element, no JS error. It then re-introduces the three faults with CSS and
// requires the checks to catch them, so a green run cannot come from a blind detector.
// Run: node frontend/apps/ctv-miniapp/e2e/layout_check.mjs
import { spawn } from "node:child_process";
import { setTimeout as sleep } from "node:timers/promises";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { launchChrome, horizontalOverflow, reporter } from "../../../../scripts/dev/dev_env.mjs";
import { coveredControls, pastScreenEdge } from "../../../../scripts/dev/layout_invariants.mjs";

const here = dirname(fileURLToPath(import.meta.url));
const appDir = resolve(here, "..");
const PORT = Number(process.env.HARNESS_PORT ?? 5219);
const url = `http://127.0.0.1:${PORT}/e2e/layout_harness.html`;
const SIZES = [{ name: "390", width: 390, height: 820 }, { name: "1440", width: 1440, height: 900 }];

async function waitReady(tries = 80) {
  for (let i = 0; i < tries; i += 1) {
    try { if ((await fetch(url)).ok) return; } catch { /* not up yet */ }
    await sleep(500);
  }
  throw new Error("Vite dev server did not come up");
}

/** The states a CTV passes through, in order; each leaves the page in that state. */
const STATES = [
  ["chọn căn", async (page) => {
    await page.goto(url, { waitUntil: "domcontentloaded" });
    await page.getByRole("button", { name: /Villa Sương Mai/ }).waitFor({ timeout: 20000 });
  }],
  ["form giữ căn", async (page) => {
    await page.getByRole("button", { name: /Villa Sương Mai/ }).click();
    const nights = page.locator(".ctv-night");
    await nights.nth(3).click(); // first night
    await nights.nth(4).click(); // last night
    await page.locator(".ctv-room:not([disabled])").first().click();
    await page.getByLabel("Tên khách").fill("Nguyễn Thị Minh Khai");
    await page.locator(".ctv-thumb-bar button:not([disabled])").waitFor();
  }],
  ["QR cọc", async (page) => {
    await page.locator(".ctv-thumb-bar button:not([disabled])").click();
    await page.locator(".ctv-amount").waitFor();
    await page.getByRole("button", { name: "QR phần còn lại" }).waitFor({ timeout: 15000 }); // first poll
  }],
  ["khách đến", async (page) => {
    await page.locator(".zaui-bottom-navigation-item").nth(1).click();
    await page.locator(".ctv-arrival").first().click(); // open the first guest's actions
    await page.getByRole("button", { name: "Quét CCCD" }).waitFor();
  }],
  ["nhập tay CCCD", async (page) => {
    await page.getByRole("button", { name: "Nhập tay" }).click();
    await page.getByLabel("Số CCCD").waitFor();
    await page.locator(".ctv-asm-details summary").click();
    await page.getByLabel("Ngày cấp").waitFor();
  }],
];

/** Layout faults, re-introduced on the hold form; each must make its check fail. */
const REGRESSIONS = [
  ["thanh hành động tụt xuống dưới thanh tab", ".ctv-thumb-bar{bottom:0!important}", async (page) => (await coveredControls(page)).length > 0],
  ["trang không chừa chỗ cho thanh hành động", ".ctv-page{padding-bottom:0!important}", async (page) => (await coveredControls(page)).length > 0],
  ["dòng lịch rộng hơn màn hình", ".ctv-night{min-width:520px}", async (page) => (await pastScreenEdge(page)).length > 0],
];

const vite = spawn("pnpm", ["exec", "vite", "--port", String(PORT), "--strictPort", "--host", "127.0.0.1", "--clearScreen", "false"],
  { cwd: appDir, stdio: "inherit", detached: true }); // own process group, so the whole tree can be stopped
function stopVite() {
  try {
    if (vite.pid) process.kill(-vite.pid, "SIGTERM");
  } catch (e) {
    if (e instanceof Error && "code" in e && e.code === "ESRCH") return; // already gone
    throw e;
  }
}

const { check, exit } = reporter();
let browser;
try {
  await waitReady();
  browser = await launchChrome();
  for (const size of SIZES) {
    const page = await browser.newPage({ viewport: { width: size.width, height: size.height }, locale: "vi-VN" });
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    for (const [name, enter] of STATES) {
      await enter(page);
      const overflow = await horizontalOverflow(page);
      const past = await pastScreenEdge(page);
      check(`${name} @${size.name}: không tràn ngang`, overflow === 0 && past.length === 0, [overflow ? `trang thừa ${overflow}px` : "", ...past].filter(Boolean).join("; "));
      const covered = await coveredControls(page);
      check(`${name} @${size.name}: không nút nào bị che`, covered.length === 0, covered.join("; "));
    }
    check(`@${size.name}: không lỗi JS`, errors.length === 0, errors.slice(0, 3).join(" | "));
    await page.close();
  }

  const page = await browser.newPage({ viewport: { width: 390, height: 820 }, locale: "vi-VN" });
  await STATES[0][1](page);
  await STATES[1][1](page);
  for (const [name, css, caught] of REGRESSIONS) {
    const style = await page.addStyleTag({ content: css });
    check(`tự kiểm: bắt được "${name}"`, await caught(page));
    await style.evaluate((node) => node.remove());
  }
  await page.close();
} catch (e) {
  check("kịch bản chạy hết", false, e instanceof Error ? e.message.split("\n")[0] : String(e));
} finally {
  if (browser) await browser.close();
  stopVite();
}
exit();
