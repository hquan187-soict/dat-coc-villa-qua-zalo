// What a Host must do before a CTV can hold a room, done through the real admin UI on staging:
// set a price for every property, declare a payout account, and verify it with a VF transfer.
// The transfer is simulated (payossim.sh: signed webhook, no money); everything else is real.
// Run: zsh scripts/dev/staging_browser.sh staging_deposit_setup.mjs [outDir]
// Needs: zsh scripts/dev/payossim.sh setup <host-id>   (once)
// Account (synthetic): SIM_BANK_BIN (970422), SIM_ACCOUNT_NO (0680123456789), SIM_ACCOUNT_NAME.
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { ADMIN_URL, PUBLIC_URL, REPO, launchChrome, outDir, reporter, requireHostToken, signInWithDevToken } from "./dev_env.mjs";

const token = requireHostToken();
const out = outDir("staging_deposit_setup");
const bin = process.env.SIM_BANK_BIN ?? "970422";
const accountNo = process.env.SIM_ACCOUNT_NO ?? "0680123456789";
const accountName = process.env.SIM_ACCOUNT_NAME ?? "NGUYEN VAN A";
const { check, exit } = reporter();
const problems = [];

const browser = await launchChrome();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, locale: "vi-VN" });
page.on("pageerror", (e) => problems.push(`pageerror: ${e.message}`));
page.on("response", (r) => {
  const path = new URL(r.url()).pathname;
  if (r.status() >= 400 && path !== "/favicon.ico" && path !== "/auth/session/refresh") problems.push(`${r.status()} ${r.request().method()} ${path}`);
});
const nav = async (label) => {
  await page.getByRole("button", { name: /Thiết lập/ }).click();
  await page.getByRole("link", { name: label, exact: true }).click();
};
const accountRow = () => page.getByRole("row").filter({ hasText: accountNo });

try {
  await signInWithDevToken(page, PUBLIC_URL || ADMIN_URL, token);

  // 1. A price for every property (weekday 1.200.000, weekend 1.500.000, deposit 30%).
  await nav("Căn hộ");
  await page.getByRole("heading", { level: 1, name: "Căn hộ / Villa" }).waitFor();
  const rows = page.locator("tbody tr");
  await rows.first().waitFor();
  const count = await rows.count();
  for (let i = 0; i < count; i += 1) {
    await rows.nth(i).getByRole("link", { name: "Giá" }).click();
    const weekday = page.getByLabel("Giá ngày thường (VND/phòng/đêm)");
    await weekday.waitFor();
    await weekday.fill("");
    await weekday.pressSequentially("1200000");
    await page.getByLabel("Giá cuối tuần (T6, T7)").fill("");
    await page.getByLabel("Giá cuối tuần (T6, T7)").pressSequentially("1500000");
    await page.getByLabel("Cọc (%)").fill("30");
    const saved = page.waitForResponse((r) => r.request().method() === "PUT" && /\/pricing$/.test(new URL(r.url()).pathname));
    await page.getByRole("button", { name: "Lưu giá", exact: true }).click();
    const status = (await saved).status();
    await page.getByRole("status").filter({ hasText: "Đã lưu lúc" }).waitFor();
    check(`giá căn ${i + 1}/${count}: lưu qua giao diện`, status === 200, `PUT -> ${status}`);
    await nav("Căn hộ");
    await rows.first().waitFor();
  }

  // 2. The payout account: add it unless it is already listed.
  await nav("Tài khoản nhận tiền");
  await page.getByRole("heading", { level: 1, name: "Tài khoản nhận tiền" }).waitFor();
  await page.waitForLoadState("networkidle");
  if ((await accountRow().count()) === 0) {
    await page.getByLabel("Mã BIN ngân hàng").fill(bin);
    await page.getByLabel("Số tài khoản").fill(accountNo);
    await page.getByLabel("Tên chủ tài khoản").fill(accountName);
    await page.getByRole("button", { name: "Thêm tài khoản" }).click();
    await accountRow().waitFor();
    check("thêm tài khoản qua giao diện -> Chờ xác minh", (await accountRow().getByText("Chờ xác minh").count()) === 1);
  } else {
    console.log(`tài khoản ${accountNo} đã có sẵn`);
  }

  // 3. Verify it: ask for the VF code, "transfer" 2.000đ with that content, see the row turn green.
  if ((await accountRow().getByText("Đã xác minh").count()) === 0) {
    await accountRow().getByRole("button", { name: "Xác minh" }).click();
    const code = ((await page.locator("p.font-mono.text-2xl").textContent()) ?? "").trim();
    check("mã xác minh có dạng VF + 8 ký tự", /^VF[0-9A-HJKMNP-TV-Z]{8}$/.test(code), code);
    await page.screenshot({ path: `${out}/bank-verify-challenge.png`, fullPage: true });
    const sim = execFileSync("zsh", [resolve(REPO, "scripts/dev/payossim.sh"), "-amount", "2000", "-description", `CK ${code}`, "-account", accountNo], { encoding: "utf8" });
    console.log(sim.trim().split("\n").map((l) => `  payossim: ${l}`).join("\n"));
    check("webhook xác minh: API trả BANK_VERIFIED", /http_status=200/.test(sim) && /BANK_VERIFIED/.test(sim));
    // A dev-token session lives in memory only: leave and re-enter the screen instead of reloading.
    await nav("Căn hộ");
    await page.getByRole("heading", { level: 1, name: "Căn hộ / Villa" }).waitFor();
    await nav("Tài khoản nhận tiền");
    await accountRow().waitFor({ timeout: 15000 });
  }
  check("tài khoản hiện Đã xác minh", (await accountRow().getByText("Đã xác minh").count()) === 1);
  await page.screenshot({ path: `${out}/bank-verified.png`, fullPage: true });
} catch (e) {
  check("kịch bản chạy hết", false, e instanceof Error ? e.message.split("\n")[0] : String(e));
  await page.screenshot({ path: `${out}/failure.png`, fullPage: true });
} finally {
  await browser.close();
}
console.log(`ảnh: ${out}`);
check("không có HTTP >= 400 hay lỗi JS", problems.length === 0, problems.slice(0, 8).join(" | "));
exit();
