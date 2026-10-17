import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { ApiError } from "@/api/client";
import { pt } from "@/copy/panel";
import { EventForm } from "@/features/panel/EventForm";
import { cancelReasonLength } from "@/features/panel/event/cancel";
import { eventFieldByCode } from "@/features/panel/event/errors";
import type { OrgEventX } from "@/features/panel/event/types";
import { WarningsPanel } from "@/features/panel/event/warnings";

/*
 * Tes perbaikan temuan review jalur panel-event: teks dampak kode bayar aktif, hitung alasan
 * pembatalan sama dengan normalizeCancelReason, panel catatan diumumkan, dan kode PATCH
 * PRICE_LOCKED / INVALID_DESCRIPTION ditempel ke field.
 */

function event(): OrgEventX {
  return {
    id: "22222222-2222-4222-8222-222222222222",
    org: { id: "o1", slug: "bem-unipi", name: "BEM UNIPI", short_code: "BEM" },
    slug: "seminar-nasional-bem",
    title: "Seminar Nasional Kepemimpinan",
    status: "published",
    starts_at: "2030-10-17T01:00:00Z",
    ends_at: "2030-10-17T10:00:00Z",
    timezone: "Asia/Jakarta",
    capacity: 150,
    seats_taken: 12,
    seats_available: 138,
    price_idr: 25000,
    is_free: false,
    summary: null,
    description: null,
    venue: "Aula Utama UNIPI",
    registration_opens_at: null,
    registration_closes_at: null,
    close_grace_minutes: 60,
    cert_title: "",
    cert_signatories: [],
    requires_npm: false,
    allow_minors: false,
    version: 3,
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
    closed_at: null,
    contact_name: null,
    contact_whatsapp: null,
    contact_email: null,
    group_link: null,
    contact: null,
    poster: null,
  };
}

function apiError(status: number, code: string, detail: string) {
  return new ApiError(status, { type: "about:blank", title: "Galat", status, code, detail });
}

function renderForm(err: ApiError) {
  const onSubmit = vi.fn().mockRejectedValue(err);
  render(
    <EventForm
      event={event()}
      submitLabel="Simpan perubahan"
      onSubmit={onSubmit}
      onCancel={() => {}}
      pending={false}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "Simpan perubahan" }));
  return onSubmit;
}

describe("perbaikan review panel-event", () => {
  it("dampak kode bayar aktif tidak mengklaim tagihan dihentikan", () => {
    const text = pt("event.cancel2.attempts", { n: "2" });
    expect(text).toContain("masih berlaku di Tripay");
    expect(text).not.toMatch(/dihentikan/);
  });

  it("cancelReasonLength mengikuti normalizeCancelReason: trim tepi, CRLF jadi LF, tanpa merapatkan", () => {
    expect(cancelReasonLength("a   b")).toBe(5);
    expect(cancelReasonLength("  abcd  ")).toBe(4);
    expect(cancelReasonLength("ab\r\ncd")).toBe(5);
    expect(cancelReasonLength("😀😀😀😀😀")).toBe(5);
  });

  it("kode PATCH PRICE_LOCKED dan INVALID_DESCRIPTION dipetakan ke field", () => {
    expect(eventFieldByCode.PRICE_LOCKED).toBe("price");
    expect(eventFieldByCode.INVALID_DESCRIPTION).toBe("description");
  });

  it("409 PRICE_LOCKED tampil di field harga", async () => {
    const detail = "Harga tidak dapat diubah karena sudah ada pendaftar aktif.";
    renderForm(apiError(409, "PRICE_LOCKED", detail));
    expect(await screen.findByText(detail)).toBeInTheDocument();
    expect(screen.getByLabelText("Harga (Rp)")).toHaveAttribute("aria-invalid", "true");
  });

  it("422 INVALID_DESCRIPTION tampil di field deskripsi yang punya id", async () => {
    renderForm(apiError(422, "INVALID_DESCRIPTION", "Deskripsi terlalu panjang."));
    expect(await screen.findByText("Deskripsi terlalu panjang.")).toBeInTheDocument();
    const desc = screen.getByLabelText(/Deskripsi/);
    expect(desc).toHaveAttribute("id", "ev-description");
    expect(desc).toHaveAttribute("aria-invalid", "true");
  });

  it("panel catatan adalah live region status", () => {
    render(<WarningsPanel warnings={[{ code: "KODE_BARU", message: "Pesan dari server." }]} />);
    expect(screen.getByRole("status")).toHaveTextContent("Pesan dari server.");
  });
});
