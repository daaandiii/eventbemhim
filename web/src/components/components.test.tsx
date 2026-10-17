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
import { Wordmark } from "@/components/Logo";
import { Perforation } from "@/components/Perforation";
import { SandboxBanner } from "@/components/SandboxBanner";
import { JourneyBadge, StatusBadge } from "@/components/StatusBadge";
import { TicketCard } from "@/components/TicketCard";
import { Button } from "@/components/ui/button";
import { OTPInput } from "@/components/ui/otp-input";
import { formatRupiah } from "@/lib/idfmt";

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

  it("JourneyStepper: label utuh (tidak dipecah di tengah kata), susunan mengikuti lebar wadah", () => {
    render(<JourneyStepper journey={{ ...issued, code: "checked_in" }} isFree={false} />);
    const list = screen.getByRole("list", { name: "Tahapan pendaftaran" });
    // Tata letak tidak dihitung jsdom; yang dijaga: label tanpa pemenggalan paksa dan
    // orientasi lewat container query di wadah stepper (bukan lebar layar).
    const label = within(list).getByText("Sertifikat");
    expect(label).toHaveClass("whitespace-nowrap", "break-normal");
    expect(label).not.toHaveClass("break-words");
    expect(label.parentElement).toHaveAttribute("aria-current", "step");
    expect(list.parentElement).toHaveClass("@container");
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
    expect(screen.getByText("7KQ2 9MXA")).toHaveClass("font-mono");
    expect(screen.getByText("Kode tiket")).toBeInTheDocument();
    expect(screen.getByText("Atas nama")).toBeInTheDocument();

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

  const seedEvent: EventSummary = {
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
  const beforeEvent = new Date("2026-10-20T00:00:00Z");

  it("EventCard: satu tautan Daftar bernama event, harga Rupiah, chip Data contoh", () => {
    render(
      <MemoryRouter>
        <EventCard event={seedEvent} now={beforeEvent} />
      </MemoryRouter>,
    );
    const links = screen.getAllByRole("link");
    expect(links).toHaveLength(1);
    expect(links[0]).toHaveAttribute("href", "/events/demo-seminar");
    expect(links[0]).toHaveAccessibleName("Daftar Seminar Contoh");
    expect(links[0]).toHaveTextContent("Daftar");
    expect(screen.getByRole("heading", { level: 3, name: "Seminar Contoh" })).toBeInTheDocument();
    expect(screen.getByText("Rp25.000")).toBeInTheDocument();
    expect(screen.getByText("Data contoh")).toBeInTheDocument();
    expect(screen.getByText("Sisa 8 kursi")).toBeInTheDocument();
    expect(screen.queryByText("Sedang berlangsung")).toBeNull();
  });

  it("EventCard: Sedang berlangsung saat event berjalan, Lihat detail saat kuota penuh", () => {
    const { rerender } = render(
      <MemoryRouter>
        <EventCard event={seedEvent} now={new Date("2026-10-24T03:00:00Z")} />
      </MemoryRouter>,
    );
    expect(screen.getByText("Sedang berlangsung")).toBeInTheDocument();
    rerender(
      <MemoryRouter>
        <EventCard event={{ ...seedEvent, seats_available: 0 }} now={beforeEvent} />
      </MemoryRouter>,
    );
    expect(screen.getByText("Kuota penuh")).toBeInTheDocument();
    expect(screen.getByRole("link")).toHaveAccessibleName("Lihat detail Seminar Contoh");
    rerender(
      <MemoryRouter>
        <EventCard event={seedEvent} now={new Date("2026-10-25T00:00:00Z")} />
      </MemoryRouter>,
    );
    expect(screen.getByText("Selesai")).toBeInTheDocument();
    expect(screen.getByRole("link")).toHaveAccessibleName("Lihat detail Seminar Contoh");
  });

  it("KpiCard menampilkan angka berformat dan konteks di semua varian", () => {
    const { rerender } = render(
      <KpiCard label="Pendaftar" value={1250} context="dari 2.000 kursi" progress={0.6} />,
    );
    expect(screen.getByText("1.250")).toBeInTheDocument();
    expect(screen.getByText("dari 2.000 kursi")).toBeInTheDocument();
    rerender(<KpiCard label="Hadir" value={87} variant="teal" demo />);
    expect(screen.getByText("87")).toBeInTheDocument();
    expect(screen.getByText("Data contoh")).toBeInTheDocument();
    rerender(
      <KpiCard
        label="Saldo bersih"
        value={3175000}
        variant="ink"
        format={(n) => formatRupiah(n)}
      />,
    );
    expect(screen.getByText("Rp3.175.000")).toHaveClass("text-spark");
  });

  it("JourneyBadge memetakan status ke gaya B: siap dipindai lime, hadir teal", () => {
    const { rerender } = render(<JourneyBadge journey={{ ...issued, flags: ["ready_to_scan"] }} />);
    expect(screen.getByText("Tiket siap dipindai").parentElement).toHaveClass("bg-spark");
    rerender(<JourneyBadge journey={{ ...issued, code: "checked_in" }} />);
    expect(screen.getByText("Sudah hadir").parentElement).toHaveClass("bg-primary");
    rerender(<JourneyBadge journey={{ ...issued, code: "expired" }} />);
    expect(screen.getByText("Pembayaran kedaluwarsa").parentElement).toHaveClass("border-dashed");
  });

  it("Perforation dekoratif dan Wordmark membaca EventBEMHIM", () => {
    const { container } = render(
      <>
        <Perforation />
        <Wordmark tone="inverse" />
      </>,
    );
    expect(container.firstElementChild).toHaveAttribute("aria-hidden", "true");
    expect(screen.getByText("BEMHIM")).toHaveClass("text-spark");
    expect(container.textContent).toContain("EventBEMHIM");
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
