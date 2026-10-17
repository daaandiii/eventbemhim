import { expect, test } from "@playwright/test";
import { apiContext, apiLogin, orgIdFor } from "./support/api";
import { expectNoSeriousViolations } from "./support/axe";
import { accounts, SEED_EVENT_SLUG } from "./support/env";
import { loginUI, waitH1 } from "./support/ui";

/**
 * Pengumuman panitia (BL-59): tab Pengumuman pada event seed, pratinjau dari server (jumlah
 * penerima dan contoh email), dialog konfirmasi dibuka lalu dibatalkan. Tidak ada pengumuman
 * yang benar-benar dikirim, jadi kuota harian event seed dan email peserta tidak tersentuh.
 * Ditambah halaman publik berhenti berlangganan dengan token tidak valid (GET saja, tanpa efek).
 * Tag @panitia: hanya project desktop Chrome.
 */

test("panitia: pratinjau pengumuman tanpa mengirim", { tag: "@panitia" }, async ({ page }) => {
  const api = await apiContext();
  const token = await apiLogin(api, accounts.panitia);
  const org = await orgIdFor(api, token, accounts.orgSlug);
  const res = await api.get(`/api/v1/orgs/${org.id}/events`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  expect(res.status(), "GET events").toBe(200);
  const body = (await res.json()) as { items?: { id: string; slug: string }[] };
  const event = body.items?.find((e) => e.slug === SEED_EVENT_SLUG);
  expect(event, `event seed ${SEED_EVENT_SLUG}`).toBeTruthy();
  await api.dispose();

  const path = `/panel/${org.id}/events/${event?.id}/pengumuman`;
  await loginUI(page, accounts.panitia, path);
  await waitH1(page);
  const nav = page.getByRole("navigation", { name: "Bagian event" });
  await expect(nav.getByRole("link", { name: "Pengumuman" })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await expect(page.getByRole("heading", { name: "Kuota 24 jam terakhir" })).toBeVisible();
  await expect(page.getByText(/^Pengumuman: sisa \d+ dari \d+$/)).toBeVisible();

  await page.getByRole("radio", { name: /Peserta terkonfirmasi/ }).check();
  await page.getByLabel("Subjek", { exact: true }).fill("Uji pratinjau e2e");
  await page
    .getByLabel("Isi pengumuman", { exact: true })
    .fill("Ini hanya pratinjau dari tes otomatis.\n\nTidak ada email yang dikirim.");
  await page.getByRole("button", { name: "Pratinjau", exact: true }).click();

  const preview = page.getByRole("region", { name: "Pratinjau email" });
  await expect(preview).toBeVisible();
  await expect(preview.getByText(/\d penerima$/)).toBeVisible();
  await expect(preview.getByText(/: Uji pratinjau e2e$/)).toBeVisible();
  await expect(preview.getByText(/Halo Nama Peserta/)).toBeVisible();

  await expectNoSeriousViolations(page, "panel-pengumuman");

  // Bila kuota masih ada, buka dialog konfirmasi lalu batalkan (tanpa POST kirim).
  const send = page.getByRole("button", { name: "Kirim pengumuman" });
  if (await send.isEnabled()) {
    await send.click();
    const dialog = page.getByRole("dialog", { name: /^Kirim pengumuman ke \d[\d.]* penerima\?$/ });
    await expect(dialog).toBeVisible();
    await dialog.getByRole("button", { name: "Batal" }).click();
    await expect(dialog).toBeHidden();
  }

  // Reflow 320px tanpa gulir horizontal.
  await page.setViewportSize({ width: 320, height: 800 });
  await expect(preview).toBeVisible();
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow, "gulir horizontal di 320px").toBeLessThanOrEqual(0);
});

test("berhenti langganan: token tidak valid", { tag: "@panitia" }, async ({ page }) => {
  await page.goto(`/berhenti-langganan/${"A".repeat(44)}`);
  await waitH1(page, "Berhenti berlangganan");
  await expect(page.getByText("Tautan tidak valid")).toBeVisible();
  await expectNoSeriousViolations(page, "berhenti-langganan");
});
