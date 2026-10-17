import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { HttpResponse, http } from "msw/http";
import { createMemoryRouter, RouterProvider } from "react-router";
import { beforeAll, beforeEach, describe, expect, it } from "vitest";
import { ApiError } from "@/api/client";
import { authStore } from "@/auth/store";
import { Toaster } from "@/components/ui/toast";
import {
  type Announcement,
  announcementStatus,
  blockedText,
  normalizeBody,
  quotaView,
  sendErrorText,
  validateAnnouncement,
} from "@/features/panel/announcements/logic";
import { resetPengumumanMock } from "@/mocks/2b/pengumuman";
import { server } from "@/mocks/server";
import { panelRoutes } from "@/pages/panel/routes";
import { renderApp } from "@/test/render";

/*
 * Tes pengumuman panitia (BL-59) dan halaman berhenti berlangganan. Kontrak mengikuti
 * openapi.yaml (announcements, announcements/preview, email/unsubscribe) dan mock 2b/pengumuman.
 */

const ORG = "11111111-1111-4111-8111-111111111111";
const EVENT = "22222222-2222-4222-8222-222222222222";
const api = (path: string) => `*/api/v1${path}`;
const TOKEN = "A".repeat(44);

function event() {
  return {
    id: EVENT,
    org: { id: ORG, slug: "bem-unipi", name: "BEM UNIPI", short_code: "BEM" },
    slug: "seminar-nasional-bem",
    title: "Seminar Nasional Kepemimpinan",
    status: "published",
    starts_at: "2030-10-17T01:00:00Z",
    ends_at: "2030-10-17T10:00:00Z",
    timezone: "Asia/Jakarta",
    capacity: 150,
    seats_taken: 12,
    seats_available: 138,
    price_idr: 0,
    is_free: true,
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
    version: 1,
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
    closed_at: null,
  };
}

function baseHandlers() {
  return [
    http.get(api("/me"), () =>
      HttpResponse.json({
        id: "u1",
        email: "panitia.bem@example.com",
        full_name: "Panitia BEM Demo",
        is_admin: false,
        is_demo: true,
        memberships: [
          {
            org_id: ORG,
            org_slug: "bem-unipi",
            org_name: "BEM UNIPI",
            added_at: "2026-10-01T00:00:00Z",
          },
        ],
      }),
    ),
    http.post(api(`/orgs/${ORG}/stream/ticket`), () =>
      HttpResponse.json({ code: "STREAM_UNAVAILABLE" }, { status: 503 }),
    ),
    http.get(api(`/orgs/${ORG}/events/${EVENT}`), () => HttpResponse.json(event())),
  ];
}

function problem(status: number, code: string, detail: string) {
  return HttpResponse.json(
    { type: "about:blank", title: "Galat", status, code, detail },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

function renderPanel(path: string) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity }, mutations: { retry: false } },
  });
  const router = createMemoryRouter([{ path: "/panel", children: panelRoutes }], {
    initialEntries: [path],
  });
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
      <Toaster />
    </QueryClientProvider>,
  );
  return { router };
}

const PAGE = `/panel/${ORG}/events/${EVENT}/pengumuman`;

async function fillForm(
  subject = "Perubahan ruang",
  body = "Acara pindah ke Aula Barat lantai 2.",
) {
  fireEvent.change(await screen.findByLabelText("Subjek"), { target: { value: subject } });
  fireEvent.change(screen.getByLabelText("Isi pengumuman"), { target: { value: body } });
}

function item(over: Partial<Announcement> = {}): Announcement {
  return {
    id: "a1",
    audience: "confirmed",
    subject: "Info",
    body: "Isi pengumuman contoh.",
    recipient_count: 10,
    created_at: "2026-10-17T01:00:00Z",
    created_by_name: "Rina",
    fanned_out_at: "2026-10-17T01:00:05Z",
    delivery: { sent: 10, pending: 0, failed: 0, not_sent: 0 },
    ...over,
  };
}

beforeAll(async () => {
  await Promise.all([
    import("@/pages/panel/PanelLayout"),
    import("@/pages/panel/EventLayout"),
    import("@/pages/panel/EventAnnouncements"),
    import("@/pages/BerhentiLangganan"),
  ]);
}, 30_000);

beforeEach(() => {
  resetPengumumanMock();
  authStore.reset({ status: "authenticated", token: "token-uji", expiresAt: Date.now() + 600_000 });
  server.use(...baseHandlers());
});

