import { expect, test } from "@playwright/test";
import { SEED_EVENT_SLUG } from "./support/env";
import { shot, waitH1 } from "./support/ui";

/** Halaman publik dan privasi (tanpa login). Data dibaca dari seed, tidak dimutasi. */

test("beranda: judul, daftar event, judul dokumen", async ({ page }) => {
  await page.goto("/");
  await waitH1(page, "Event BEM dan HIMA UNIPI");
  await expect(page).toHaveTitle(/.+/);
  await expect(page.getByRole("link", { name: /Seminar|Event/ }).first()).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
  await shot(page, "beranda");
});

test("daftar dan detail event publik: anonim diarahkan masuk untuk mendaftar", async ({ page }) => {
  await page.goto("/events");
  await waitH1(page);
  await page.goto(`/events/${SEED_EVENT_SLUG}`);
  const h1 = await waitH1(page);
  await expect(h1).not.toHaveText("");
  await expect(page.getByText("Rp25.000").first()).toBeVisible();
  await expect(page.getByText(/Waktu|Tempat|Penyelenggara/).first()).toBeVisible();
  const cta = page.getByRole("button", { name: "Masuk untuk mendaftar" }).first();
  await expect(cta).toBeVisible();
  await cta.click();
  await expect(page).toHaveURL(new RegExp(`/login\\?next=%2Fevents%2F${SEED_EVENT_SLUG}`));
  await waitH1(page, "Masuk");
});

test("pemberitahuan privasi: judul, prosesor, kontak, tautan dari login", async ({ page }) => {
  await page.goto("/privasi");
  await waitH1(page, "Pemberitahuan Privasi");
  await expect(page).toHaveTitle(/Pemberitahuan Privasi/);
  await expect(page.locator("h2#prosesor")).toBeVisible();
  await expect(page.locator("h2#kontak")).toBeVisible();
  await page.goto("/login");
  await page.getByRole("link", { name: "Baca Pemberitahuan Privasi" }).click();
  await expect(page).toHaveURL(/\/privasi$/);
  await waitH1(page, "Pemberitahuan Privasi");
});

test("syarat dan kebijakan refund: tautan footer, judul halaman dan dokumen", async ({ page }) => {
  await page.goto("/");
  await waitH1(page, "Event BEM dan HIMA UNIPI");
  const footer = page.getByRole("contentinfo");
  await footer.getByRole("link", { name: "Syarat & Ketentuan", exact: true }).click();
  await expect(page).toHaveURL(/\/syarat$/);
  await waitH1(page, "Syarat dan Ketentuan");
  await expect(page).toHaveTitle(/Syarat dan Ketentuan/);
  await footer.getByRole("link", { name: "Kebijakan Refund", exact: true }).click();
  await expect(page).toHaveURL(/\/kebijakan-refund$/);
  await waitH1(page, "Kebijakan Refund");
  await expect(page).toHaveTitle(/Kebijakan Refund/);
});

test("verifikasi sertifikat: kode tidak dikenal ditolak dengan pesan jelas", async ({ page }) => {
  await page.goto("/verify/TIDAK-ADA-0000");
  await waitH1(page, "Verifikasi sertifikat");
  await expect(page.getByText("Sertifikat tidak ditemukan")).toBeVisible();
});

test("rute tidak dikenal menampilkan halaman 404 dan area peserta butuh login", async ({
  page,
}) => {
  await page.goto("/tidak-ada-halaman-ini");
  await waitH1(page, "Halaman tidak ditemukan");
  await page.goto("/app");
  await expect(page).toHaveURL(/\/login/, { timeout: 20_000 });
});
