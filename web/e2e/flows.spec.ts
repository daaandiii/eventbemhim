import { type APIRequestContext, type BrowserContext, expect, test } from "@playwright/test";
import {
  apiContext,
  apiLogin,
  closeIfOpen,
  createPaidEvent,
  type E2EEvent,
  orgIdFor,
  settleStalePending,
  waitCertificate,
  waitTicketReady,
} from "./support/api";
import { expectNoSeriousViolations } from "./support/axe";
import { accounts, mask } from "./support/env";
import { tripaysimPaid } from "./support/tripaysim";
import { loginUI, newProjectContext, shot, waitH1 } from "./support/ui";

/**
 * Alur UI ujung ke ujung terhadap stack berjalan (PLAN §4.0, M7):
 * (1) peserta daftar event berbayar, bayar BRIVA (Tripay sandbox nyata), tripaysim PAID, tiket + QR,
 *     dengan axe di halaman bayar dan tiket (viewport project, termasuk HP);
 * (2) panitia dashboard, peserta, 360, gerbang, scan VALID lalu DUPLIKAT, tutup event,
 *     sertifikat terbit, verifikasi publik. Tag @panitia: hanya di project desktop Chrome
 *     (project webkit, iphone-13, pixel-5 menyaringnya lewat grepInvert, BL-83).
 * Event berbayar adalah klon Event A per run (fixture API) agar data seed tetap utuh.
 */
test.describe.configure({ mode: "serial" });

type FlowState = {
  api: APIRequestContext;
  panitiaToken: string;
  pesertaToken: string;
  org: { id: string; name: string };
  event: E2EEvent;
  registrationId: string;
  ticketShortCode: string;
};

const state = {} as FlowState;

test.beforeAll(async () => {
  const testInfo = test.info();
  state.api = await apiContext();
  state.panitiaToken = await apiLogin(state.api, accounts.panitia);
  state.pesertaToken = await apiLogin(state.api, accounts.peserta);
  state.org = await orgIdFor(state.api, state.panitiaToken, accounts.orgSlug);
  const tag = testInfo.project.name
    .replace(/[^a-z0-9]/gi, "")
    .slice(0, 8)
    .toLowerCase();
  const settled = await settleStalePending(state.api, state.pesertaToken, tag, tripaysimPaid);
  if (settled.length) {
    testInfo.annotations.push({ type: "cleanup", description: settled.join(", ") });
  }
  state.event = await createPaidEvent(state.api, state.panitiaToken, state.org.id, tag);
});

test.afterAll(async () => {
  // Bila alur gagal sebelum langkah tutup, tutup event klon agar tidak tampil sebagai event aktif.
  if (state.api && state.event) {
    await closeIfOpen(state.api, state.panitiaToken, state.org.id, state.event).catch(() => {});
  }
  await state.api?.dispose();
});

