import { expect, test } from "@playwright/test";
import { apiContext, apiLogin, orgIdFor } from "./support/api";
import { expectNoSeriousViolations } from "./support/axe";
import { accounts } from "./support/env";
import { loginUI, waitH1 } from "./support/ui";

/**
 * Peran panitia (BL-60): panitia demo adalah ketua org seed. Halaman Anggota menampilkan lencana
 * peran, daftar anggota dengan pilihan peran, dan form tambah. Tidak ada perubahan data (tanpa
 * POST/PATCH/DELETE), jadi keanggotaan seed tidak tersentuh. Tag @panitia: hanya desktop Chrome.
 */
test("panitia ketua: halaman Anggota tanpa mengubah data", { tag: "@panitia" }, async ({
  page,
}) => {
  const api = await apiContext();
  const token = await apiLogin(api, accounts.panitia);
  const org = await orgIdFor(api, token, accounts.orgSlug);
  const res = await api.get(`/api/v1/orgs/${org.id}/members`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  expect(res.status(), "GET members").toBe(200);
  const body = (await res.json()) as { items?: { email: string; role: string }[] };
  const self = body.items?.find((m) => m.email === accounts.panitia);
  expect(self?.role, "peran panitia demo").toBe("ketua");
  await api.dispose();

  await loginUI(page, accounts.panitia, `/panel/${org.id}/anggota`);
  await waitH1(page, "Anggota");
  await expect(page.getByTestId("org-role-badge")).toHaveText("Peran Anda: Ketua");
  const nav = page.getByRole("navigation", { name: "Navigasi panel panitia" });
  await expect(nav.getByRole("link", { name: "Anggota" })).toHaveAttribute("aria-current", "page");
  await expect(page.getByRole("heading", { name: "Tambah anggota" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Tugas tiap peran" })).toBeVisible();
  await expectNoSeriousViolations(page, "panel-anggota");
});
