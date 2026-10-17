import { fireEvent, screen, waitFor, within } from "@testing-library/react";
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
    // Banner sandbox muncul setelah GET /payments/mode melaporkan sandbox (BL-06, fase 2b).
    expect(
      await screen.findByRole("note", { name: "Pemberitahuan prototipe" }),
    ).toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: "Event terdekat" })).toBeInTheDocument();
    expect(screen.getAllByText("Data contoh").length).toBeGreaterThan(0);
    expect(document.title).toBe("EventBEMHIM");
    expect(screen.getByRole("link", { name: "Privasi" })).toHaveAttribute("href", "/privasi");
  });

  it("beranda arah B: CTA hero, alur 5 langkah, grid terdekat, dan baris Sudah selesai", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/");
    expect(await screen.findByRole("link", { name: "Lihat event" })).toHaveAttribute(
      "href",
      "/events",
    );
    expect(screen.getByRole("link", { name: /Lanjutkan dengan Google/ })).toHaveAttribute(
      "href",
      "/api/v1/auth/google/login?return_to=%2Fapp",
    );
    const flow = screen.getByRole("region", { name: "Cara ikut event" });
    expect(within(flow).getAllByRole("listitem")).toHaveLength(5);
    const nearest = screen.getByRole("region", { name: "Event terdekat" });
    expect(
      await within(nearest).findByRole("link", { name: "Daftar Seminar Integrasi Sistem Kampus" }),
    ).toHaveAttribute("href", "/events/demo-seminar-integrasi-sistem");
    const past = await screen.findByRole("region", { name: "Sudah selesai" });
    expect(within(past).getByRole("heading", { name: "Bakti Sosial Ramadan" })).toBeInTheDocument();
    expect(within(past).getByText("Sertifikat terbit")).toBeInTheDocument();
    expect(
      within(past).getByRole("link", { name: "Lihat detail Bakti Sosial Ramadan" }),
    ).toHaveAttribute("href", "/events/demo-bakti-sosial");
  });

  it("beranda untuk peserta yang sudah masuk: CTA sekunder ke Tiket saya, tanpa Google", async () => {
    resetMockDb({ loggedIn: true });
    authStore.reset({
      status: "authenticated",
      token: db.token,
      user: db.me,
      expiresAt: Date.now() + 900_000,
    });
    renderApp("/");
    await screen.findByRole("heading", { level: 1, name: "Event BEM dan HIMA UNIPI" });
    const tickets = screen.getAllByRole("link", { name: "Tiket saya" });
    expect(tickets.length).toBeGreaterThanOrEqual(2);
    for (const link of tickets) expect(link).toHaveAttribute("href", "/app");
    expect(screen.queryByRole("link", { name: /Lanjutkan dengan Google/ })).toBeNull();
  });

  it("daftar event: chip Gratis menyaring dan ditandai aria-pressed", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/events");
    expect(await screen.findByText("4 event")).toBeInTheDocument();
    const all = screen.getByRole("button", { name: "Semua" });
    const free = screen.getByRole("button", { name: "Gratis" });
    expect(all).toHaveAttribute("aria-pressed", "true");
    fireEvent.click(free);
    expect(await screen.findByText("1 event")).toBeInTheDocument();
    expect(free).toHaveAttribute("aria-pressed", "true");
    expect(all).toHaveAttribute("aria-pressed", "false");
    expect(
      screen.getByRole("heading", { name: "Workshop Desain Antarmuka untuk Pemula" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Seminar Integrasi Sistem Kampus" })).toBeNull();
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
    expect(screen.getByRole("link", { name: "Semua event" })).toHaveAttribute("href", "/events");
    for (const term of ["Waktu", "Tempat", "Penyelenggara", "Harga"]) {
      expect(screen.getByText(term).tagName).toBe("DT");
    }
    expect(screen.getAllByText("Rp25.000").length).toBeGreaterThan(0);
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
    expect(screen.getByText("DEMOVERIFY0000000000000001")).toHaveClass("font-mono");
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

  it("kartu auth: judul di kepala teal, tautan sekunder di potongan bawah", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/login");
    expect(await screen.findByRole("heading", { level: 1, name: "Masuk" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Lupa kata sandi?" })).toHaveAttribute(
      "href",
      "/lupa-password",
    );
    expect(screen.getByRole("link", { name: "Belum punya akun? Buat akun" })).toHaveAttribute(
      "href",
      "/register",
    );
    expect(screen.getByRole("link", { name: "Baca Pemberitahuan Privasi" })).toHaveAttribute(
      "href",
      "/privasi",
    );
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