test("peserta: daftar event berbayar, bayar BRIVA, tiket dan QR tampil", async ({ page }) => {
  test.setTimeout(300_000);

  await test.step("login peserta", async () => {
    await loginUI(page, accounts.peserta);
    await expect(page).toHaveURL(/\/app(\/|\?|$)/);
  });

  await test.step("buka detail event berbayar", async () => {
    await page.goto(`/events/${state.event.slug}`);
    await waitH1(page, state.event.title);
    await expect(page.getByText("Rp25.000").first()).toBeVisible();
  });

  await test.step("daftar + persetujuan PDP", async () => {
    await page.getByRole("button", { name: "Daftar event" }).first().click();
    const dialog = page.getByRole("dialog");
    await expect(
      dialog.getByRole("heading", { name: "Persetujuan pemrosesan data pribadi" }),
    ).toBeVisible();
    await dialog.getByLabel(/Saya menyetujui pemrosesan data pribadi/).check();
    await dialog.getByLabel(/Saya berusia 18 tahun atau lebih/).check();
    await dialog.getByRole("button", { name: "Daftar event" }).click();
    await expect(page).toHaveURL(/\/app\/pendaftaran\/[0-9a-f-]{36}/, { timeout: 20_000 });
    state.registrationId = new URL(page.url()).pathname.split("/").pop() ?? "";
    expect(state.registrationId).toMatch(/^[0-9a-f-]{36}$/);
  });

  let reference = "";
  await test.step("pilih kanal BRIVA dan buat kode pembayaran (Tripay sandbox)", async () => {
    // Kartu status juga berjudul "Pilih metode pembayaran"; ambil section pemilih kanal.
    const picker = page.locator('section[aria-labelledby="pilih-metode"]');
    await expect(picker).toBeVisible({ timeout: 30_000 });
    await picker.locator('input[type="radio"][value="BRIVA"]').check();
    await expect(picker.getByText("Total bayar", { exact: true })).toBeVisible();
    // Fase 2b: persetujuan S&K (tiket berbayar tidak dapat di-refund) wajib dicentang.
    await picker.getByRole("checkbox", { name: /Syarat dan Ketentuan/ }).check();
    await picker.getByRole("button", { name: "Lanjutkan", exact: true }).click();
    const confirm = page.getByRole("dialog");
    await expect(confirm.getByRole("heading", { name: "Konfirmasi pembayaran" })).toBeVisible();
    const [res] = await Promise.all([
      page.waitForResponse(
        (r) =>
          r.request().method() === "POST" &&
          /\/api\/v1\/registrations\/[^/]+\/payments$/.test(new URL(r.url()).pathname),
        { timeout: 60_000 },
      ),
      confirm.getByRole("button", { name: "Buat kode pembayaran" }).click(),
    ]);
    expect([200, 201], `POST payments HTTP ${res.status()}`).toContain(res.status());
    const payment = (await res.json()) as { reference?: string; simulated?: boolean };
    reference = payment.reference ?? "";
    expect(reference, "reference Tripay sandbox").toBeTruthy();
    expect(payment.simulated ?? false, "pembayaran bukan simulasi").toBe(false);
  });

  await test.step("instruksi bayar tampil", async () => {
    await expect(page.getByRole("heading", { name: "Selesaikan pembayaran" })).toBeVisible();
    await expect(page.getByText("Nomor Virtual Account")).toBeVisible();
    await expect(page.getByRole("heading", { name: "Cara membayar" })).toBeVisible();
    // Gambar: judul event di atas, lalu stepper, status, dan kartu pembayaran (VA + instruksi).
    await page
      .getByRole("heading", { level: 1 })
      .evaluate((h1) => window.scrollTo(0, h1.getBoundingClientRect().top + window.scrollY - 24));
    await shot(page, "checkout-event");
  });

  await test.step("a11y halaman bayar (menunggu pembayaran)", async () => {
    await expectNoSeriousViolations(page, "pendaftaran-bayar");
  });

  await test.step("tripaysim PAID ke callback", async () => {
    const out = await tripaysimPaid(reference);
    test.info().annotations.push({ type: "tripaysim", description: `${mask(reference)} ${out}` });
  });

  await test.step("UI menampilkan tiket + QR", async () => {
    await expect(async () => {
      await page.goto(`/app/tiket?pendaftaran=${state.registrationId}`);
      await expect(page.getByRole("img", { name: /Kode QR tiket/ }).first()).toBeVisible({
        timeout: 5_000,
      });
    }).toPass({ timeout: 120_000, intervals: [2_000, 3_000, 5_000] });
    const qr = page.getByRole("img", { name: `Kode QR tiket ${state.event.title}` });
    await expect(qr).toBeVisible();
    const codeText = await page
      .getByText("Kode tiket", { exact: true })
      .first()
      .locator("xpath=following-sibling::p[1]")
      .innerText();
    state.ticketShortCode = codeText.replace(/[^0-9A-Za-z]/g, "").toUpperCase();
    expect(state.ticketShortCode).toMatch(/^[0-9A-Z]{8}$/);
    await qr.scrollIntoViewIfNeeded();
    await shot(page, "tiket-qr");
  });

  await test.step("a11y halaman tiket", async () => {
    await expectNoSeriousViolations(page, "tiket");
  });

  await test.step("tiket siap pindai (pass tersinkron ke Absensi)", async () => {
    await waitTicketReady(state.api, state.pesertaToken, state.registrationId);
  });
});

