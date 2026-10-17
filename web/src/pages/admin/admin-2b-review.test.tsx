import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { authStore } from "@/auth/store";
import { adminDb } from "@/mocks/admin";
import { makeMe } from "@/mocks/data";
import { providerStatusView } from "@/pages/admin/PaymentReviews";
import { partialNotes } from "@/pages/admin/Reconciliations";
import { renderApp } from "@/test/render";

function loginAsAdmin() {
  authStore.reset({
    status: "authenticated",
    token: "token-admin",
    user: { ...makeMe(), email: "admin.contoh@example.com", role: "admin", is_admin: true },
    expiresAt: Date.now() + 15 * 60_000,
  });
}

describe("admin 2b: perbaikan review", () => {
  it("laporan partial tanpa truncated menjelaskan alasannya", async () => {
    loginAsAdmin();
    renderApp("/admin/rekonsiliasi");
    expect(await screen.findByText("Sebagian")).toBeVisible();
    expect(screen.getByText("Sebagian transaksi tidak dicek penuh")).toBeVisible();
    expect(screen.getByText("2 transaksi belum dicek (batas per putaran)")).toBeVisible();
    expect(screen.getByText("1 dari mode Tripay lain, tidak dicek")).toBeVisible();
    expect(screen.queryByText(/tidak terbaca sampai ujung rentang/)).toBeNull();
  });

  it("hari kosong tidak mengirim days; server memakai bawaannya", async () => {
    loginAsAdmin();
    renderApp("/admin/rekonsiliasi");
    const days = await screen.findByLabelText("Rentang hari ke belakang");
    expect(days).toHaveValue(null);
    expect(
      screen.getByText("1 sampai 14 hari. Kosongkan untuk memakai bawaan server."),
    ).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Jalankan rekonsiliasi sekarang" }));
    expect(
      (await screen.findAllByText(/Rekonsiliasi dimulai untuk 3 hari terakhir/)).length,
    ).toBeGreaterThan(0);
    // Mock mencatat 3 hanya bila parameter days tidak dikirim.
    expect(adminDb.reconRuns).toEqual([3]);
  });

  it("kartu tinjauan pembayaran di integrasi juga menautkan rekonsiliasi", async () => {
    loginAsAdmin();
    renderApp("/admin/integrasi");
    expect(await screen.findByRole("link", { name: "Lihat rekonsiliasi" })).toHaveAttribute(
      "href",
      "/admin/rekonsiliasi",
    );
  });

  it("status Tripay jadi label, kode tak dikenal netral", () => {
    expect(partialNotes({ unverified: 0, verify_errors: 3, undecodable: 1 })).toEqual([
      "3 cek detail gagal",
      "1 transaksi tidak terbaca",
    ]);
    expect(partialNotes(undefined)).toEqual([]);
    expect(providerStatusView("PAID").tone).toBe("success");
    expect(providerStatusView("BARU_SEKALI")).toMatchObject({
      tone: "neutral",
      label: "BARU_SEKALI",
    });
  });
});
