import { expect, test } from "@playwright/test";
import { apiContext, apiLogin, orgIdFor } from "./support/api";
import { expectNoSeriousViolations } from "./support/axe";
import { accounts, SEED_EVENT_SLUG } from "./support/env";
import { loginUI, waitH1 } from "./support/ui";

/**
 * axe di layar kunci (PLAN §7 Aksesibilitas, M7): 0 pelanggaran serious/critical, tag WCAG
 * 2.0/2.1/2.2 A+AA, hasil lengkap dilampirkan sebagai JSON per layar. Berjalan di viewport tiap
 * project: desktop (chrome, webkit) dan HP (iphone-13, pixel-5). Halaman bayar dan tiket diperiksa
 * di flows.spec.ts karena butuh pendaftaran yang sedang berjalan.
 */

test("a11y beranda", async ({ page }) => {
  await page.goto("/");
  await waitH1(page);
  await expectNoSeriousViolations(page, "beranda");
});

test("a11y detail event", async ({ page }) => {
  await page.goto(`/events/${SEED_EVENT_SLUG}`);
  await waitH1(page);
  await expect(page.getByText("Rp25.000").first()).toBeVisible();
  await expectNoSeriousViolations(page, "detail-event");
});

test("a11y syarat dan kebijakan refund", async ({ page }) => {
  await page.goto("/syarat");
  await waitH1(page, "Syarat dan Ketentuan");
  await expectNoSeriousViolations(page, "syarat");
  await page.goto("/kebijakan-refund");
  await waitH1(page, "Kebijakan Refund");
  await expectNoSeriousViolations(page, "kebijakan-refund");
});

test("a11y login", async ({ page }) => {
  await page.goto("/login");
  await waitH1(page, "Masuk");
  await expectNoSeriousViolations(page, "login");
});

test("a11y /app peserta", async ({ page }) => {
  await loginUI(page, accounts.peserta);
  await expect(page).toHaveURL(/\/app(\/|\?|$)/);
  await waitH1(page);
  await expectNoSeriousViolations(page, "app");
});

test("a11y panel dashboard", async ({ page }) => {
  const api = await apiContext();
  const token = await apiLogin(api, accounts.panitia);
  const org = await orgIdFor(api, token, accounts.orgSlug);
  await api.dispose();
  await loginUI(page, accounts.panitia, `/panel/${org.id}`);
  await waitH1(page);
  await expect(page.getByText("Pendaftar", { exact: true }).first()).toBeVisible();
  await expectNoSeriousViolations(page, "panel-dashboard");
});

test("a11y menu HP terbuka (header di bawah md)", async ({ page, isMobile }) => {
  test.skip(!isMobile, "Menu details hanya tampil di bawah md; diperiksa di project HP.");
  await loginUI(page, accounts.panitia);
  await waitH1(page);
  const menu = page.getByRole("navigation", { name: "Navigasi utama" });
  const toggle = menu.getByLabel("Menu lainnya");
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  const panel = menu.getByRole("link", { name: "Panel panitia" });
  await expect(panel).toBeVisible();
  await expectNoSeriousViolations(page, "menu-hp");
  // Escape menutup menu dan mengembalikan fokus ke tombol menu (MASTER §13).
  await page.keyboard.press("Escape");
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(panel).toBeHidden();
  await expect(toggle).toBeFocused();
});

test("a11y scanner gerbang", async ({ page }) => {
  await page.goto("/absensi/pasang");
  await expect(page.locator("#home-title")).toBeVisible();
  await expect(page.locator("#enroll-form")).toBeVisible();
  await expectNoSeriousViolations(page, "scanner");
});
