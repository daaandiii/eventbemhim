import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { HttpResponse, http } from "msw/http";
import { describe, expect, it } from "vitest";
import type { Journey } from "@/api/types";
import { authStore } from "@/auth/store";
import { t } from "@/copy/id";
import { makePayment } from "@/mocks/data";
import { db, resetMockDb } from "@/mocks/handlers";
import { server } from "@/mocks/server";
import { journeyNote } from "@/pages/app/JourneyCard";
import { initials } from "@/pages/app/Profil";
import { renderApp } from "@/test/render";

const AWAITING_ID = "40000000-0000-4000-8000-000000000001";
const ISSUED_ID = "40000000-0000-4000-8000-000000000002";

function login() {
  resetMockDb({ loggedIn: true });
  authStore.reset({
    status: "authenticated",
    token: db.token,
    user: db.me,
    expiresAt: Date.now() + 900_000,
  });
}

function journey(code: Journey["code"]): Journey {
  return { code, flags: [], reason: null, next_action: { kind: "none", deadline_at: null } };
}

/** Pendaftaran menunggu bayar tanpa kode aktif, sehingga pemilih kanal tampil. */
function withoutPayment() {
  const reg = db.registrations.find((r) => r.id === AWAITING_ID);
  if (reg) reg.payment = null;
}

/** Section pemilih kanal (selector yang sama dengan e2e). */
function findPicker(): Promise<HTMLElement> {
  return waitFor(
    () => {
      const el = document.querySelector<HTMLElement>('section[aria-labelledby="pilih-metode"]');
      expect(el).not.toBeNull();
      return el as HTMLElement;
    },
    { timeout: 3000 },
  );
}

const legends = (picker: HTMLElement) =>
  within(picker)
    .getAllByRole("group")
    .map((g) => g.querySelector("legend")?.textContent);

