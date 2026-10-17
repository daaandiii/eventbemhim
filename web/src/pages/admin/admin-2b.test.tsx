import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { authStore } from "@/auth/store";
import { adminDb } from "@/mocks/admin";
import { makeMe } from "@/mocks/data";
import { filenameFromDisposition } from "@/pages/admin/api";
import {
  dsrCreateBody,
  dsrDueView,
  dsrKindLabel,
  dsrNextStatuses,
  dsrStatusView,
  formatDuration,
  validateDsrCreate,
} from "@/pages/admin/dsr-model";
import { emailStatusLabel, flowView, queueLabel } from "@/pages/admin/Integrasi";
import { reconStatusView, validDays } from "@/pages/admin/Reconciliations";
import { renderApp } from "@/test/render";

const HOUR = 60 * 60 * 1000;

function loginAsAdmin() {
  authStore.reset({
    status: "authenticated",
    token: "token-admin",
    user: { ...makeMe(), email: "admin.contoh@example.com", role: "admin", is_admin: true },
    expiresAt: Date.now() + 15 * 60_000,
  });
}

describe("admin 2b: hak subjek data (DSR)", () => {
  it("daftar terbuka, lencana nav, tenggat lewat, dan filter semua status", async () => {
    loginAsAdmin();
    renderApp("/admin/hak-subjek");
    expect(await screen.findByRole("heading", { level: 1, name: "Hak subjek data" })).toBeVisible();
    expect(await screen.findByText("2 terbuka, 1 lewat tenggat")).toBeInTheDocument();
    expect(screen.getByText("2 terbuka")).toBeVisible();
    expect(screen.getByText("1 lewat tenggat")).toBeVisible();
    expect(screen.getAllByText(/^Lewat 8 jam/).length).toBeGreaterThan(0);
    expect(screen.getAllByText("Penghapusan data").length).toBeGreaterThan(0);
    expect(screen.queryByText("Akun terhapus")).toBeNull();
    fireEvent.change(screen.getByRole("combobox", { name: "Status" }), {
      target: { value: "all" },
    });
    expect((await screen.findAllByText("Akun terhapus")).length).toBeGreaterThan(0);
  });

  it("catat permintaan: subjek tak dikenal lalu berhasil dan pindah ke detail", async () => {
    loginAsAdmin();
    const { router } = renderApp("/admin/hak-subjek");
    fireEvent.click(await screen.findByRole("button", { name: "Catat permintaan" }));
    const dialog = await screen.findByRole("dialog", { name: "Catat permintaan" });
    const email = within(dialog).getByLabelText("Email subjek");
    fireEvent.change(email, { target: { value: "bukan-email" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Catat permintaan" }));
    expect(within(dialog).getByText(/Masukkan email yang valid/)).toBeVisible();
    fireEvent.change(email, { target: { value: "tidak.ada@example.com" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Catat permintaan" }));
    expect(await within(dialog).findByText(/Akun subjek tidak ditemukan/)).toBeVisible();
    fireEvent.change(email, { target: { value: "peserta.contoh@example.com" } });
    fireEvent.change(within(dialog).getByLabelText(/Jenis permintaan/), {
      target: { value: "rectification" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Catat permintaan" }));
    await waitFor(() =>
      expect(router.state.location.pathname).toMatch(/^\/admin\/hak-subjek\/50000000-/),
    );
    expect(adminDb.dsr.at(-1)?.kind).toBe("rectification");
    expect(await screen.findByText(/Permintaan dicatat. Tenggat/)).toBeVisible();
  });

  it("detail: tolak tanpa alasan ditolak klien, lalu ubah status ke Diproses", async () => {
    loginAsAdmin();
    renderApp("/admin/hak-subjek/50000000-0000-4000-8000-000000000001");
    const select = await screen.findByRole("combobox", { name: "Status" });
    fireEvent.change(select, { target: { value: "rejected" } });
    fireEvent.click(screen.getByRole("button", { name: "Simpan perubahan" }));
    expect(screen.getByText("Tulis alasan penolakan di catatan.")).toBeVisible();
    fireEvent.change(select, { target: { value: "in_progress" } });
    fireEvent.click(screen.getByRole("button", { name: "Simpan perubahan" }));
    expect(await screen.findByText("Permintaan diperbarui.")).toBeVisible();
    expect(adminDb.dsr[0]?.status).toBe("in_progress");
  });

  it("detail: ekspor memakai nama berkas dari Content-Disposition", async () => {
    loginAsAdmin();
    renderApp("/admin/hak-subjek/50000000-0000-4000-8000-000000000002");
    fireEvent.click(await screen.findByRole("button", { name: "Unduh data subjek (JSON)" }));
    expect(
      await screen.findByText("Data subjek diunduh: data-pribadi-dsr-50000000.json"),
    ).toBeVisible();
    // Jenis access: tombol hapus tidak ada, diganti penjelasan.
    expect(screen.queryByRole("button", { name: "Hapus akun subjek" })).toBeNull();
    expect(
      screen.getByText(/hanya tersedia untuk permintaan berjenis Penghapusan data/),
    ).toBeVisible();
  });

  it("detail: hapus akun subjek hanya setelah mengetik HAPUS", async () => {
    loginAsAdmin();
    renderApp("/admin/hak-subjek/50000000-0000-4000-8000-000000000001");
    fireEvent.click(await screen.findByRole("button", { name: "Hapus akun subjek" }));
    const confirm = await screen.findByRole("alertdialog", {
      name: "Hapus akun Rani Peserta Contoh secara permanen?",
    });
    const go = within(confirm).getByRole("button", { name: "Hapus permanen" });
    expect(go).toBeDisabled();
    fireEvent.change(within(confirm).getByLabelText("Ketik HAPUS"), {
      target: { value: "hapus" },
    });
    expect(go).toBeDisabled();
    fireEvent.change(within(confirm).getByLabelText("Ketik HAPUS"), {
      target: { value: "HAPUS" },
    });
    expect(go).toBeEnabled();
    fireEvent.click(go);
    await waitFor(() => expect(adminDb.erased).toEqual(["00000000-0000-4000-8000-000000000001"]));
    expect(await screen.findByText(/Akun subjek dihapus/)).toBeVisible();
    expect(await screen.findByText(/sudah selesai sehingga tidak bisa diubah lagi/)).toBeVisible();
  });

  it("permintaan final menampilkan info, tanpa form ubah status", async () => {
    loginAsAdmin();
    renderApp("/admin/hak-subjek/50000000-0000-4000-8000-000000000003");
    expect(await screen.findByText(/sudah selesai sehingga tidak bisa diubah lagi/)).toBeVisible();
    expect(screen.queryByRole("button", { name: "Simpan perubahan" })).toBeNull();
    expect(screen.getAllByText("Akun terhapus").length).toBeGreaterThan(0);
    expect(screen.getByText("admin.contoh@example.com")).toBeVisible();
  });
});

describe("admin 2b: pembayaran", () => {
  it("tinjauan semua org: tautan ke panel, filter keadaan, validasi ID event", async () => {
    loginAsAdmin();
    renderApp("/admin/tinjauan-pembayaran");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Tinjauan pembayaran" }),
    ).toBeVisible();
    expect((await screen.findAllByText("EB-BEM-0001")).length).toBeGreaterThan(0);
    const links = screen.getAllByRole("link", {
      name: "Buka tinjauan BEM UNIPI di panel",
      hidden: true,
    });
    expect(links[0]).toHaveAttribute(
      "href",
      "/panel/10000000-0000-4000-8000-000000000001/tinjauan-pembayaran",
    );
    expect(screen.getByText("1 pembayaran")).toBeVisible();
    fireEvent.change(screen.getByLabelText(/ID event/), { target: { value: "abc" } });
    fireEvent.click(screen.getByRole("button", { name: "Terapkan filter" }));
    expect(screen.getByText("ID event harus berformat UUID.")).toBeVisible();
    fireEvent.change(screen.getByLabelText(/ID event/), { target: { value: "" } });
    fireEvent.change(screen.getByRole("combobox", { name: "Keadaan" }), {
      target: { value: "resolved" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Terapkan filter" }));
    expect((await screen.findAllByText("Lunas menurut Tripay")).length).toBeGreaterThan(0);
    expect(screen.queryAllByText("EB-BEM-0001")).toHaveLength(0);
  });

  it("rekonsiliasi: laporan, validasi hari, 202, 409, dan 503", { timeout: 20_000 }, async () => {
    loginAsAdmin();
    renderApp("/admin/rekonsiliasi");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Rekonsiliasi Tripay" }),
    ).toBeVisible();
    expect(await screen.findByText("Ada selisih")).toBeVisible();
    expect(screen.getByText("Cocok", { selector: "span" })).toBeInTheDocument();
    const days = screen.getByLabelText("Rentang hari ke belakang");
    const run = screen.getByRole("button", { name: "Jalankan rekonsiliasi sekarang" });
    fireEvent.change(days, { target: { value: "20" } });
    fireEvent.click(run);
    expect(screen.getByText("1 sampai 14 hari.")).toBeVisible();
    fireEvent.change(days, { target: { value: "7" } });
    fireEvent.click(run);
    expect(
      (await screen.findAllByText(/Rekonsiliasi dimulai untuk 7 hari terakhir/)).length,
    ).toBeGreaterThan(0);
    expect(adminDb.reconRuns).toEqual([7]);
    adminDb.reconRunning = true;
    fireEvent.click(run);
    expect(await screen.findByText(/Rekonsiliasi lain sedang berjalan/)).toBeVisible();
    adminDb.reconRunning = false;
    adminDb.paymentMode = "off";
    fireEvent.click(run);
    expect(await screen.findByText(/Pembayaran online belum dikonfigurasi/)).toBeVisible();
  });
});

describe("admin 2b: integrasi dan akses", () => {
  it("cek kesehatan baru, peringatan dan rincian email, antrean notifications-auth", async () => {
    loginAsAdmin();
    renderApp("/admin/integrasi");
    expect(await screen.findByText("Pemberitahuan privasi")).toBeVisible();
    expect(screen.getByText("Mode pembayaran")).toBeVisible();
    expect(screen.getByText("Mode email")).toBeVisible();
    expect(screen.getAllByText("Tinjauan pembayaran").length).toBeGreaterThan(0);
    expect(screen.getByRole("link", { name: "Lihat tinjauan pembayaran" })).toHaveAttribute(
      "href",
      "/admin/tinjauan-pembayaran",
    );
    expect(await screen.findByText("Email ditahan allowlist")).toBeVisible();
    expect(screen.getByText("3 tertahan konfigurasi")).toBeVisible();
    expect(screen.getAllByText("Ditunda (kuota)").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Ditahan: penerima di luar allowlist").length).toBeGreaterThan(0);
    expect((await screen.findAllByText("Notifikasi akun (OTP)")).length).toBeGreaterThan(0);
  });

  it("email admin yang masuk dengan sandi diminta masuk dengan Google", async () => {
    authStore.reset({
      status: "authenticated",
      token: "t",
      user: { ...makeMe(), email: "admin.contoh@example.com", admin_requires_google: true },
      expiresAt: Date.now() + 60_000,
    });
    renderApp("/admin/hak-subjek");
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Akses admin memerlukan masuk dengan Google",
      }),
    ).toBeVisible();
    expect(screen.getByRole("button", { name: "Keluar dari sesi ini" })).toBeVisible();
  });
});

describe("admin 2b: fungsi murni", () => {
  it("durasi dan tenggat", () => {
    expect(formatDuration(30 * 60_000)).toBe("30 menit");
    expect(formatDuration(5 * HOUR + 10 * 60_000)).toBe("5 jam 10 menit");
    expect(formatDuration(51 * HOUR)).toBe("2 hari 3 jam");
    const now = new Date("2026-10-17T00:00:00Z");
    const due = (h: number) => new Date(now.getTime() + h * HOUR).toISOString();
    expect(dsrDueView({ status: "received", due_at: due(-2), overdue: true }, now)?.tone).toBe(
      "danger",
    );
    expect(dsrDueView({ status: "in_progress", due_at: due(5), overdue: false }, now)?.label).toBe(
      "Sisa 5 jam 0 menit",
    );
    expect(dsrDueView({ status: "received", due_at: due(48), overdue: false }, now)?.tone).toBe(
      "neutral",
    );
    expect(dsrDueView({ status: "completed", due_at: due(-2), overdue: false }, now)).toBeNull();
  });

  it("label dan transisi toleran nilai baru", () => {
    expect(dsrKindLabel("consent_withdrawal")).toBe("Penarikan persetujuan");
    expect(dsrKindLabel("portability")).toBe("portability");
    expect(dsrStatusView("in_progress").label).toBe("Diproses");
    expect(dsrStatusView("archived")).toMatchObject({ tone: "neutral", label: "archived" });
    expect(dsrNextStatuses("received")).toContain("in_progress");
    expect(dsrNextStatuses("in_progress")).not.toContain("received");
    expect(dsrNextStatuses("completed")).toEqual([]);
    expect(reconStatusView("partial").label).toBe("Sebagian");
    expect(reconStatusView("baru", "Label server").tone).toBe("neutral");
    expect(emailStatusLabel("deferred")).toBe("Ditunda (kuota)");
    expect(emailStatusLabel("bounced")).toBe("bounced");
    expect(flowView(2, "email_blocked_24h").tone).toBe("danger");
    expect(flowView(2, "email_deferred_1h").tone).toBe("warning");
    expect(
      queueLabel({ name: "eventbem.notifications-auth.dlq", original_queue: "notifications-auth" }),
    ).toBe("Notifikasi akun (OTP)");
    expect(queueLabel({ name: "eventbem.retry.1h" })).toBeNull();
  });

  it("validasi dan body catat permintaan (WIB ke UTC)", () => {
    const now = new Date("2026-10-17T05:00:00Z");
    const base = {
      by: "email" as const,
      email: "Nama@Contoh.ac.id",
      userId: "",
      kind: "erasure",
      receivedLocal: "",
      note: "",
    };
    expect(validateDsrCreate(base, now)).toEqual({});
    expect(validateDsrCreate({ ...base, by: "id", userId: "x" }, now)).toHaveProperty("userId");
    expect(validateDsrCreate({ ...base, receivedLocal: "2026-10-18T09:00" }, now)).toHaveProperty(
      "receivedLocal",
    );
    expect(validateDsrCreate({ ...base, receivedLocal: "2026-06-01T09:00" }, now)).toHaveProperty(
      "receivedLocal",
    );
    expect(validateDsrCreate({ ...base, note: "x".repeat(1001) }, now)).toHaveProperty("note");
    expect(dsrCreateBody({ ...base, receivedLocal: "2026-10-16T09:30", note: "  " })).toEqual({
      email: "nama@contoh.ac.id",
      kind: "erasure",
      received_at: "2026-10-16T02:30:00.000Z",
    });
    expect(
      dsrCreateBody({ ...base, by: "id", userId: " 00000000-0000-4000-8000-000000000001 " }),
    ).toEqual({ user_id: "00000000-0000-4000-8000-000000000001", kind: "erasure" });
  });

  it("nama berkas ekspor dan rentang hari rekonsiliasi", () => {
    expect(filenameFromDisposition('attachment; filename="data-pribadi-dsr-ab.json"', "x")).toBe(
      "data-pribadi-dsr-ab.json",
    );
    expect(filenameFromDisposition("attachment; filename*=UTF-8''data%20a.json", "x")).toBe(
      "data a.json",
    );
    expect(filenameFromDisposition('attachment; filename="../../etc/a.json"', "x")).toBe("a.json");
    expect(filenameFromDisposition(null, "cadangan.json")).toBe("cadangan.json");
    expect(validDays("7")).toBe(7);
    expect(validDays("0")).toBeNull();
    expect(validDays("15")).toBeNull();
    expect(validDays("3.5")).toBeNull();
  });
});
