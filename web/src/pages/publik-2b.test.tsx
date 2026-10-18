import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Journey } from "@/api/types";
import { authStore } from "@/auth/store";
import { TicketCard } from "@/components/TicketCard";
import { db, resetMockDb } from "@/mocks/handlers";
import { linkify, mailtoUrl, paragraphs, safeHttpUrl, whatsappUrl } from "@/pages/event/links";
import { ticketFilename, wrapText } from "@/pages/event/ticketImage";
import { renderApp } from "@/test/render";

const renderTicketPng = vi.fn(async () => new Blob(["png"], { type: "image/png" }));
const downloadBlob = vi.fn();
vi.mock("@/pages/event/ticketImage", async (orig) => {
  const actual = await orig<typeof import("@/pages/event/ticketImage")>();
  return {
    ...actual,
    renderTicketPng: (...args: unknown[]) => renderTicketPng(...(args as [])),
    downloadBlob: (...args: unknown[]) => downloadBlob(...(args as [])),
  };
});

const SEMINAR_ID = "20000000-0000-4000-8000-000000000001";

function login(user: Partial<typeof db.me> = {}) {
  resetMockDb({ loggedIn: true });
  Object.assign(db.me, user);
  authStore.reset({
    status: "authenticated",
    token: db.token,
    user: db.me,
    expiresAt: Date.now() + 900_000,
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
  renderTicketPng.mockClear();
  downloadBlob.mockClear();
});

describe("tautan aman (links.ts)", () => {
  it("autolink hanya http/https dan membuang tanda baca penutup", () => {
    const segs = linkify(
      "Lihat https://contoh.id/a, lalu (https://contoh.id/b) dan javascript:alert(1) atau ftp://x.id.",
    );
    const links = segs.filter((s) => s.type === "link").map((s) => s.value);
    expect(links).toEqual(["https://contoh.id/a", "https://contoh.id/b"]);
    expect(segs.map((s) => s.value).join("")).toBe(
      "Lihat https://contoh.id/a, lalu (https://contoh.id/b) dan javascript:alert(1) atau ftp://x.id.",
    );
  });

  it("tautan dengan kurung berpasangan tetap utuh", () => {
    const [, link] = linkify("Wiki https://id.wikipedia.org/wiki/A_(B) selesai");
    expect(link).toMatchObject({ type: "link", value: "https://id.wikipedia.org/wiki/A_(B)" });
  });

  it("validasi URL, WhatsApp E.164, dan email", () => {
    expect(safeHttpUrl("javascript:alert(1)")).toBeNull();
    expect(safeHttpUrl("https://user:pw@contoh.id")).toBeNull();
    expect(safeHttpUrl("http://contoh.id", { httpsOnly: true })).toBeNull();
    expect(safeHttpUrl("https://chat.whatsapp.com/X", { httpsOnly: true })).toBe(
      "https://chat.whatsapp.com/X",
    );
    expect(whatsappUrl("+6281234567890")).toBe("https://wa.me/6281234567890");
    expect(whatsappUrl("081234567890")).toBeNull();
    expect(mailtoUrl("panitia@contoh.id")).toBe("mailto:panitia@contoh.id");
    expect(mailtoUrl("bukan email")).toBeNull();
  });

  it("paragraf dipisah baris kosong, baris tunggal dipertahankan", () => {
    expect(paragraphs("A\nB\n\n\nC\r\n\r\nD").map((x) => x.text)).toEqual(["A\nB", "C", "D"]);
  });

  it("nama berkas dan pembungkus teks gambar tiket", () => {
    expect(ticketFilename("demo-seminar")).toBe("tiket-demo-seminar.png");
    expect(ticketFilename("../A B")).toBe("tiket-a-b.png");
    const lines = wrapText((s) => s.length * 10, "satu dua tiga empat lima enam", 100, 2);
    expect(lines).toHaveLength(2);
    expect(lines[1].endsWith("…")).toBe(true);
  });
});

describe("detail event publik fase 2b", () => {
  it("kontak panitia: WhatsApp wa.me, email mailto, grup https di tab baru", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/events/demo-seminar-integrasi-sistem");
    const section = await screen.findByRole("region", { name: "Kontak panitia" });
    const wa = within(section).getByRole("link", { name: /Chat WhatsApp/ });
    expect(wa).toHaveAttribute("href", "https://wa.me/6281200000001");
    expect(wa).toHaveAttribute("target", "_blank");
    expect(wa.getAttribute("rel")).toContain("noopener");
    expect(wa).toHaveTextContent("(tab baru)");
    expect(within(section).getByRole("link", { name: /Kirim email/ })).toHaveAttribute(
      "href",
      "mailto:seminar.contoh@example.com",
    );
    expect(within(section).getByRole("link", { name: /Gabung grup peserta/ })).toHaveAttribute(
      "href",
      "https://chat.whatsapp.com/ContohGrupSeminar",
    );
    // Tanpa poster: sampul tipografis dekoratif.
    expect(screen.getByTestId("poster-cover")).toHaveAttribute("aria-hidden", "true");
  });

  it("poster: img dengan width/height dan alt, membuka ukuran penuh", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/events/demo-workshop-desain-antarmuka");
    const img = await screen.findByRole("img", {
      name: "Poster Workshop Desain Antarmuka untuk Pemula",
    });
    expect(img).toHaveAttribute("width", "1080");
    expect(img).toHaveAttribute("height", "1350");
    expect(img.closest("a")).toHaveAttribute(
      "href",
      "/api/v1/posters/60000000-0000-4000-8000-000000000001",
    );
    expect(screen.queryByTestId("poster-cover")).toBeNull();
  });

  it("event dibatalkan: alasan, waktu, CTA nonaktif, deskripsi autolink aman", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/events/demo-malam-keakraban");
    const notice = await screen.findByRole("region", { name: "Event dibatalkan penyelenggara" });
    expect(within(notice).getByText(/Lokasi tidak tersedia/)).toBeInTheDocument();
    expect(within(notice).getByText(/^Dibatalkan pada /)).toBeInTheDocument();
    expect(within(notice).queryByText(/dikembalikan/)).toBeNull();
    for (const btn of screen.getAllByRole("button", { name: "Event dibatalkan" })) {
      expect(btn).toHaveAttribute("aria-disabled", "true");
    }
    const link = screen.getByRole("link", { name: /example\.com\/makrab-contoh/ });
    expect(link).toHaveAttribute("href", "https://example.com/makrab-contoh");
    expect(link).toHaveAttribute("rel", "noopener noreferrer nofollow");
    expect(link).toHaveAttribute("target", "_blank");
    expect(link.closest("p")).toHaveClass("whitespace-pre-line");
  });

  it("Bagikan memakai Web Share API bila ada", async () => {
    const share = vi.fn(async () => undefined);
    vi.stubGlobal("navigator", { ...navigator, share });
    authStore.reset({ status: "anonymous" });
    renderApp("/events/demo-seminar-integrasi-sistem");
    fireEvent.click(await screen.findByRole("button", { name: /^Bagikan event / }));
    await waitFor(() => expect(share).toHaveBeenCalledTimes(1));
    const arg = (share.mock.calls[0] as unknown as [ShareData])[0];
    // Tautan di baris sendiri dalam text, tanpa field url: sebagian target menempelkan url + text
    // tanpa pemisah sehingga slug rusak (404).
    expect(arg.url).toBeUndefined();
    const [teks, tautan] = (arg.text ?? "").split("\n");
    expect(teks).toMatch(/^Seminar Integrasi Sistem Kampus: .+ di Aula Kampus UNIPI$/);
    expect(tautan).toBe(`${window.location.origin}/events/demo-seminar-integrasi-sistem`);
    expect(arg.text).not.toMatch(/—/);
  });

  it("Bagikan tanpa Web Share API: salin tautan lalu toast", async () => {
    const writeText = vi.fn(async () => undefined);
    vi.stubGlobal("navigator", { ...navigator, share: undefined, clipboard: { writeText } });
    authStore.reset({ status: "anonymous" });
    renderApp("/events/demo-seminar-integrasi-sistem");
    fireEvent.click(await screen.findByRole("button", { name: /^Bagikan event / }));
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith(
        `${window.location.origin}/events/demo-seminar-integrasi-sistem`,
      ),
    );
    expect(await screen.findByText("Tautan event disalin.")).toBeInTheDocument();
  });

  it("dialog daftar dimuat lazy; akun tanpa persetujuan diarahkan ke /app/persetujuan", async () => {
    login({ privacy_consent_required: true });
    db.registrations = db.registrations.filter((r) => r.event.id !== SEMINAR_ID);
    renderApp("/events/demo-seminar-integrasi-sistem");
    const [cta] = await screen.findAllByRole("button", { name: "Daftar event" });
    fireEvent.click(cta);
    const dialog = await screen.findByRole("dialog", { name: "Lengkapi persetujuan dulu" });
    expect(within(dialog).getByRole("link", { name: "Lengkapi persetujuan" })).toHaveAttribute(
      "href",
      "/app/persetujuan?return_to=%2Fevents%2Fdemo-seminar-integrasi-sistem",
    );
    expect(within(dialog).queryByRole("checkbox")).toBeNull();
  });

  it("Bagikan: klik kedua saat lembar bagikan terbuka diabaikan", async () => {
    let resolveShare: () => void = () => {};
    const share = vi.fn(
      () =>
        new Promise<void>((r) => {
          resolveShare = r;
        }),
    );
    const writeText = vi.fn(async () => undefined);
    vi.stubGlobal("navigator", { ...navigator, share, clipboard: { writeText } });
    authStore.reset({ status: "anonymous" });
    renderApp("/events/demo-seminar-integrasi-sistem");
    const btn = await screen.findByRole("button", {
      name: "Bagikan event Seminar Integrasi Sistem Kampus",
    });
    fireEvent.click(btn);
    fireEvent.click(btn);
    await waitFor(() => expect(share).toHaveBeenCalledTimes(1));
    resolveShare();
    await waitFor(() => expect(btn).not.toHaveAttribute("aria-busy"));
    expect(share).toHaveBeenCalledTimes(1);
    expect(writeText).not.toHaveBeenCalled();
  });

  it("Bagikan: InvalidStateError tidak jatuh ke salin tautan", async () => {
    const share = vi.fn(async () => {
      throw new DOMException("pending", "InvalidStateError");
    });
    const writeText = vi.fn(async () => undefined);
    vi.stubGlobal("navigator", { ...navigator, share, clipboard: { writeText } });
    authStore.reset({ status: "anonymous" });
    renderApp("/events/demo-seminar-integrasi-sistem");
    const btn = await screen.findByRole("button", { name: /^Bagikan event / });
    fireEvent.click(btn);
    await waitFor(() => expect(share).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(btn).not.toHaveAttribute("aria-busy"));
    // Toast "disalin" hanya muncul setelah writeText; store toast global bisa berisi sisa tes lain.
    expect(writeText).not.toHaveBeenCalled();
  });

  it("persetujuan: tanggal build hanya tampil bila versi server sama dengan build", async () => {
    login({ active_privacy_notice_version: "2.0" });
    db.registrations = db.registrations.filter((r) => r.event.id !== SEMINAR_ID);
    renderApp("/events/demo-seminar-integrasi-sistem");
    const [cta] = await screen.findAllByRole("button", { name: "Daftar event" });
    fireEvent.click(cta);
    const dialog = await screen.findByRole("dialog");
    const box = within(dialog).getByLabelText(/Saya menyetujui pemrosesan data pribadi/);
    const label = box.closest("label")?.textContent ?? document.body.textContent ?? "";
    expect(label).toContain("versi 2.0.");
    expect(within(dialog).queryByText(/versi 2\.0 tanggal/)).toBeNull();
  });

  it("persetujuan: versi sama dengan build menampilkan tanggal", async () => {
    login({ active_privacy_notice_version: "1.0" });
    db.registrations = db.registrations.filter((r) => r.event.id !== SEMINAR_ID);
    renderApp("/events/demo-seminar-integrasi-sistem");
    const [cta] = await screen.findAllByRole("button", { name: "Daftar event" });
    fireEvent.click(cta);
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/versi 1\.0 tanggal .*17 Oktober 2026/)).toBeInTheDocument();
  });

  it("dialog daftar biasa tetap berisi form persetujuan PDP", async () => {
    login();
    db.registrations = db.registrations.filter((r) => r.event.id !== SEMINAR_ID);
    renderApp("/events/demo-seminar-integrasi-sistem");
    const [cta] = await screen.findAllByRole("button", { name: "Daftar event" });
    fireEvent.click(cta);
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getAllByRole("checkbox").length).toBe(3);
  });
});

