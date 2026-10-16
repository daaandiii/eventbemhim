import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { authStore } from "@/auth/store";
import { adminDb } from "@/mocks/admin";
import { makeMe } from "@/mocks/data";
import { sourceLabel, verifySummary } from "@/pages/admin/Audit";
import { flowView, healthLabel } from "@/pages/admin/Integrasi";
import { validateOrg } from "@/pages/admin/Orgs";
import { renderApp } from "@/test/render";

function loginAsAdmin() {
  authStore.reset({
    status: "authenticated",
    token: "token-admin",
    user: {
      ...makeMe(),
      email: "admin.contoh@example.com",
      role: "admin",
      is_admin: true,
    },
    expiresAt: Date.now() + 15 * 60_000,
  });
}

describe("area admin", () => {
  it("tamu dialihkan ke /login dengan next", async () => {
    authStore.reset({ status: "anonymous" });
    const { router } = renderApp("/admin/integrasi");
    await waitFor(() => expect(router.state.location.pathname).toBe("/login"));
    expect(router.state.location.search).toContain(encodeURIComponent("/admin/integrasi"));
  });

  it("peserta biasa melihat halaman khusus admin", async () => {
    authStore.reset({
      status: "authenticated",
      token: "t",
      user: makeMe(),
      expiresAt: Date.now() + 60_000,
    });
    renderApp("/admin/pengguna");
    expect(await screen.findByRole("heading", { level: 1, name: "Khusus admin" })).toBeVisible();
  });

  it("/admin mengarah ke Integrasi: health degraded, mode email, alur macet", async () => {
    loginAsAdmin();
    const { router } = renderApp("/admin");
    expect(await screen.findByRole("heading", { level: 1, name: "Integrasi" })).toBeVisible();
    expect(router.state.location.pathname).toBe("/admin/integrasi");
    expect(await screen.findByText("Ada sistem yang terganggu")).toBeVisible();
    expect(screen.getByText("Sistem absensi mitra")).toBeVisible();
    expect(screen.getAllByText("Terganggu").length).toBeGreaterThan(0);
    expect(screen.getByText("Nonaktif")).toBeVisible();
    expect(screen.getAllByText(/Log saja, email tidak dikirim/).length).toBeGreaterThan(0);
    expect(await screen.findByText("2 tertahan")).toBeVisible();
    expect(screen.getByText("Tidak bisa dihitung")).toBeVisible();
    expect(document.title).toBe("Integrasi | EventBEMHIM");
  });

  it("intip DLQ bermasking lalu kirim ulang dengan konfirmasi", { timeout: 20_000 }, async () => {
    loginAsAdmin();
    renderApp("/admin/integrasi");
    await screen.findAllByText("eventbem.absensi-sync.dlq", {}, { timeout: 4000 });
    const peekButtons = screen.getAllByRole("button", {
      name: "Lihat pesan eventbem.absensi-sync.dlq",
      hidden: true,
    });
    fireEvent.click(peekButtons[0] as HTMLElement);
    const dialog = await screen.findByRole("dialog", { name: "Pesan gagal di absensi-sync" });
    expect(await within(dialog).findByText("ticket.issued")).toBeVisible();
    expect(within(dialog).getByText(/pe\*\*\*@example\.com/)).toBeInTheDocument();
    fireEvent.click(within(dialog).getByRole("button", { name: "Kirim ulang" }));
    const confirm = await screen.findByRole("dialog", { name: "Kirim ulang pesan ini?" });
    fireEvent.click(within(confirm).getByRole("button", { name: "Kirim ulang" }));
    await waitFor(() => expect(adminDb.requeued).toEqual(["msg-0001"]));
    expect(await screen.findByText("1 pesan dikirim ulang.")).toBeVisible();
  });

  it("menu ringkas header (HP) memuat Admin dan Keluar untuk admin", async () => {
    loginAsAdmin();
    renderApp("/admin/pengguna");
    const summary = await screen.findByLabelText("Menu lainnya");
    const menu = summary.closest("details") as HTMLElement;
    expect(within(menu).getByRole("link", { name: "Admin", hidden: true })).toHaveAttribute(
      "href",
      "/admin",
    );
    expect(within(menu).getByRole("button", { name: "Keluar", hidden: true })).toBeInTheDocument();
  });

  it("pengguna: daftar dan filter peran", async () => {
    loginAsAdmin();
    renderApp("/admin/pengguna");
    expect(await screen.findByRole("heading", { level: 1, name: "Pengguna" })).toBeVisible();
    expect((await screen.findAllByText("Rani Peserta Contoh")).length).toBeGreaterThan(0);
    fireEvent.change(screen.getByRole("combobox", { name: "Peran" }), {
      target: { value: "admin" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Terapkan filter" }));
    await waitFor(() => expect(screen.queryAllByText("Rani Peserta Contoh")).toHaveLength(0));
    expect(screen.getAllByText("Admin Contoh").length).toBeGreaterThan(0);
  });

  it("penyelenggara: tambah panitia lewat email lalu keluarkan", { timeout: 20_000 }, async () => {
    loginAsAdmin();
    renderApp("/admin/penyelenggara");
    await screen.findAllByText("bem-unipi", {}, { timeout: 4000 });
    const manage = screen.getAllByRole("link", { name: "Kelola panitia BEM UNIPI", hidden: true });
    fireEvent.click(manage[0] as HTMLElement);
    expect(
      await screen.findByRole("heading", { level: 1, name: "Panitia BEM UNIPI" }),
    ).toBeVisible();
    fireEvent.change(screen.getByLabelText("Email pengguna"), {
      target: { value: "tidak.ada@example.com" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Tambah panitia" }));
    expect(
      await screen.findByText(
        "Pengguna dengan email itu belum terdaftar atau belum memverifikasi email.",
      ),
    ).toBeVisible();
    fireEvent.change(screen.getByLabelText("Email pengguna"), {
      target: { value: "peserta.contoh@example.com" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Tambah panitia" }));
    expect((await screen.findAllByText("Rani Peserta Contoh")).length).toBeGreaterThan(0);
    const removeButtons = screen.getAllByRole("button", {
      name: "Keluarkan Rani Peserta Contoh",
      hidden: true,
    });
    fireEvent.click(removeButtons[0] as HTMLElement);
    const confirm = await screen.findByRole("alertdialog", {
      name: "Keluarkan Rani Peserta Contoh dari panitia?",
    });
    fireEvent.click(within(confirm).getByRole("button", { name: "Keluarkan" }));
    await waitFor(() =>
      expect(adminDb.members.some((m) => m.email === "peserta.contoh@example.com")).toBe(false),
    );
  });

  it("audit: verifikasi rantai dan penjelajah", async () => {
    loginAsAdmin();
    renderApp("/admin/audit");
    expect(await screen.findByRole("heading", { level: 1, name: "Audit" })).toBeVisible();
    expect((await screen.findAllByText("admin.dlq.requeued")).length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole("button", { name: "Verifikasi rantai audit" }));
    expect(await screen.findByText("Rantai audit utuh. 42 entri diperiksa.")).toBeVisible();
    expect(screen.getByText("Titik periksa #40 cocok.")).toBeVisible();
  });
});

describe("fungsi murni admin", () => {
  it("label kesehatan dan alur", () => {
    expect(healthLabel("ok")).toBe("Sehat");
    expect(healthLabel("down")).toBe("Mati");
    expect(flowView(0).label).toBe("Lancar");
    expect(flowView(3).tone).toBe("warning");
    expect(flowView(-1).label).toBe("Tidak bisa dihitung");
  });

  it("label sumber audit dari nilai source_system nyata", () => {
    expect(sourceLabel("panel")).toBe("Panel panitia");
    expect(sourceLabel("worker:ticketing")).toBe("Worker ticketing");
    expect(sourceLabel("worker:lain")).toBe("Worker lain");
    expect(sourceLabel("google-oidc")).toBe("Google");
  });

  it("validasi org mengikuti aturan backend", () => {
    expect(validateOrg({ name: "HIMA SI", slug: "hima-si", short_code: "HIMASI" })).toEqual({});
    const errors = validateOrg({ name: " ", slug: "Hima SI", short_code: "x" });
    expect(Object.keys(errors).sort()).toEqual(["name", "short_code", "slug"]);
  });

  it("ringkasan verifikasi putus menyebut entri pertama yang rusak", () => {
    expect(
      verifySummary({
        valid: false,
        valid_until_seq: 9,
        first_broken_seq: 10,
        head: { seq: 20, last_mac: "x" },
        checkpoint_ok: false,
        checkpoint_seq: 0,
        checked_at: new Date().toISOString(),
      }),
    ).toBe("Rantai audit putus di entri #10.");
  });
});
