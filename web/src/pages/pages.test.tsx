import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { authStore, bootstrapAuth } from "@/auth/store";
import { DEMO_PASSWORD } from "@/mocks/data";
import { db, resetMockDb } from "@/mocks/handlers";
import { renderApp } from "@/test/render";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("halaman publik", () => {
  it("beranda: h1, banner sandbox, event terdekat, judul tab", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Event BEM dan HIMA UNIPI" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("note", { name: "Pemberitahuan prototipe" })).toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: "Event terdekat" })).toBeInTheDocument();
    expect(screen.getAllByText("Data contoh").length).toBeGreaterThan(0);
    expect(document.title).toBe("EventBEMHIM");
    expect(screen.getByRole("link", { name: "Privasi" })).toHaveAttribute("href", "/privasi");
  });

  it("404 untuk alamat tak dikenal", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/tidak-ada");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Halaman tidak ditemukan" }),
    ).toBeInTheDocument();
    expect(document.title).toBe("Halaman tidak ditemukan | EventBEMHIM");
  });

  it("detail event untuk tamu: CTA Masuk untuk mendaftar", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/events/demo-seminar-integrasi-sistem");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Seminar Integrasi Sistem Kampus" }),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "Masuk untuk mendaftar" }).length).toBeGreaterThan(
      0,
    );
    expect(document.title).toBe("Seminar Integrasi Sistem Kampus | EventBEMHIM");
  });

  it("detail event kuota penuh: CTA nonaktif", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/events/demo-talkshow-karier");
    const buttons = await screen.findAllByRole("button", { name: "Kuota penuh" });
    expect(buttons[0]).toHaveAttribute("aria-disabled", "true");
  });

  it("privasi memuat daftar prosesor termasuk Cloudflare dan transfer lintas negara", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/privasi");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Pemberitahuan Privasi" }),
    ).toBeInTheDocument();
    for (const name of ["Tripay", "Google", "Cloudflare", "Sistem absensi mitra"]) {
      expect(screen.getByText(name)).toBeInTheDocument();
    }
    expect(screen.getAllByText(/Pasal 56/).length).toBeGreaterThan(0);
  });

  it("verifikasi sertifikat: valid dan tidak tersedia", async () => {
    authStore.reset({ status: "anonymous" });
    const { unmount } = renderApp("/verify/DEMOVERIFY0000000000000001");
    expect(await screen.findByText("Sertifikat valid")).toBeInTheDocument();
    expect(screen.getByText("Rani Peserta Contoh")).toBeInTheDocument();
    unmount();
    renderApp("/verify/ERASED000000000000000000000");
    expect(await screen.findByText("Sertifikat tidak tersedia")).toBeInTheDocument();
  });
});

describe("auth", () => {
  it("login dengan email lalu diarahkan ke /app berisi pendaftaran", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/login?next=/app");
    fireEvent.change(await screen.findByLabelText("Email"), {
      target: { value: "peserta.contoh@example.com" },
    });
    fireEvent.change(screen.getByLabelText("Kata sandi"), { target: { value: DEMO_PASSWORD } });
    fireEvent.click(screen.getByRole("button", { name: "Masuk" }));
    expect(
      await screen.findByRole("heading", { level: 1, name: "Pendaftaran saya" }, { timeout: 3000 }),
    ).toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: "Langkah berikutnya" })).toBeInTheDocument();
    expect(authStore.getState().status).toBe("authenticated");
  });

  it("login gagal menampilkan pesan galat", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/login");
    fireEvent.change(await screen.findByLabelText("Email"), {
      target: { value: "peserta.contoh@example.com" },
    });
    fireEvent.change(screen.getByLabelText("Kata sandi"), {
      target: { value: "salah-sekali-123" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Masuk" }));
    expect(await screen.findByText("Email atau kata sandi salah.")).toBeInTheDocument();
  });

  it("in-app browser: tombol Google nonaktif dan muncul ajakan buka di Chrome/Safari", async () => {
    vi.stubGlobal("navigator", { ...navigator, userAgent: "Mozilla/5.0 Instagram 300.0" });
    authStore.reset({ status: "anonymous" });
    renderApp("/login");
    expect(await screen.findByText("Buka di Chrome/Safari")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Lanjutkan dengan Google/ })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Salin tautan" })).toBeInTheDocument();
  });

  it("buat akun: consent wajib, tidak tercentang di awal", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/register");
    const consent = await screen.findByLabelText(/Saya menyetujui pemrosesan data pribadi/);
    expect(consent).not.toBeChecked();
    fireEvent.click(screen.getByRole("button", { name: "Buat akun" }));
    expect(await screen.findByText(/isian yang perlu diperbaiki/)).toBeInTheDocument();
    expect(
      screen.getAllByText("Centang persetujuan pemrosesan data untuk melanjutkan.").length,
    ).toBeGreaterThan(0);
  });

  it("refresh single-flight: dua pemanggil, satu permintaan jaringan", async () => {
    resetMockDb({ loggedIn: true });
    const spy = vi.spyOn(globalThis, "fetch");
    const [a, b] = await Promise.all([bootstrapAuth(), authStore.getToken() ?? bootstrapAuth()]);
    expect(a).toBeTruthy();
    expect(b).toBe(a);
    const refreshCalls = spy.mock.calls.filter(([input]) =>
      String(input instanceof Request ? input.url : input).includes("/auth/refresh"),
    );
    expect(refreshCalls).toHaveLength(1);
  });
});

describe("peserta", () => {
  it("tamu yang membuka /app dialihkan ke /login", async () => {
    authStore.reset({ status: "anonymous" });
    const { router } = renderApp("/app");
    await waitFor(() => expect(router.state.location.pathname).toBe("/login"));
    expect(router.state.location.search).toContain("next=%2Fapp");
  });

  it("halaman pendaftaran menunggu bayar menampilkan stepper, VA, dan banner sandbox checkout", async () => {
    resetMockDb({ loggedIn: true });
    authStore.reset({
      status: "authenticated",
      token: db.token,
      user: db.me,
      expiresAt: Date.now() + 900_000,
    });
    renderApp("/app/pendaftaran/40000000-0000-4000-8000-000000000001");
    expect(
      await screen.findByRole(
        "heading",
        { level: 1, name: "Seminar Integrasi Sistem Kampus" },
        { timeout: 3000 },
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("list", { name: "Tahapan pendaftaran" })).toBeInTheDocument();
    expect(screen.getByText("8808 1234 5678 9012")).toBeInTheDocument();
    expect(screen.getByText(/Mode sandbox: tidak ada uang sungguhan/)).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /Buka halaman pembayaran Tripay/ }),
    ).toBeInTheDocument();
  });

  it("tiket: QR dan kode pendek untuk tiket terbit", async () => {
    resetMockDb({ loggedIn: true });
    authStore.reset({
      status: "authenticated",
      token: db.token,
      user: db.me,
      expiresAt: Date.now() + 900_000,
    });
    renderApp("/app/tiket?pendaftaran=40000000-0000-4000-8000-000000000002");
    expect(
      await screen.findByRole(
        "img",
        { name: "Kode QR tiket Workshop Desain Antarmuka untuk Pemula" },
        { timeout: 3000 },
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("7KQ2 9MXA")).toBeInTheDocument();
  });
});