describe("daftar event dan kartu", () => {
  it("/events: judul kartu h2 dan thumbnail poster berasio tetap", async () => {
    authStore.reset({ status: "anonymous" });
    const { container } = renderApp("/events");
    expect(
      await screen.findByRole("heading", {
        level: 2,
        name: "Workshop Desain Antarmuka untuk Pemula",
      }),
    ).toBeInTheDocument();
    expect(screen.queryAllByRole("heading", { level: 3 })).toHaveLength(0);
    const thumb = container.querySelector(
      'img[src="/api/v1/posters/60000000-0000-4000-8000-000000000001/og"]',
    );
    expect(thumb).not.toBeNull();
    expect(thumb).toHaveAttribute("alt", "");
    expect(thumb).toHaveAttribute("loading", "lazy");
    expect(thumb?.parentElement).toHaveClass("aspect-[16/9]");
  });
});

const issued: Journey = {
  code: "ticket_issued",
  flags: [],
  reason: null,
  next_action: { kind: "show_ticket", deadline_at: null },
};

describe("simpan dan cetak tiket (BL-54)", () => {
  beforeEach(() => {
    // jsdom tanpa canvas: getContext mengembalikan null agar QRCodeCanvas diam.
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
  });

  it("Simpan tiket membuat PNG dari QR yang sama dan mengunduh tiket-<slug>.png", async () => {
    render(
      <TicketCard
        eventTitle="Seminar Contoh"
        startsAt="2026-10-24T02:00:00Z"
        venue="Aula"
        holderName="Rani"
        journey={issued}
        code="EBH1.rahasia"
        shortCode="7KQ29MXA"
        saveSlug="seminar-contoh"
      />,
    );
    expect(
      screen.getByText(
        "Simpan tiket sebelum hari-H agar tetap bisa ditunjukkan saat sinyal lemah.",
      ),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /^Simpan tiket/ }));
    await waitFor(() => expect(downloadBlob).toHaveBeenCalledTimes(1));
    const input = (renderTicketPng.mock.calls[0] as unknown as [Record<string, unknown>])[0];
    expect(input.eventTitle).toBe("Seminar Contoh");
    expect(input.venue).toBe("Aula");
    expect(input.holderName).toBe("Rani");
    expect(input.shortCodeGrouped).toBe("7KQ2 9MXA");
    expect(input.qr).toBeInstanceOf(HTMLCanvasElement);
    expect((downloadBlob.mock.calls[0] as unknown as [Blob, string])[1]).toBe(
      "tiket-seminar-contoh.png",
    );
    // Kanvas QR sementara dilepas setelah selesai.
    await waitFor(() => expect(document.querySelector("canvas")).toBeNull());
  });

  it("Cetak menandai kartu ini saja lalu memanggil window.print", () => {
    let marked = false;
    const print = vi.fn(() => {
      marked = document.querySelector("[data-ticket-printing]") !== null;
    });
    vi.stubGlobal("print", print);
    render(
      <TicketCard
        eventTitle="Seminar Contoh"
        startsAt="2026-10-24T02:00:00Z"
        holderName="Rani"
        journey={issued}
        code="EBH1.rahasia"
        shortCode="7KQ29MXA"
        saveSlug="seminar-contoh"
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /^Cetak/ }));
    expect(print).toHaveBeenCalledTimes(1);
    expect(marked).toBe(true);
  });

  it("Cetak: print() yang tidak memblok (browser HP) tidak melepas penanda terlalu cepat", async () => {
    vi.useFakeTimers();
    try {
      vi.stubGlobal("print", vi.fn());
      const { unmount } = render(
        <TicketCard
          eventTitle="Seminar Contoh"
          startsAt="2026-10-24T02:00:00Z"
          holderName="Rani"
          journey={issued}
          code="EBH1.rahasia"
          shortCode="7KQ29MXA"
          saveSlug="seminar-contoh"
        />,
      );
      const marked = () => document.querySelector("[data-ticket-printing]") !== null;
      fireEvent.click(screen.getByRole("button", { name: /^Cetak/ }));
      await Promise.resolve();
      vi.advanceTimersByTime(500);
      expect(marked()).toBe(true);
      // Fokus segera (lembar cetak baru terbuka) belum dianggap selesai.
      window.dispatchEvent(new Event("focus"));
      expect(marked()).toBe(true);
      window.dispatchEvent(new Event("afterprint"));
      expect(marked()).toBe(false);

      // Tanpa afterprint: interaksi berikutnya setelah jeda melepas penanda.
      fireEvent.click(screen.getByRole("button", { name: /^Cetak/ }));
      vi.advanceTimersByTime(1500);
      expect(marked()).toBe(true);
      window.dispatchEvent(new Event("pointerdown"));
      expect(marked()).toBe(false);

      // Cadangan terakhir: 60 detik.
      fireEvent.click(screen.getByRole("button", { name: /^Cetak/ }));
      vi.advanceTimersByTime(59_000);
      expect(marked()).toBe(true);
      vi.advanceTimersByTime(1_000);
      expect(marked()).toBe(false);
      unmount();
    } finally {
      vi.useRealTimers();
    }
  });

  it("tanpa saveSlug atau tanpa QR, tombol simpan tidak tampil", () => {
    render(
      <TicketCard
        eventTitle="Seminar Contoh"
        startsAt="2026-10-24T02:00:00Z"
        holderName="Rani"
        journey={{ ...issued, code: "ticket_pending" }}
        saveSlug="seminar-contoh"
      />,
    );
    expect(screen.queryByRole("button", { name: /Simpan tiket/ })).toBeNull();
  });

  it("halaman Tiket: kartu QR punya tombol Simpan tiket dan lokasi dari detail event", async () => {
    login();
    renderApp("/app/tiket?pendaftaran=40000000-0000-4000-8000-000000000002");
    expect(
      await screen.findByRole("button", {
        name: "Simpan tiket Workshop Desain Antarmuka untuk Pemula sebagai gambar",
      }),
    ).toBeInTheDocument();
    expect(await screen.findByText("Tempat")).toBeInTheDocument();
  });
});
