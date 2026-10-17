import { existsSync } from "node:fs";
import { defineConfig, devices, type Project } from "@playwright/test";

/**
 * E2E UI Eventbemhim (PLAN §7, §10.1 M7, §10.5 report-shots) terhadap stack yang sudah berjalan.
 *
 *   cd web && npx playwright test                          # chrome (atau chromium) + report-shots
 *   cd web && npx playwright test --project=chrome         # alur, publik, a11y saja
 *   cd web && npx playwright test --project=report-shots   # alur + beranda, simpan PNG laporan
 *   cd web && npx playwright test --project=chrome --project=webkit \
 *     --project=iphone-13 --project=pixel-5                # desktop + WebKit + HP (BL-83)
 *
 * Env: E2E_BASE_URL (default http://127.0.0.1:3017), E2E_API_URL (default = E2E_BASE_URL),
 * E2E_BROWSER=chrome|chromium, E2E_SHOTS=0 (lewati report-shots), E2E_WORKERS, E2E_TRIPAYSIM=docker.
 * Kredensial demo dibaca dari .env secara internal (web/e2e/support/env.ts), tidak pernah dicetak;
 * trace dimatikan agar nilai isian (sandi) tidak tersimpan di artefak.
 */
const BASE_URL = process.env.E2E_BASE_URL ?? "http://127.0.0.1:3017";

const CHROME_PATHS: Partial<Record<NodeJS.Platform, string[]>> = {
  darwin: ["/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"],
  linux: ["/opt/google/chrome/chrome", "/usr/bin/google-chrome", "/usr/bin/google-chrome-stable"],
  win32: [
    `${process.env.PROGRAMFILES ?? "C:\\Program Files"}\\Google\\Chrome\\Application\\chrome.exe`,
  ],
};
const hasChrome = (CHROME_PATHS[process.platform] ?? []).some((p) => existsSync(p));
/** Browser utama: Chrome stabil bila terpasang, Chromium bawaan Playwright sebagai cadangan. */
const BROWSER = process.env.E2E_BROWSER ?? (hasChrome ? "chrome" : "chromium");

// Tanpa --project hanya satu project browser yang jalan (alur memutasi data; jangan dobel).
// Nilai disimpan di env agar proses worker (argv berbeda) melihat keputusan yang sama.
process.env.E2E_EXPLICIT_PROJECT ??= process.argv.some(
  (a) => a === "--project" || a.startsWith("--project="),
)
  ? "1"
  : "0";
const explicit = process.env.E2E_EXPLICIT_PROJECT === "1";
const SKIP_ALL = /.*/;

// Kamera palsu tanpa dialog izin untuk halaman pemindai (/absensi).
const launchOptions = {
  args: ["--use-fake-ui-for-media-stream", "--use-fake-device-for-media-stream"],
};
const chromeUse = { ...devices["Desktop Chrome"], channel: "chrome", launchOptions };
const chromiumUse = { ...devices["Desktop Chrome"], launchOptions };

/**
 * Lintas mesin dan HP (BL-83): halaman publik, a11y (axe di viewport project, jadi viewport HP
 * untuk iphone-13 dan pixel-5), serta alur peserta (daftar, bayar BRIVA lewat tripaysim, tiket
 * dan QR, axe di halaman bayar dan tiket). Alur panitia (tag @panitia: panel, pemindai, tutup
 * event, sertifikat) tetap hanya di project desktop Chrome. Hanya jalan bila dipilih lewat
 * --project agar run bawaan tidak membuat transaksi sandbox tambahan. WebKit butuh
 * `npx playwright install webkit`; Pixel 5 memakai Chrome stabil bila terpasang.
 */
function deviceProject(name: string, use: Project["use"]): Project {
  return { name, use, grepInvert: /@panitia/, testIgnore: explicit ? undefined : SKIP_ALL };
}

const projects: Project[] = [
  {
    name: "chrome",
    use: chromeUse,
    testIgnore: !explicit && BROWSER !== "chrome" ? SKIP_ALL : undefined,
  },
  {
    name: "chromium",
    use: chromiumUse,
    testIgnore: !explicit && BROWSER !== "chromium" ? SKIP_ALL : undefined,
  },
  {
    // Gambar laporan: alur yang sama + beranda, maksimal 6 PNG ke docs/laporan/img/.
    name: "report-shots",
    testMatch: ["flows.spec.ts", "public.spec.ts"],
    testIgnore: !explicit && process.env.E2E_SHOTS === "0" ? SKIP_ALL : undefined,
    metadata: { shots: true },
    use: {
      ...(BROWSER === "chrome" ? chromeUse : chromiumUse),
      viewport: { width: 1280, height: 800 },
      deviceScaleFactor: 2,
      locale: "id-ID",
      timezoneId: "Asia/Jakarta",
    },
  },
  deviceProject("webkit", { ...devices["Desktop Safari"] }),
  deviceProject("iphone-13", { ...devices["iPhone 13"] }),
  deviceProject("pixel-5", {
    ...devices["Pixel 5"],
    ...(BROWSER === "chrome" ? { channel: "chrome" } : {}),
    launchOptions,
  }),
];

export default defineConfig({
  testDir: "./e2e",
  testMatch: "**/*.spec.ts",
  outputDir: "test-results",
  timeout: 120_000,
  expect: { timeout: 15_000 },
  fullyParallel: false,
  workers: Number(process.env.E2E_WORKERS ?? 2),
  retries: 0,
  forbidOnly: Boolean(process.env.CI),
  reporter: [["list"], ["json", { outputFile: "../artifacts/playwright.json" }]],
  use: {
    baseURL: BASE_URL,
    locale: "id-ID",
    timezoneId: "Asia/Jakarta",
    trace: "off",
    video: "off",
    screenshot: "only-on-failure",
    actionTimeout: 15_000,
    navigationTimeout: 30_000,
  },
  projects,
});