describe("area peserta arah B", () => {
  it("journeyNote: langkah berikutnya, tuntas, atau berhenti", () => {
    expect(journeyNote({ journey: journey("awaiting_payment"), amount_idr: 25000 })).toBe(
      "Berikutnya: Bayar",
    );
    expect(journeyNote({ journey: journey("ticket_issued"), amount_idr: 0 })).toBe(
      "Berikutnya: Hadir",
    );
    expect(journeyNote({ journey: journey("certificate_issued"), amount_idr: 0 })).toBe(
      "Semua langkah selesai",
    );
    expect(journeyNote({ journey: journey("expired"), amount_idr: 25000 })).toBeNull();
  });

  it("initials: dua huruf pertama nama, kosong bila nama kosong", () => {
    expect(initials("Rani Peserta Contoh")).toBe("RP");
    expect(initials("  rani ")).toBe("R");
    expect(initials("")).toBe("");
  });

  it("navigasi peserta (tab dan bilah bawah) menandai halaman aktif", async () => {
    login();
    renderApp("/app/sertifikat");
    await screen.findByRole("heading", { level: 1, name: "Sertifikat saya" }, { timeout: 3000 });
    const navs = screen.getAllByRole("navigation", { name: "Navigasi peserta" });
    expect(navs).toHaveLength(2);
    for (const nav of navs) {
      expect(within(nav).getByRole("link", { name: "Sertifikat" })).toHaveAttribute(
        "aria-current",
        "page",
      );
      expect(within(nav).getByRole("link", { name: "Pendaftaran" })).not.toHaveAttribute(
        "aria-current",
      );
    }
  });

  it("ringkasan: kartu langkah berikutnya berisi perjalanan, lalu potongan tiket per pendaftaran", async () => {
    login();
    renderApp("/app");
    const next = await screen.findByRole(
      "heading",
      { name: "Langkah berikutnya" },
      { timeout: 3000 },
    );
    const section = next.closest("section") as HTMLElement;
    expect(within(section).getByText("Seminar Integrasi Sistem Kampus")).toBeInTheDocument();
    expect(within(section).getByText("Perjalanan Anda")).toBeInTheDocument();
    expect(within(section).getByText("Berikutnya: Bayar")).toBeInTheDocument();
    expect(within(section).getByRole("list", { name: "Tahapan pendaftaran" })).toBeInTheDocument();
    expect(within(section).getByRole("link", { name: "Lanjutkan pembayaran" })).toHaveAttribute(
      "href",
      `/app/pendaftaran/${AWAITING_ID}`,
    );

    const list = screen.getByRole("heading", { name: "Semua pendaftaran" }).closest("section");
    const links = within(list as HTMLElement).getAllByRole("link");
    expect(links).toHaveLength(3);
    expect(links[0]).toHaveAttribute("href", `/app/pendaftaran/${AWAITING_ID}`);
    expect(within(links[0] as HTMLElement).getByText("Menunggu pembayaran")).toBeInTheDocument();
  });

  it("tiket terfokus: kartu QR dengan penyelenggara, kartu perjalanan, tautan semua tiket", async () => {
    login();
    renderApp(`/app/tiket?pendaftaran=${ISSUED_ID}`);
    expect(
      await screen.findByRole(
        "img",
        { name: "Kode QR tiket Workshop Desain Antarmuka untuk Pemula" },
        { timeout: 3000 },
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("7KQ2 9MXA")).toBeInTheDocument();
    expect(screen.getByText("Tiket siap dipindai")).toBeInTheDocument();
    expect(screen.getByText("HIMA Sistem Informasi (contoh)")).toBeInTheDocument();
    expect(
      screen.getByRole("heading", {
        level: 3,
        name: "Perjalanan Anda, Workshop Desain Antarmuka untuk Pemula",
      }),
    ).toBeInTheDocument();
    expect(screen.getByText("Berikutnya: Hadir")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Lihat semua tiket" })).toHaveAttribute(
      "href",
      "/app/tiket",
    );
  });

  it("semua tiket: tiket yang sudah dipakai menampilkan jam hadir tanpa QR", async () => {
    login();
    renderApp("/app/tiket");
    expect(
      await screen.findByText(/^Sudah hadir pukul/, undefined, { timeout: 3000 }),
    ).toBeInTheDocument();
    expect(screen.getByText("Semua langkah selesai")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Lihat semua tiket" })).toBeNull();
    await waitFor(() =>
      expect(screen.getAllByRole("img", { name: /^Kode QR tiket/ })).toHaveLength(1),
    );
  });

  it("checkout: kanal urut QRIS, Virtual Account, E-wallet, Gerai ritel; Total bayar muncul setelah memilih", async () => {
    login();
    withoutPayment();
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    const picker = await findPicker();
    expect(legends(picker)).toEqual(["QRIS", "Virtual Account", "E-wallet", "Gerai ritel"]);
    const retail = within(picker).getAllByRole("group").at(-1) as HTMLElement;
    expect(within(retail).getByRole("radio", { name: /Alfamart/ })).toHaveAttribute(
      "value",
      "ALFAMART",
    );
    expect(within(picker).queryByText("Total bayar", { exact: true })).toBeNull();
    expect(within(picker).getByRole("button", { name: "Lanjutkan" })).toBeDisabled();

    fireEvent.click(within(picker).getByRole("radio", { name: /BRI Virtual Account/ }));
    expect(within(picker).getByText("Total bayar", { exact: true })).toBeInTheDocument();
    expect(within(picker).getByText("Rp29.250")).toBeInTheDocument();
    expect(within(picker).getByRole("button", { name: "Lanjutkan" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Batalkan pendaftaran" })).toBeInTheDocument();
  });

  it("pembayaran aktif: tautan kembali, total, cara membayar, pembatalan diblok", async () => {
    login();
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    expect(
      await screen.findByRole("heading", { name: "Selesaikan pembayaran" }, { timeout: 3000 }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Pendaftaran saya" })).toHaveAttribute("href", "/app");
    expect(screen.getByText("Rp29.250")).toBeInTheDocument();
    expect(screen.getByText("Nomor Virtual Account")).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 3, name: "Cara membayar" })).toBeInTheDocument();
    expect(
      screen.getByText(/tidak bisa dibatalkan selama ada kode pembayaran aktif/),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Batalkan pendaftaran" })).toBeNull();
  });

  it("checkout gerai ritel: biaya seperti kanal lain, catatan kasir, lalu kode pembayaran", async () => {
    login();
    withoutPayment();
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    const picker = await findPicker();
    const retail = within(picker).getAllByRole("group").at(-1) as HTMLElement;
    const alfamart = within(retail).getByRole("radio", { name: /Alfamart/ });
    expect(alfamart.closest("label")).toHaveTextContent("+Rp3.000");
    expect(within(picker).queryByText(t("pay.retail.cashierFee"))).toBeNull();

    fireEvent.click(alfamart);
    expect(within(picker).getByText("Biaya layanan")).toBeInTheDocument();
    expect(within(picker).getByText("Rp3.000")).toBeInTheDocument();
    expect(within(picker).getByText("Total bayar", { exact: true })).toBeInTheDocument();
    expect(within(picker).getByText("Rp28.000")).toBeInTheDocument();
    expect(within(picker).getByText(t("pay.retail.cashierFee"))).toBeInTheDocument();
    expect(within(picker).queryByLabelText(/Nomor HP/)).toBeNull();

    // Catatan kasir hanya untuk gerai ritel.
    fireEvent.click(within(picker).getByRole("radio", { name: /BRI Virtual Account/ }));
    expect(within(picker).queryByText(t("pay.retail.cashierFee"))).toBeNull();
    fireEvent.click(within(picker).getByRole("radio", { name: /Alfamart/ }));

    // Persetujuan S&K tanpa refund wajib dicentang sebelum kode bayar dibuat (fase 2b).
    fireEvent.click(within(picker).getByRole("checkbox", { name: /Syarat dan Ketentuan/ }));
    fireEvent.click(within(picker).getByRole("button", { name: "Lanjutkan" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Buat kode pembayaran" }));
    const heading = await screen.findByRole(
      "heading",
      { name: "Selesaikan pembayaran" },
      { timeout: 3000 },
    );
    const card = heading.closest("section") as HTMLElement;
    expect(within(card).getByText("Kode pembayaran")).toBeInTheDocument();
    expect(within(card).queryByText("Nomor Virtual Account")).toBeNull();
    expect(within(card).getByText("8808 1234 5678 9012")).toHaveClass("font-mono");
    expect(within(card).getByRole("button", { name: "Salin kode" })).toBeInTheDocument();
    expect(within(card).getByText("Rp28.000")).toBeInTheDocument();
    sessionStorage.clear();
  });

  it("checkout: group_key backend baru dipakai, grup tak dikenal tampil di Lainnya", async () => {
    login();
    withoutPayment();
    const base = {
      type: "direct",
      fee_flat_idr: 3500,
      fee_percent: 0,
      fee_customer_idr: 3500,
      minimum_amount_idr: 10000,
      maximum_amount_idr: null,
      icon_url: null,
      expiry_minutes: 60,
      requires_phone: false,
    };
    server.use(
      http.get("*/api/v1/payments/channels", () =>
        HttpResponse.json({
          payment_mode: "sandbox",
          items: [
            {
              ...base,
              code: "CONTOH_LAIN",
              name: "Kanal contoh",
              group: "Baru",
              group_key: "other",
            },
            {
              ...base,
              code: "GERAI_CONTOH",
              name: "Gerai contoh",
              group: "Toko",
              group_key: "retail",
            },
            { ...base, code: "QRIS2", name: "QRIS", group: "E-Wallet", group_key: "qris" },
            { ...base, code: "BRIVA", name: "BRI VA", group: "Virtual Account", group_key: "va" },
          ],
        }),
      ),
    );
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    const picker = await findPicker();
    expect(legends(picker)).toEqual(["QRIS", "Virtual Account", "Gerai ritel", "Lainnya"]);
    const [, , retail, other] = within(picker).getAllByRole("group") as HTMLElement[];
    expect(
      within(retail as HTMLElement).getByRole("radio", { name: /Gerai contoh/ }),
    ).toBeVisible();
    expect(within(other as HTMLElement).getByRole("radio", { name: /Kanal contoh/ })).toBeVisible();
    expect(within(picker).getByRole("radio", { name: /BRI VA/ })).toHaveAttribute("value", "BRIVA");
  });

  it("pembayaran gerai ritel: kode bayar mono dengan tombol salin, langkah Tripay terisi", async () => {
    login();
    const reg = db.registrations.find((r) => r.id === AWAITING_ID);
    if (!reg) throw new Error("data contoh pendaftaran tidak ada");
    reg.payment = makePayment(reg.id, {
      method: "INDOMARET",
      method_name: "Indomaret",
      fee_customer_idr: 3500,
      total_idr: 28500,
      pay_code: "TP1234567890ABCD",
      instructions: [
        {
          title: "Pembayaran di <b>Indomaret</b>",
          steps: [
            "Datang ke gerai Indomaret terdekat.",
            "Sampaikan ke kasir ingin membayar <b>Tripay</b>.",
            "Berikan kode bayar (<b>{{pay_code}}</b>) ke kasir.",
            "Simpan struk sebagai bukti pembayaran.",
          ],
        },
      ],
    });
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    const heading = await screen.findByRole(
      "heading",
      { name: "Selesaikan pembayaran" },
      { timeout: 3000 },
    );
    const card = heading.closest("section") as HTMLElement;
    expect(within(card).getByText("Rp28.500")).toBeInTheDocument();
    expect(within(card).getByText("Indomaret")).toBeInTheDocument();
    expect(within(card).getByText("Kode pembayaran")).toBeInTheDocument();
    expect(within(card).queryByText("Nomor Virtual Account")).toBeNull();
    expect(within(card).getByText("TP12 3456 7890 ABCD")).toHaveClass("font-mono");
    expect(within(card).getByRole("button", { name: "Salin kode" })).toBeInTheDocument();
    expect(within(card).getByText("Pembayaran di Indomaret")).toBeInTheDocument();
    expect(
      within(card)
        .getAllByRole("listitem")
        .map((li) => li.textContent),
    ).toEqual([
      "Datang ke gerai Indomaret terdekat.",
      "Sampaikan ke kasir ingin membayar Tripay.",
      "Berikan kode bayar (TP1234567890ABCD) ke kasir.",
      "Simpan struk sebagai bukti pembayaran.",
    ]);
  });

  it("sertifikat: badge terbit, nomor, spesimen, unduh dan salin tautan", async () => {
    login();
    renderApp("/app/sertifikat");
    expect(
      await screen.findByRole(
        "heading",
        { level: 2, name: "Bakti Sosial Ramadan" },
        { timeout: 3000 },
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("Terbit")).toBeInTheDocument();
    expect(screen.getByText("001/SERT/BEM/X/2026")).toBeInTheDocument();
    expect(screen.getByText(/^Spesimen/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Unduh sertifikat" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Salin tautan verifikasi" })).toBeInTheDocument();
  });

  it("aktivitas: linimasa berurutan dengan waktu relatif", async () => {
    login();
    renderApp("/app/aktivitas");
    const first = await screen.findByText(
      "Anda mendaftar ke Seminar Integrasi Sistem Kampus",
      undefined,
      { timeout: 3000 },
    );
    const list = first.closest("ol") as HTMLElement;
    expect(within(list).getAllByRole("listitem")).toHaveLength(4);
    expect(list.querySelectorAll("time")).toHaveLength(4);
  });

  it("profil: identitas di pita, kartu bagian, aksi hapus akun", async () => {
    login();
    renderApp("/app/profil");
    expect(
      await screen.findByRole("heading", { level: 2, name: "Data diri" }, { timeout: 3000 }),
    ).toBeInTheDocument();
    expect(screen.getByText("Rani Peserta Contoh")).toBeInTheDocument();
    expect(screen.getByText("peserta.contoh@example.com")).toBeInTheDocument();
    for (const name of ["Akun Google", "Persetujuan", "Hak atas data"]) {
      expect(screen.getByRole("heading", { level: 2, name })).toBeInTheDocument();
    }
    expect(screen.getByRole("button", { name: "Hapus akun dan data" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Keluar dari semua perangkat" })).toBeInTheDocument();
  });
});
