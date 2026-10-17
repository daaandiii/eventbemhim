import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { authStore } from "@/auth/store";
import { TERMS_EFFECTIVE, TERMS_VERSION } from "@/config";
import { kebijakanRefund, syarat, type TermsItem, termsVersionLabel } from "@/copy/syarat";
import { renderApp } from "@/test/render";

const versi = "Versi 1.0, berlaku sejak Sabtu, 17 Oktober 2026.";

describe("Syarat dan Ketentuan (/syarat)", () => {
  it("judul, judul tab, versi, dan butir kunci", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/syarat");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Syarat dan Ketentuan" }),
    ).toBeInTheDocument();
    expect(document.title).toBe("Syarat dan Ketentuan | EventBEMHIM");
    expect(TERMS_VERSION).toBe("1.0");
    expect(TERMS_EFFECTIVE).toBe("2026-10-17");
    expect(screen.getByText(versi)).toBeInTheDocument();

    const tiket = screen.getByRole("region", { name: "Tiket dan kode QR" });
    expect(within(tiket).getByText(/tidak dapat dipindahtangankan/)).toBeInTheDocument();
    expect(within(tiket).getByText(/satu pindaian valid/)).toBeInTheDocument();
    const bayar = screen.getByRole("region", { name: "Pembayaran" });
    expect(within(bayar).getByText(/Tripay/)).toBeInTheDocument();
    expect(
      within(bayar).getByText(/Biaya layanan kanal pembayaran ditanggung peserta/),
    ).toBeInTheDocument();
    expect(within(bayar).getByText(/batas waktu/)).toBeInTheDocument();
    const jadwal = screen.getByRole("region", { name: "Perubahan jadwal atau lokasi" });
    expect(within(jadwal).getByText(/lewat email/)).toBeInTheDocument();
    expect(within(jadwal).getByText(/tetap berlaku/)).toBeInTheDocument();
    const sertifikat = screen.getByRole("region", { name: "Kehadiran dan sertifikat" });
    expect(within(sertifikat).getByText(/setelah penyelenggara menutup event/)).toBeInTheDocument();
  });

  it("menautkan Kebijakan Refund dan Pemberitahuan Privasi", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/syarat");
    const pembatalan = await screen.findByRole("region", { name: "Pembatalan dan refund" });
    expect(within(pembatalan).getByRole("link", { name: "Kebijakan Refund" })).toHaveAttribute(
      "href",
      "/kebijakan-refund",
    );
    const kontak = screen.getByRole("region", { name: "Kontak" });
    expect(within(kontak).getByText(/kontak yang tercantum di halaman event/)).toBeInTheDocument();
    expect(within(kontak).getByRole("link", { name: "Pemberitahuan Privasi" })).toHaveAttribute(
      "href",
      "/privasi",
    );
  });

  it("tautan ke Kebijakan Refund membuka halamannya dan fokus pindah ke h1", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/syarat");
    const pembatalan = await screen.findByRole("region", { name: "Pembatalan dan refund" });
    fireEvent.click(within(pembatalan).getByRole("link", { name: "Kebijakan Refund" }));
    const h1 = await screen.findByRole("heading", { level: 1, name: "Kebijakan Refund" });
    await waitFor(() => expect(h1).toHaveFocus());
    expect(document.title).toBe("Kebijakan Refund | EventBEMHIM");
  });
});

describe("Kebijakan Refund (/kebijakan-refund)", () => {
  it("tiket lunas tidak dapat di-refund atas permintaan peserta, tiga pengecualian, versi", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/kebijakan-refund");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Kebijakan Refund" }),
    ).toBeInTheDocument();
    expect(screen.getByText(versi)).toBeInTheDocument();

    const dibayar = screen.getByRole("region", { name: "Tiket yang sudah dibayar" });
    expect(
      within(dibayar).getByText(/tidak dapat dibatalkan atau di-refund .*atas permintaan peserta/),
    ).toBeInTheDocument();

    const pengecualian = screen.getByRole("region", {
      name: "Pengecualian yang ditangani panitia",
    });
    for (const name of [
      "Pembayaran ganda",
      "Pembayaran masuk setelah kuota penuh",
      "Event dibatalkan penyelenggara",
    ]) {
      expect(within(pengecualian).getByRole("heading", { level: 3, name })).toBeInTheDocument();
    }
    expect(within(pengecualian).getByText(/dicatat oleh sistem/)).toBeInTheDocument();
    expect(
      within(pengecualian).getByText(/menghubungi Anda lewat email atau kontak yang terdaftar/),
    ).toBeInTheDocument();
    expect(within(pengecualian).getByText(/dikembalikan di luar sistem/)).toBeInTheDocument();

    const otomatis = screen.getByRole("region", { name: "Tidak ada pengembalian otomatis" });
    expect(within(otomatis).getByText(/tidak menyediakan fitur refund/)).toBeInTheDocument();

    const belum = screen.getByRole("region", {
      name: "Membatalkan pendaftaran yang belum dibayar",
    });
    expect(within(belum).getByText(/boleh Anda batalkan sendiri/)).toBeInTheDocument();
    expect(within(belum).getByText(/kode pembayaran masih aktif/)).toBeInTheDocument();

    const pertanyaan = screen.getByRole("region", { name: "Pertanyaan" });
    expect(within(pertanyaan).getByRole("link", { name: "Syarat dan Ketentuan" })).toHaveAttribute(
      "href",
      "/syarat",
    );
  });
});

describe("salinan dokumen", () => {
  it("tanpa em-dash, titik tengah, atau emoji", () => {
    const all = JSON.stringify([syarat, kebijakanRefund, termsVersionLabel]);
    expect(all).not.toMatch(/[\u2014\u00B7]/);
    expect(all).not.toMatch(/\p{Extended_Pictographic}/u);
  });

  it("setiap {tautan} punya pasangan tautan dan id bagian unik per halaman", () => {
    const refund = kebijakanRefund;
    const pages: { ids: string[]; items: TermsItem[] }[] = [
      { ids: syarat.sections.map((s) => s.id), items: syarat.sections.flatMap((s) => s.items) },
      {
        ids: [refund.paid.id, refund.exceptions.id, ...refund.sections.map((s) => s.id)],
        items: [
          ...refund.paid.items,
          ...refund.exceptions.handling,
          ...refund.sections.flatMap((s) => s.items),
        ],
      },
    ];
    for (const { ids, items } of pages) {
      expect(new Set(ids).size).toBe(ids.length);
      for (const item of items) {
        if (typeof item === "string") expect(item).not.toContain("{tautan}");
        else expect(item.text.split("{tautan}")).toHaveLength(2);
      }
    }
  });
});