test("panitia: KPI, peserta, 360, gerbang, scan VALID lalu DUPLIKAT, tutup event, sertifikat", {
  tag: "@panitia",
}, async ({ page, browser }) => {
  test.setTimeout(300_000);
  expect(state.ticketShortCode, "butuh tiket dari tes peserta").toBeTruthy();
  const extraContexts: BrowserContext[] = [];
  const base = `/panel/${state.org.id}`;
  const eventBase = `${base}/events/${state.event.id}`;

  try {
    await test.step("login panitia + dashboard KPI", async () => {
      await loginUI(page, accounts.panitia, base);
      await expect(page).toHaveURL(new RegExp(`${base}/?$`));
      await waitH1(page);
      await expect(page.getByText("Pendaftar", { exact: true }).first()).toBeVisible();
      await expect(page.getByText("Lunas", { exact: true }).first()).toBeVisible();
      await expect(page.getByText(/Hadir/).first()).toBeVisible();
      await shot(page, "panel-dashboard");
    });

    await test.step("daftar peserta event lalu view 360", async () => {
      await page.goto(`${eventBase}/peserta`);
      const row = page.getByRole("row").filter({ hasText: accounts.pesertaName }).first();
      await expect(row).toBeVisible({ timeout: 20_000 });
      await row.getByRole("link", { name: "Lihat 360" }).click();
      await expect(page).toHaveURL(new RegExp(`${base}/peserta/[0-9a-f-]{36}`));
      await waitH1(page);
      await expect(page.getByText(state.event.title).first()).toBeVisible();
      await expect(page.getByText("Pembukaan halaman ini dicatat di audit.")).toBeVisible();
      await shot(page, "view-360");
    });

    const addDevice = async (label: string) => {
      await page.goto(`${eventBase}/gerbang`);
      await expect(
        page.getByRole("heading", { name: "Gerbang & perangkat" }).first(),
      ).toBeVisible();
      await page.getByRole("button", { name: "Tambah perangkat" }).first().click();
      const dialog = page.getByRole("dialog");
      await dialog.getByLabel("Label perangkat").fill(label);
      await dialog.getByRole("button", { name: "Tambah perangkat" }).click();
      const code = dialog.getByTestId("enroll-code");
      await expect(code).toBeVisible({ timeout: 20_000 });
      const value = (await code.innerText()).trim();
      expect(value.replace(/[^0-9A-Za-z]/g, "")).toHaveLength(8);
      await page.keyboard.press("Escape");
      return value;
    };

    const enrollScanner = async (enrollCode: string) => {
      const ctx = await newProjectContext(browser);
      extraContexts.push(ctx);
      const scanner = await ctx.newPage();
      await scanner.goto("/absensi/pasang");
      await expect(scanner.locator("#enroll-form")).toBeVisible({ timeout: 20_000 });
      await scanner.locator("#enroll-code").fill(enrollCode);
      await scanner.locator("#btn-enroll-code").click();
      await expect(scanner.locator("#home-actions")).toBeVisible({ timeout: 20_000 });
      return scanner;
    };

    const manualScan = async (scanner: import("@playwright/test").Page) => {
      await scanner.locator("#btn-home-manual").click();
      await expect(scanner.locator("#manual")).toBeVisible();
      await scanner.locator("#manual-code").fill(state.ticketShortCode);
      await scanner.locator("#btn-manual-submit").click();
    };

    await test.step("gerbang 1: buat perangkat, pasang di konteks kedua, scan VALID", async () => {
      const enrollCode = await addDevice("Gerbang E2E UI 1");
      const scanner = await enrollScanner(enrollCode);
      await manualScan(scanner);
      // VALID tertutup sendiri setelah 1,5 dtk: tunggu dengan polling rAF lalu ambil gambar segera.
      const valid = scanner.locator('#result[data-tone="valid"]:not([hidden])');
      await valid.waitFor({ state: "visible", timeout: 20_000 });
      await shot(scanner, "scanner-valid");
      await expect(scanner.locator("#result-title")).toHaveText(/valid/i);
    });

    await test.step("gerbang 2: kode yang sama menjadi DUPLIKAT", async () => {
      const enrollCode = await addDevice("Gerbang E2E UI 2");
      const scanner = await enrollScanner(enrollCode);
      await manualScan(scanner);
      const used = scanner.locator('#result[data-tone="used"]:not([hidden])');
      await expect(used).toBeVisible({ timeout: 20_000 });
      await expect(scanner.locator("#result-title")).toHaveText(/sudah dipakai/i);
    });

    await test.step("tutup event", async () => {
      await page.goto(eventBase);
      await page.getByRole("button", { name: "Tutup event" }).first().click();
      const dialog = page.getByRole("dialog");
      await expect(dialog.getByText(/peserta hadir akan menerima sertifikat/)).toBeVisible({
        timeout: 20_000,
      });
      // Event klon belum berakhir: tutup lebih awal wajib dikonfirmasi (BL-28/close confirm_early).
      const early = dialog.getByRole("checkbox", { name: /Saya mengerti perangkat gerbang/ });
      if (await early.count()) await early.check();
      await dialog.getByRole("button", { name: "Tutup event" }).click();
      await expect(page.getByText(/Event ditutup/).first()).toBeVisible({ timeout: 20_000 });
    });

    let verifyCode = "";
    await test.step("sertifikat terbit", async () => {
      verifyCode = await waitCertificate(state.api, state.pesertaToken, state.event.id);
      await expect(async () => {
        await page.goto(eventBase);
        await expect(page.getByText(/sertifikat sudah terbit/).first()).toBeVisible({
          timeout: 5_000,
        });
      }).toPass({ timeout: 60_000, intervals: [2_000, 3_000] });
    });

    await test.step("verifikasi publik /verify/<kode>", async () => {
      await page.goto(`/verify/${verifyCode}`);
      await waitH1(page, "Verifikasi sertifikat");
      await expect(page.getByText("Sertifikat valid")).toBeVisible();
      await expect(page.getByText(state.event.title).first()).toBeVisible();
    });
  } finally {
    for (const ctx of extraContexts) await ctx.close();
  }
});
