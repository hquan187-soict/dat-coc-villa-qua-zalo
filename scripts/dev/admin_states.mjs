// Screenshots of every admin screen and its opened states (forms, menu, empty, error) against the
// mock API, plus two measurements per shot: horizontal overflow and JS errors.
// Needs: sh scripts/dev/mock_admin_serve.sh    Run: node scripts/dev/admin_states.mjs [outDir]
import { MOCK_ADMIN_URL, MOCK_API_URL, horizontalOverflow, launchChrome, outDir } from "./dev_env.mjs";

const out = outDir("admin_states");
const scenario = (name) => fetch(`${MOCK_API_URL}/__scenario/${name}`, { method: "POST" });
const screens = [
  ["calendar", "/"], ["properties", "/properties"], ["arrivals", "/arrivals"], ["deposits", "/reports/deposits"],
  ["ctvs", "/ctvs"], ["bank", "/bank-accounts"], ["truststay", "/truststay"], ["pricing", "/properties/1/pricing"],
];

const browser = await launchChrome();
const errors = [];
const overflow = [];

async function shot(name, width, path, act) {
  const page = await browser.newPage({ viewport: { width, height: width < 500 ? 844 : 900 }, locale: "vi-VN" });
  page.on("pageerror", (e) => errors.push(`${name}@${width}: ${e.message}`));
  page.on("console", (m) => {
    if (m.type() === "error" && !/favicon|404|500/.test(m.text())) errors.push(`${name}@${width}: ${m.text().slice(0, 120)}`);
  });
  await page.goto(MOCK_ADMIN_URL + "/auth/zalo/web/start");
  await page.getByRole("heading", { name: "Lịch căn" }).waitFor();
  if (path !== "/") await page.goto(MOCK_ADMIN_URL + path);
  await page.locator("#admin-nav").waitFor({ state: "attached" });
  await page.getByRole("heading", { level: 1 }).waitFor();
  await page.waitForLoadState("networkidle");
  if (act) await act(page);
  const extra = await horizontalOverflow(page);
  if (extra > 1) overflow.push(`${name}@${width}: trang rộng hơn màn ${extra}px`);
  await page.screenshot({ path: `${out}/${name}-${width}.png`, fullPage: true });
  await page.close();
}

const button = (page, name) => page.getByRole("button", { name });
const openCheckin = async (page) => {
  await button(page, "Check-in").first().click();
  await page.getByLabel("Số CCCD (12 số)").fill("001099012345");
  await page.getByText("Báo cáo lưu trú — 4 mục tuỳ chọn").click();
  await page.getByLabel("Ngày sinh").fill("01011999");
};

await scenario("full");
for (const [name, path] of screens) for (const w of [1440, 768, 390]) await shot(name, w, path);

// Opened states.
for (const w of [1440, 390]) {
  await shot("arrivals-form", w, "/arrivals", openCheckin);
  await shot("properties-create", w, "/properties", (p) => button(p, "+ Thêm căn").click());
  await shot("bank-verify", w, "/bank-accounts", async (p) => { await button(p, "Xác minh").click(); await p.getByText("VF7K2M9QPA").waitFor(); });
  await shot("truststay-link", w, "/truststay", async (p) => { await button(p, "Lấy link badge").first().click(); await button(p, "Chép link").waitFor(); });
}
await shot("arrivals-form-error", 1440, "/arrivals", async (p) => { await openCheckin(p); await button(p, "Xác nhận check-in").click(); });
await shot("arrivals-tomorrow", 1440, "/arrivals", async (p) => { await button(p, "Ngày mai").click(); await p.waitForLoadState("networkidle"); });
await shot("arrivals-export-confirm", 1440, "/arrivals", (p) => button(p, "Tải Excel").click());
await shot("properties-edit", 1440, "/properties", (p) => button(p, "Sửa").nth(2).click());
await shot("nav-open", 390, "/properties", (p) => button(p, "Menu").click());
await shot("ctvs-invite", 1440, "/ctvs", async (p) => { await button(p, "Tạo mã mời").click(); await p.getByText("VI-7K2M9-QPA4T").waitFor(); });
await shot("ctvs-revoke", 390, "/ctvs", (p) => button(p, "Thu hồi").first().click());
await shot("pricing-none", 1440, "/properties/3/pricing");
await shot("pricing-error", 390, "/properties/1/pricing", async (p) => {
  await p.getByLabel("Cọc (%)").fill("0");
  await p.getByRole("button", { name: "Lưu giá", exact: true }).click();
});

await scenario("empty");
for (const [name, path] of screens.slice(0, 7)) for (const w of [1440, 390]) await shot(`${name}-empty`, w, path);
await scenario("error");
for (const [name, path] of screens.slice(0, 7)) await shot(`${name}-error`, 1440, path);
await scenario("full");
await browser.close();

console.log(`ảnh: ${out}`);
console.log(errors.length ? `LỖI JS:\n${errors.join("\n")}` : "0 lỗi JS");
console.log(overflow.length ? `TRÀN NGANG:\n${overflow.join("\n")}` : "không trang nào tràn ngang");
process.exit(errors.length || overflow.length ? 1 : 0);
