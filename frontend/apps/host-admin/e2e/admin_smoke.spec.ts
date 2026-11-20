/** Playwright smoke run over the admin screens in a real browser (not part of the unit suite). */
import { expect, test, type Page } from "@playwright/test";

const hostToken = process.env.HOST_TOKEN ?? "";
const ctvToken = process.env.CTV_TOKEN ?? "";

async function login(page: Page, token: string) {
  await page.goto("/");
  await page.getByLabel("Dev token").fill(token);
  await page.getByRole("button", { name: "Đăng nhập" }).click();
}

test.skip(!hostToken || !ctvToken, "needs HOST_TOKEN and CTV_TOKEN from cmd/devtoken");

test("Host: lịch -> báo cáo cọc (VND, giờ VN) -> CTV -> giá", async ({ page }) => {
  await login(page, hostToken);
  await expect(page.getByRole("heading", { name: "Lịch căn" })).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "Phòng 1" })).toBeVisible();
  await page.getByRole("link", { name: "Báo cáo cọc" }).click();
  await expect(page.getByRole("heading", { name: "Báo cáo cọc" })).toBeVisible();
  await page.getByRole("button", { name: /Thiết lập/ }).click();
  await page.getByRole("link", { name: "CTV" }).click();
  await expect(page.getByRole("heading", { name: "Cộng tác viên" })).toBeVisible();
  await page.getByRole("link", { name: "Lịch" }).click();
  await page.getByRole("link", { name: /Giá/ }).click();
  await expect(page.getByLabel("Cọc (%)")).toBeVisible();
  await page.getByLabel("Cọc (%)").fill("0");
  await page.getByRole("button", { name: "Lưu giá", exact: true }).click();
  // Not getByRole("alert"): Next adds its own role=alert route announcer.
  await expect(page.getByText("Cọc phải từ 1 đến 100%")).toBeVisible();
});

test("CTV token -> 403", async ({ page }) => {
  await login(page, ctvToken);
  await expect(page.getByRole("heading", { name: /403/ })).toBeVisible();
});

test("Báo cáo cọc hiển thị VND + giờ Việt Nam (trình duyệt ở New York)", async ({ page }) => {
  await login(page, hostToken);
  await page.getByRole("link", { name: "Báo cáo cọc" }).click();
  const row = page.getByRole("row").filter({ hasText: /^.*VS[0-9A-Z]{8}/ }).first();
  await expect(row).toContainText(/\d{1,3}(\.\d{3})+\s₫/);
  await expect(row).toContainText(/\d{2}\/\d{2}\/\d{4} \d{2}:\d{2}/);
  await page.screenshot({ path: "test-results/admin_report.png", fullPage: true });
});
