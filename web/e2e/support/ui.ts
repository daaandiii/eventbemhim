import { mkdirSync } from "node:fs";
import { resolve } from "node:path";
import { type Browser, expect, type Page, test } from "@playwright/test";
import { demoPassword, REPO_ROOT } from "./env";

/** Folder gambar laporan (PLAN §10.5 report-shots). */
export const SHOTS_DIR = process.env.E2E_SHOTS_DIR ?? resolve(REPO_ROOT, "docs/laporan/img");

/** Nama berkas tetap, maksimal 6 gambar. */
export const SHOT_NAMES = [
  "beranda",
  "checkout-event",
  "tiket-qr",
  "panel-dashboard",
  "view-360",
  "scanner-valid",
] as const;
export type ShotName = (typeof SHOT_NAMES)[number];

/** Simpan screenshot hanya pada project report-shots (metadata.shots). */
export async function shot(page: Page, name: ShotName) {
  const info = test.info();
  if (!info.project.metadata?.shots) return;
  mkdirSync(SHOTS_DIR, { recursive: true });
  const index = SHOT_NAMES.indexOf(name) + 1;
  await page.screenshot({
    path: resolve(SHOTS_DIR, `e2e-${String(index).padStart(2, "0")}-${name}.png`),
    animations: "disabled",
    caret: "hide",
  });
}

/** Login lewat form /login (UI). Sandi tidak pernah dicetak; trace dimatikan di config. */
export async function loginUI(page: Page, email: string, next?: string) {
  await page.goto(next ? `/login?next=${encodeURIComponent(next)}` : "/login");
  await expect(page.getByRole("heading", { level: 1, name: "Masuk" })).toBeVisible();
  await page.getByLabel("Email", { exact: true }).fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(demoPassword());
  await page.getByRole("button", { name: "Masuk", exact: true }).click();
  await expect(page).not.toHaveURL(/\/login(\?|$)/, { timeout: 20_000 });
}

/** Konteks browser baru dengan opsi project yang sama (baseURL, locale, viewport, DPR). */
export async function newProjectContext(browser: Browser) {
  const use = test.info().project.use;
  return browser.newContext({
    baseURL: use.baseURL,
    locale: use.locale,
    timezoneId: use.timezoneId,
    viewport: use.viewport,
    deviceScaleFactor: use.deviceScaleFactor,
    userAgent: use.userAgent,
    permissions: ["camera"],
  });
}

/** Tunggu h1 halaman SPA tampil (rute lazy selesai dimuat). */
export async function waitH1(page: Page, name?: string | RegExp) {
  const h1 = page.getByRole("heading", { level: 1, ...(name ? { name } : {}) }).first();
  await expect(h1).toBeVisible({ timeout: 20_000 });
  return h1;
}