describe("logika pengumuman", () => {
  it("validasi subjek satu baris 3 sampai 120 dan isi 10 sampai 3000", () => {
    expect(validateAnnouncement("Info", "Isi cukup panjang.")).toEqual({});
    expect(validateAnnouncement("ab", "Isi cukup panjang.").subject).toBe(
      "Subjek harus 3 sampai 120 karakter dalam satu baris.",
    );
    expect(validateAnnouncement("Baris\nkedua", "Isi cukup panjang.").subject).toBeDefined();
    expect(validateAnnouncement("x".repeat(121), "Isi cukup panjang.").subject).toBeDefined();
    expect(validateAnnouncement("Info", "pendek").body).toBe(
      "Isi pengumuman harus 10 sampai 3.000 karakter.",
    );
    expect(validateAnnouncement("Info‮", "Isi cukup panjang.").subject).toBe(
      "Hapus karakter khusus yang tidak terlihat dari teks ini.",
    );
    expect(normalizeBody("a  \r\n\r\n\r\n\r\nb ")).toBe("a\n\nb");
  });

  it("kuota: promosi ikut kuota umum, dan diblok saat salah satunya habis", () => {
    const limits = {
      limit_24h: 3,
      used_24h: 1,
      promotion_limit_24h: 1,
      promotion_used_24h: 1,
      next_allowed_at: null,
    };
    expect(quotaView(limits, "confirmed")).toMatchObject({
      general: { left: 2, limit: 3 },
      blocked: false,
    });
    expect(quotaView(limits, "promotion").blocked).toBe(true);
    expect(quotaView({ ...limits, used_24h: 3 }, "attended").blocked).toBe(true);
  });

  it("status riwayat dari fanned_out_at dan statistik kiriman", () => {
    expect(announcementStatus(item({ fanned_out_at: null }))).toBe("queued");
    expect(
      announcementStatus(item({ delivery: { sent: 3, pending: 2, failed: 0, not_sent: 0 } })),
    ).toBe("sending");
    expect(
      announcementStatus(item({ delivery: { sent: 8, pending: 0, failed: 2, not_sent: 0 } })),
    ).toBe("partial");
    expect(announcementStatus(item())).toBe("done");
  });

  it("teks galat batas memakai waktu boleh kirim bila ada", () => {
    const err = new ApiError(429, { code: "ANNOUNCEMENT_LIMIT", detail: "Batas tercapai." });
    expect(sendErrorText(err)).toBe("Batas tercapai.");
    expect(sendErrorText(err, "2026-10-18T03:00:00Z")).toMatch(
      /^Batas pengumuman untuk event ini sudah tercapai\. Anda dapat mengirim lagi mulai .*10\.00/,
    );
    expect(blockedText({ code: "NO_RECIPIENTS", next_allowed_at: null })).toBe(
      "Belum ada penerima untuk pilihan ini. Pilih kelompok penerima lain.",
    );
    expect(
      blockedText({ code: "EVENT_NOT_ACTIVE", reason: "Alasan server.", next_allowed_at: null }),
    ).toBe("Alasan server.");
  });
});

