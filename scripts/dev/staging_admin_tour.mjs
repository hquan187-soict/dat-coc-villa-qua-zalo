// Real browser through staging with the REAL API: sign in with a dev token, open the 8 admin
// screens, measure overflow at 1440 and 390, download the ASM file, and (public address only)
// sign out. Read-only except one PUT that saves a property unchanged.
// Run: zsh scripts/dev/staging_browser.sh staging_admin_tour.mjs [outDir]
// With PUBLIC_URL set the tour goes through the Funnel address; sign-out is only checked there,
// because /auth/session/* refuses any origin other than ADMIN_BASE_URL.
import { ADMIN_URL, PUBLIC_URL, horizontalOverflow, launchChrome, outDir, reporter, requireHostToken, signInWithDevToken } from "./dev_env.mjs";

const token = requireHostToken();
const out = outDir("staging_admin_tour");
const base = PUBLIC_URL || ADMIN_URL;
const { check, exit } = reporter();
const problems = [];
const writes = [];

const screens = [
  ["Lịch", "Lịch căn"], ["Căn hộ", "Căn hộ / Villa"], ["Khách đến", "Khách đến — check-in"], ["Báo cáo cọc", "Báo cáo cọc"],
  ["CTV", "Cộng tác viên"], ["Tài khoản nhận tiền", "Tài khoản nhận tiền"], ["TrustStay", "TrustStay — chống fanpage giả"],
];

const browser = await launchChrome();
const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, locale: "vi-VN", acceptDownloads: true });
const page = await ctx.newPage();
page.on("pageerror", (e) => problems.push(`pageerror: ${e.message}`));
page.on("response", (r) => {
  const path = new URL(r.url()).pathname;
  if (r.status() >= 400 && path !== "/favicon.ico" && path !== "/auth/session/refresh") problems.push(`${r.status()} ${r.request().method()} ${path}`);
});
page.on("request", (r) => { if (r.method() !== "GET") writes.push(`${r.method()} ${new URL(r.url()).pathname}`); });
const current = async () => (await page.locator('nav a[aria-current="page"]').allTextContents()).join();

const SETUP = new Set(["Căn hộ", "CTV", "Tài khoản nhận tiền", "TrustStay"]);
async function visit(label, heading, width) {
  if (width < 1024) await page.getByRole("button", { name: /Menu/ }).click();
  if (SETUP.has(label)) {
    await page.getByRole("button", { name: /Thiết lập/ }).click();
    await page.getByRole("link", { name: label, exact: true }).click();
  } else {
    await page.getByRole("link", { name: label, exact: true }).click();
  }
  await page.getByRole("heading", { level: 1, name: heading }).waitFor({ timeout: 15000 });
  await page.waitForLoadState("networkidle");
  const extra = await horizontalOverflow(page);
  check(`${label} @${width}: mở được, không tràn ngang`, extra <= 1, extra > 1 ? `rộng hơn ${extra}px` : "");
  await page.screenshot({ path: `${out}/${label.replace(/\s+/g, "-")}-${width}.png`, fullPage: true });
}

try {
  await signInWithDevToken(page, base, token);
  check(`đăng nhập bằng dev token qua ${base}`, true);
  for (const [label, heading] of screens) {
    await visit(label, heading, 1440);
    if (label !== "Lịch") check(`nav đánh dấu ${label}`, (await current()) === label, await current());
  }

  // Properties: the summary counts what is on screen; saving a row unchanged is a real PUT.
  await page.getByRole("button", { name: /Thiết lập/ }).click();
  await page.getByRole("link", { name: "Căn hộ", exact: true }).click();
  await page.getByRole("heading", { level: 1, name: "Căn hộ / Villa" }).waitFor();
  const rows = page.locator("tbody tr");
  await rows.first().waitFor();
  const summary = (await page.locator("h1 + p").textContent()) ?? "";
  check("Căn hộ: dòng tóm tắt đếm đúng số căn trên màn", summary.startsWith(`${await rows.count()} căn`), summary);
  await rows.first().getByRole("button", { name: "Sửa" }).click();
  await page.getByRole("button", { name: "Lưu" }).click();
  await page.getByLabel("Tên căn").waitFor({ state: "detached" });
  check("Căn hộ: lưu không đổi -> PUT thật, form đóng", writes.some((w) => /^PUT \/api\/properties\/\d+$/.test(w)));
  await rows.first().getByRole("link", { name: "Giá" }).click();
  await page.getByLabel("Cọc (%)").waitFor();
  check("Căn hộ: link Giá mở trang giá", /^\/properties\/\d+\/pricing$/.test(new URL(page.url()).pathname));

  // ASM export for today.
  await page.getByRole("link", { name: "Khách đến", exact: true }).click();
  await page.getByRole("heading", { level: 1, name: "Khách đến — check-in" }).waitFor();
  await page.getByRole("button", { name: "Tải Excel" }).click();
  const [download] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: /Xác nhận tải tệp/ }).click()]);
  await download.saveAs(`${out}/asm_today.xlsx`);
  check("Khách đến: tải được tệp ASM", /\.xlsx$/.test(download.suggestedFilename()), download.suggestedFilename());

  await page.setViewportSize({ width: 390, height: 844 });
  for (const [label, heading] of screens) await visit(label, heading, 390);
  await page.getByRole("button", { name: /Menu/ }).click();
  await page.getByRole("button", { name: /Thiết lập/ }).click();
  check("điện thoại: Menu mở ra đủ 7 mục", (await page.locator("nav a:visible").count()) === 7);

  if (PUBLIC_URL) {
    const logout = page.waitForResponse((r) => r.url().includes("/auth/session/logout"));
    await page.getByRole("button", { name: "Đăng xuất" }).click();
    const status = (await logout).status();
    await page.getByRole("heading", { name: "Đăng nhập Host" }).waitFor({ timeout: 15000 });
    check("Đăng xuất -> về màn đăng nhập, máy chủ trả 204", status === 204, `status ${status}`);
  } else {
    console.log("SKIP đăng xuất: chỉ kiểm được qua PUBLIC_URL");
  }
} catch (e) {
  check("kịch bản chạy hết", false, e instanceof Error ? e.message.split("\n")[0] : String(e));
  await page.screenshot({ path: `${out}/failure.png`, fullPage: true });
} finally {
  await browser.close();
}
console.log(`ảnh: ${out}`);
check("không có HTTP >= 400 hay lỗi JS", problems.length === 0, problems.slice(0, 8).join(" | "));
exit();
