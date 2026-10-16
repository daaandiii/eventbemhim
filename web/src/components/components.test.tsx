import { CheckCircleIcon } from "@phosphor-icons/react";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { useState } from "react";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import type { EventSummary, Journey } from "@/api/types";
import { EventCard } from "@/components/EventCard";
import { isInAppBrowser } from "@/components/GoogleButton";
import { JourneyStepper } from "@/components/JourneyStepper";
import { KpiCard } from "@/components/KpiCard";
import { SandboxBanner } from "@/components/SandboxBanner";
import { StatusBadge } from "@/components/StatusBadge";
import { TicketCard } from "@/components/TicketCard";
import { Button } from "@/components/ui/button";
import { OTPInput } from "@/components/ui/otp-input";

const issued: Journey = {
  code: "ticket_issued",
  flags: [],
  reason: null,
  next_action: { kind: "show_ticket", deadline_at: null },
};

describe("komponen inti", () => {
  it("StatusBadge selalu ikon + label", () => {
    const { container } = render(
      <StatusBadge tone="success" label="Lunas" icon={CheckCircleIcon} />,
    );
    expect(screen.getByText("Lunas")).toBeInTheDocument();
    const svg = container.querySelector("svg");
    expect(svg).not.toBeNull();
    expect(svg).toHaveAttribute("aria-hidden", "true");
  });

  it("Button loading: aria-busy, label proses, klik diblok", () => {
    let clicks = 0;
    render(
      <Button loading loadingText="Memproses…" onClick={() => clicks++}>
        Simpan
      </Button>,
    );
    const btn = screen.getByRole("button", { name: "Memproses…" });
    expect(btn).toHaveAttribute("aria-busy", "true");
    fireEvent.click(btn);
    expect(clicks).toBe(0);
  });

  it("OTPInput hanya menyimpan digit dan menerima tempel 6 digit", () => {
    function Harness() {
      const [v, setV] = useState("");
      return <OTPInput aria-label="Kode verifikasi" value={v} onChange={setV} />;
    }
    render(<Harness />);
    const input = screen.getByLabelText("Kode verifikasi");
    expect(input).toHaveAttribute("autocomplete", "one-time-code");
    expect(input).toHaveAttribute("inputmode", "numeric");
    fireEvent.change(input, { target: { value: "12a3" } });
    expect(input).toHaveValue("123");
    fireEvent.paste(input, { clipboardData: { getData: () => "98-76-54-32" } });
    expect(input).toHaveValue("987654");
  });

  it("JourneyStepper menandai langkah aktif dan keadaan sr-only", () => {
    render(<JourneyStepper journey={{ ...issued, code: "awaiting_payment" }} isFree={false} />);
    const list = screen.getByRole("list", { name: "Tahapan pendaftaran" });
    const items = within(list).getAllByRole("listitem");
    expect(items).toHaveLength(5);
    expect(items[1]).toHaveAttribute("aria-current", "step");
    expect(items[0]).toHaveTextContent("selesai");
    expect(items[1]).toHaveTextContent("Bayar, sedang berlangsung");
    expect(items[4]).toHaveTextContent("belum");
  });

  it("TicketCard merender QR (level M, >=240px) dan kode pendek mono hanya saat ticket_issued", () => {
    const { rerender } = render(
      <TicketCard
        eventTitle="Seminar Contoh"
        startsAt="2026-10-24T02:00:00Z"
        holderName="Rani"
        journey={issued}
        code="EBH1.contoh"
        shortCode="7KQ29MXA"
      />,
    );
    const qr = screen.getByRole("img", { name: "Kode QR tiket Seminar Contoh" });
    const svg = qr.querySelector("svg");
    expect(svg).not.toBeNull();
    expect(Number(svg?.getAttribute("height"))).toBeGreaterThanOrEqual(240);
    expect(screen.getByText("7KQ2 9MXA")).toHaveClass("font-code");

    rerender(
      <TicketCard
        eventTitle="Seminar Contoh"
        startsAt="2026-10-24T02:00:00Z"
        holderName="Rani"
        journey={{ ...issued, code: "checked_in" }}
        code="EBH1.contoh"
        shortCode="7KQ29MXA"
        statusSlot={<p>Sudah hadir pukul 09.12 WIB</p>}
      />,
    );
    expect(screen.queryByRole("img", { name: /Kode QR tiket/ })).toBeNull();
    expect(screen.getByText("Sudah hadir pukul 09.12 WIB")).toBeInTheDocument();
  });

  it("EventCard: satu tautan, harga Rupiah, chip Data contoh untuk seed", () => {
    const event: EventSummary = {
      id: "e1",
      org: { id: "o1", slug: "demo-bem", name: "BEM Contoh" },
      slug: "demo-seminar",
      title: "Seminar Contoh",
      status: "published",
      starts_at: "2026-10-24T02:00:00Z",
      ends_at: "2026-10-24T05:00:00Z",
      timezone: "Asia/Jakarta",
      capacity: 100,
      seats_available: 8,
      price_idr: 25000,
      is_free: false,
    } as EventSummary;
    render(
      <MemoryRouter>
        <EventCard event={event} />
      </MemoryRouter>,
    );
    const links = screen.getAllByRole("link");
    expect(links).toHaveLength(1);
    expect(links[0]).toHaveAttribute("href", "/events/demo-seminar");
    expect(screen.getByText("Rp25.000")).toBeInTheDocument();
    expect(screen.getByText("Data contoh")).toBeInTheDocument();
    expect(screen.getByText("Sisa 8 kursi")).toBeInTheDocument();
  });

  it("KpiCard menampilkan angka berformat dan konteks", () => {
    render(<KpiCard label="Pendaftar" value={1250} context="dari 2.000 kursi" progress={0.6} />);
    expect(screen.getByText("1.250")).toBeInTheDocument();
    expect(screen.getByText("dari 2.000 kursi")).toBeInTheDocument();
  });

  it("SandboxBanner berperan note dengan label", () => {
    render(<SandboxBanner />);
    expect(screen.getByRole("note", { name: "Pemberitahuan prototipe" })).toHaveTextContent(
      "Prototipe tugas kuliah, pembayaran mode sandbox.",
    );
  });

  it("deteksi in-app browser", () => {
    expect(isInAppBrowser("Mozilla/5.0 (iPhone) Instagram 300.0")).toBe(true);
    expect(isInAppBrowser("Mozilla/5.0 [FBAN/FBIOS;FBAV/400.0]")).toBe(true);
    expect(isInAppBrowser("Mozilla/5.0 Line/13.1.0")).toBe(true);
    expect(isInAppBrowser("Mozilla/5.0 musical_ly_2022 TikTok")).toBe(true);
    expect(isInAppBrowser("Mozilla/5.0 WhatsApp/2.23")).toBe(true);
    expect(isInAppBrowser("Mozilla/5.0 (X11; Linux) Chrome/140 Safari/537.36")).toBe(false);
  });
});