describe("tab Pengumuman", () => {
  it("tab tampil di navigasi event dan halaman memuat kuota serta riwayat kosong", async () => {
    renderPanel(PAGE);
    const nav = await screen.findByRole("navigation", { name: "Bagian event" });
    const tab = within(nav).getByRole("link", { name: "Pengumuman" });
    expect(tab).toHaveAttribute("aria-current", "page");
    expect(await screen.findByText("Pengumuman: sisa 3 dari 3")).toBeInTheDocument();
    expect(screen.getByText("Promosi: sisa 1 dari 1")).toBeInTheDocument();
    expect(screen.getByText("Belum ada pengumuman")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Kirim pengumuman" })).toBeDisabled();
  });

  it("validasi klien tanpa memanggil pratinjau", async () => {
    renderPanel(PAGE);
    await fillForm("ab", "pendek");
    fireEvent.click(screen.getByRole("button", { name: "Pratinjau" }));
    expect(
      await screen.findByText("Subjek harus 3 sampai 120 karakter dalam satu baris."),
    ).toBeInTheDocument();
    expect(screen.getByText("Isi pengumuman harus 10 sampai 3.000 karakter.")).toBeInTheDocument();
    expect(screen.getByLabelText("Subjek")).toHaveFocus();
  });

  it("pratinjau, konfirmasi, kirim: riwayat dan kuota diperbarui", async () => {
    renderPanel(PAGE);
    await fillForm();
    fireEvent.click(screen.getByRole("button", { name: "Pratinjau" }));
    const panel = await screen.findByRole("region", { name: "Pratinjau email" });
    expect(within(panel).getByText("42 penerima")).toBeInTheDocument();
    expect(
      within(panel).getByText("Pengumuman Seminar Data Contoh: Perubahan ruang"),
    ).toBeInTheDocument();

    const sendBtn = screen.getByRole("button", { name: "Kirim pengumuman" });
    expect(sendBtn).toBeEnabled();
    fireEvent.click(sendBtn);
    const dialog = await screen.findByRole("dialog", { name: "Kirim pengumuman ke 42 penerima?" });
    expect(within(dialog).getByText("Penerima: Peserta terkonfirmasi")).toBeInTheDocument();
    fireEvent.click(within(dialog).getByRole("button", { name: "Ya, kirim" }));

    expect(
      await screen.findByText("Pengumuman masuk antrean kirim untuk 42 penerima."),
    ).toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: "Perubahan ruang" })).toBeInTheDocument();
    expect(screen.getByText("Menunggu antrean")).toBeInTheDocument();
    expect(await screen.findByText("Pengumuman: sisa 2 dari 3")).toBeInTheDocument();
    expect(screen.getByLabelText("Subjek")).toHaveValue("");
    expect(screen.getByRole("button", { name: "Kirim pengumuman" })).toBeDisabled();
  });

  it("isian berubah setelah pratinjau: tombol kirim nonaktif lagi", async () => {
    renderPanel(PAGE);
    await fillForm();
    fireEvent.click(screen.getByRole("button", { name: "Pratinjau" }));
    await screen.findByRole("region", { name: "Pratinjau email" });
    fireEvent.click(screen.getByRole("radio", { name: /Peserta yang hadir/ }));
    expect(screen.getByRole("button", { name: "Kirim pengumuman" })).toBeDisabled();
    expect(
      screen.getAllByText(
        "Isian berubah sejak pratinjau terakhir. Buat pratinjau lagi sebelum mengirim.",
      ).length,
    ).toBeGreaterThan(0);
  });

  it("pratinjau tidak diizinkan: alasan tampil dan tombol kirim nonaktif", async () => {
    server.use(
      http.post(api(`/orgs/${ORG}/events/${EVENT}/announcements/preview`), () =>
        HttpResponse.json({
          audience: "confirmed",
          recipient_count: 42,
          subject: "Pengumuman X: Info",
          text: "Halo Nama Peserta,",
          allowed: false,
          code: "ANNOUNCEMENT_LIMIT",
          reason: "Batas 3 pengumuman per event dalam 24 jam sudah tercapai.",
          next_allowed_at: "2026-10-18T03:00:00Z",
          limits: {
            limit_24h: 3,
            used_24h: 3,
            promotion_limit_24h: 1,
            promotion_used_24h: 0,
            next_allowed_at: "2026-10-18T03:00:00Z",
          },
        }),
      ),
    );
    renderPanel(PAGE);
    await fillForm();
    fireEvent.click(screen.getByRole("button", { name: "Pratinjau" }));
    expect(await screen.findByText("Pengumuman ini belum bisa dikirim")).toBeInTheDocument();
    expect(screen.getByText(/Anda dapat mengirim lagi mulai/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Kirim pengumuman" })).toBeDisabled();
  });

  it("429 saat kirim: galat batas jelas dengan waktu dari kuota terbaru", async () => {
    let limited = false;
    server.use(
      http.post(api(`/orgs/${ORG}/events/${EVENT}/announcements`), () => {
        limited = true;
        return problem(429, "ANNOUNCEMENT_LIMIT", "Batas 3 pengumuman per event dalam 24 jam.");
      }),
      http.get(api(`/orgs/${ORG}/events/${EVENT}/announcements`), () =>
        HttpResponse.json({
          items: [],
          limits: {
            limit_24h: 3,
            used_24h: limited ? 3 : 2,
            promotion_limit_24h: 1,
            promotion_used_24h: 0,
            next_allowed_at: limited ? "2026-10-18T03:00:00Z" : null,
          },
        }),
      ),
    );
    renderPanel(PAGE);
    await fillForm();
    fireEvent.click(screen.getByRole("button", { name: "Pratinjau" }));
    await screen.findByRole("region", { name: "Pratinjau email" });
    fireEvent.click(screen.getByRole("button", { name: "Kirim pengumuman" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Ya, kirim" }));
    const alert = await screen.findByText(
      /^Batas pengumuman untuk event ini sudah tercapai\. Anda dapat mengirim lagi mulai/,
    );
    expect(alert.closest("[role=alert]")).not.toBeNull();
    await waitFor(() => expect(screen.getByText("Pengumuman: sisa 0 dari 3")).toBeInTheDocument());
  });

  it("riwayat menampilkan status, penerima, dan statistik kiriman", async () => {
    server.use(
      http.get(api(`/orgs/${ORG}/events/${EVENT}/announcements`), () =>
        HttpResponse.json({
          items: [
            item({
              id: "a2",
              subject: "Tautan materi",
              audience: "attended",
              recipient_count: 30,
              delivery: { sent: 27, pending: 0, failed: 1, not_sent: 2 },
            }),
          ],
          limits: {
            limit_24h: 3,
            used_24h: 1,
            promotion_limit_24h: 1,
            promotion_used_24h: 0,
            next_allowed_at: null,
          },
        }),
      ),
    );
    renderPanel(PAGE);
    const li = (await screen.findByRole("heading", { name: "Tautan materi" })).closest("li");
    expect(li).not.toBeNull();
    const scope = within(li as HTMLElement);
    expect(scope.getByText("Ada yang gagal")).toBeInTheDocument();
    expect(scope.getByText("Peserta yang hadir")).toBeInTheDocument();
    expect(scope.getByText("30 penerima")).toBeInTheDocument();
    expect(
      scope.getByText("Terkirim 27, diproses 0, gagal 1, tidak dikirim 2"),
    ).toBeInTheDocument();
    expect(scope.getByText("Oleh Rina")).toBeInTheDocument();
  });
});

describe("halaman berhenti berlangganan", () => {
  it("GET hanya membaca status; tombol menarik consent", async () => {
    let posts = 0;
    server.use(
      http.post(api(`/email/unsubscribe/${TOKEN}`), () => {
        posts += 1;
        return HttpResponse.json({
          subscribed: false,
          email_masked: "pe***@example.com",
          changed: true,
        });
      }),
    );
    renderApp(`/berhenti-langganan/${TOKEN}`);
    expect(
      await screen.findByRole("heading", { level: 1, name: "Berhenti berlangganan" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByText(/pe\*\*\*@example\.com karena Anda menyetujuinya/),
    ).toBeInTheDocument();
    expect(posts).toBe(0);
    fireEvent.click(screen.getByRole("button", { name: "Berhenti berlangganan" }));
    expect(await screen.findByText("Anda sudah berhenti berlangganan")).toBeInTheDocument();
    expect(posts).toBe(1);
    expect(screen.getByRole("link", { name: "Buka halaman Profil" })).toHaveAttribute(
      "href",
      "/app/profil",
    );
  });

  it("sudah tidak berlangganan: info tanpa tombol", async () => {
    server.use(
      http.get(api(`/email/unsubscribe/${TOKEN}`), () =>
        HttpResponse.json({ subscribed: false, email_masked: "pe***@example.com", changed: false }),
      ),
    );
    renderApp(`/berhenti-langganan/${TOKEN}`);
    expect(await screen.findByText("Anda tidak berlangganan")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Berhenti berlangganan" })).toBeNull();
  });

  it("token rusak (pola salah atau 404): tautan tidak valid", async () => {
    renderApp("/berhenti-langganan/pendek");
    expect(await screen.findByText("Tautan tidak valid")).toBeInTheDocument();
  });

  it("404 dari server: tautan tidak valid", async () => {
    renderApp(`/berhenti-langganan/x${"B".repeat(43)}`);
    expect(await screen.findByText("Tautan tidak valid")).toBeInTheDocument();
  });

  it("503 layanan belum siap: pesan jelas", async () => {
    server.use(
      http.get(api(`/email/unsubscribe/${TOKEN}`), () =>
        problem(503, "UNSUBSCRIBE_UNAVAILABLE", "Belum tersedia."),
      ),
    );
    renderApp(`/berhenti-langganan/${TOKEN}`);
    expect(
      await screen.findByText(/Layanan berhenti berlangganan sedang tidak tersedia/),
    ).toBeInTheDocument();
  });
});
