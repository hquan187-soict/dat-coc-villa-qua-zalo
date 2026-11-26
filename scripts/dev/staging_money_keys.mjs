// Real keystrokes into the price fields on staging: digits group by three while typing, the caret
// stays where the person is editing. Nothing is saved (the script asserts zero write requests).
// Run: zsh scripts/dev/staging_browser.sh staging_money_keys.mjs [outDir]
import { ADMIN_URL, PUBLIC_URL, launchChrome, outDir, reporter, requireHostToken, signInWithDevToken } from "./dev_env.mjs";

const token = requireHostToken();
const out = outDir("staging_money_keys");
const { check, exit } = reporter();
const browser = await launchChrome();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, locale: "vi-VN" });
const writes = [];
page.on("request", (r) => { if (r.method() !== "GET" && r.url().includes("/api/")) writes.push(r.method()); });
const caret = (field) => field.evaluate((el) => el.selectionStart);

try {
  await signInWithDevToken(page, PUBLIC_URL || ADMIN_URL, token);
  await page.getByRole("button", { name: /Thiết lập/ }).click();
  await page.getByRole("link", { name: "Căn hộ", exact: true }).click();
  await page.locator("tbody tr").first().getByRole("link", { name: "Giá" }).click();
  const rate = page.getByLabel("Giá ngày thường (VND/phòng/đêm)");
  await rate.waitFor();
  await rate.fill("");
  const seen = [];
  for (const key of "1000000") { await rate.press(key); seen.push(await rate.inputValue()); }
  check("gõ 1000000 từng phím", seen.join(" | ") === "1 | 10 | 100 | 1.000 | 10.000 | 100.000 | 1.000.000", seen.join(" | "));
  check("gõ ở cuối: con trỏ vẫn ở cuối", (await caret(rate)) === 9, `vị trí ${await caret(rate)}`);

  await rate.evaluate((el) => el.setSelectionRange(1, 1));
  await rate.press("2");
  check("chèn giữa số -> 12.000.000, con trỏ sau số vừa gõ", (await rate.inputValue()) === "12.000.000" && (await caret(rate)) === 2, `${await rate.inputValue()}, vị trí ${await caret(rate)}`);
  await rate.press("Backspace");
  check("xoá số vừa chèn -> 1.000.000, con trỏ sau số 1", (await rate.inputValue()) === "1.000.000" && (await caret(rate)) === 1, `${await rate.inputValue()}, vị trí ${await caret(rate)}`);
  await rate.press("a");
  await rate.press("-");
  check("gõ chữ và dấu: bị bỏ qua", (await rate.inputValue()) === "1.000.000", await rate.inputValue());

  await page.getByLabel("Cọc (%)").fill("30");
  const hint = (await page.locator("#deposit-example").textContent()) ?? "";
  check("dòng ví dụ tiền cọc tính theo số đang gõ", /300\.000\s₫/.test(hint), hint);
  const override = page.getByLabel("Giá riêng (VND)");
  await override.pressSequentially("2500000");
  check("ô Giá riêng cũng nhóm số", (await override.inputValue()) === "2.500.000", await override.inputValue());
  await page.screenshot({ path: `${out}/money-1440.png` });
  check("không gửi gì lên máy chủ (chưa bấm Lưu)", writes.length === 0, `${writes.length} request ghi`);
} catch (e) {
  check("kịch bản chạy hết", false, e instanceof Error ? e.message.split("\n")[0] : String(e));
}
await browser.close();
exit();
