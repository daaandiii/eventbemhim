import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { HttpResponse, http } from "msw/http";
import { createMemoryRouter, RouterProvider } from "react-router";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { authStore } from "@/auth/store";
import { filenameFromDisposition } from "@/features/panel/participants/api";
import { paymentMethodLabel } from "@/features/panel/participants/format";
import type { OrgEvent, Participant360, ParticipantRow } from "@/features/panel/types";
import { resetPanelPesertaMock } from "@/mocks/2b/panel-peserta";
import { server } from "@/mocks/server";
import { panelRoutes } from "@/pages/panel/routes";

const ORG = "11111111-1111-4111-8111-111111111111";
const EVENT = "22222222-2222-4222-8222-222222222222";
const USER = "33333333-3333-4333-8333-333333333333";
const REG = "44444444-4444-4444-8444-444444444444";

const api = (path: string) => `*/api/v1${path}`;

function event(over: Partial<OrgEvent> = {}): OrgEvent {
  return {
    id: EVENT,
    org: { id: ORG, slug: "bem-unipi", name: "BEM UNIPI", short_code: "BEM" },
    slug: "seminar-nasional-bem",
    title: "Seminar Nasional Kepemimpinan",
    status: "published",
    starts_at: "2026-10-24T01:00:00Z",
    ends_at: "2026-10-24T10:00:00Z",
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
    ...over,
  };
}

function row(over: Partial<ParticipantRow> = {}): ParticipantRow {
  return {
    registration_id: REG,
    user_id: USER,
    full_name: "Peserta Demo",
    email_masked: "p***@example.com",
    status: "confirmed",
    journey: {
      code: "ticket_issued",
      flags: ["ready_to_scan"],
      reason: null,
      next_action: { kind: "show_ticket", deadline_at: null },
    },
    certificate_name: "Peserta Demo",
    checked_in_at: null,
    registered_at: "2026-10-15T00:00:00Z",
    ...over,
  } as ParticipantRow;
}

function baseHandlers(ev: OrgEvent = event()) {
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
    http.get(api(`/orgs/${ORG}/events/${EVENT}`), () => HttpResponse.json(ev)),
    http.get(api(`/orgs/${ORG}/events/${EVENT}/attendance-summary`), () =>
      HttpResponse.json({
        event_id: EVENT,
        event_status: "published",
        confirmed: 10,
        attended: 7,
        not_attended: 3,
        rejections: 0,
        tickets_unsynced: 0,
        certificates: 0,
        last_scan_at: null,
        by_entry_method: {},
        generated_at: "2026-10-17T02:15:00Z",
      }),
    ),
  ];
}

function listHandler(items: ParticipantRow[], seen?: URLSearchParams[]) {
  return http.get(api(`/orgs/${ORG}/events/${EVENT}/participants`), ({ request }) => {
    seen?.push(new URL(request.url).searchParams);
    return HttpResponse.json({ items, pagination: { next_cursor: null, limit: 50 } });
  });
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
    </QueryClientProvider>,
  );
}

beforeAll(async () => {
  await Promise.all([
    import("@/pages/panel/PanelLayout"),
    import("@/pages/panel/EventLayout"),
    import("@/pages/panel/Participants"),
    import("@/pages/panel/Attendance"),
    import("@/pages/panel/Participant360"),
  ]);
}, 30_000);

beforeEach(() => {
  authStore.reset({ status: "authenticated", token: "token-uji", expiresAt: Date.now() + 600_000 });
  resetPanelPesertaMock();
  server.use(...baseHandlers());
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("helper", () => {
  it("nama berkas dari Content-Disposition dan label metode manual", () => {
    expect(filenameFromDisposition('attachment; filename="peserta-a-20261017-0900.csv"')).toBe(
      "peserta-a-20261017-0900.csv",
    );
    expect(filenameFromDisposition("attachment; filename*=UTF-8''peserta%20b.csv")).toBe(
      "peserta b.csv",
    );
    expect(filenameFromDisposition(null)).toBeNull();
    expect(paymentMethodLabel("MANUAL_CASH")).toBe("Tunai");
    expect(paymentMethodLabel("MANUAL_TRANSFER")).toBe("Transfer (manual)");
    expect(paymentMethodLabel("QRIS")).toBe("QRIS");
  });
});

describe("daftar peserta", () => {
  it("filter kehadiran dikirim sebagai attendance dan petunjuk pencarian tampil", async () => {
    const seen: URLSearchParams[] = [];
    server.use(listHandler([row()], seen));
    renderPanel(`/panel/${ORG}/events/${EVENT}/peserta`);
    expect((await screen.findAllByText("p***@example.com")).length).toBeGreaterThan(0);
    const search = screen.getByLabelText("Cari peserta");
    expect(search).toHaveAccessibleDescription(/Kode tiket harus 8 karakter utuh/);
    fireEvent.change(screen.getByLabelText("Kehadiran"), { target: { value: "present" } });
    await waitFor(() => expect(seen.some((s) => s.get("attendance") === "present")).toBe(true));
    fireEvent.change(search, { target: { value: "K7M2-QX9A" } });
    fireEvent.click(screen.getByRole("button", { name: "Terapkan filter" }));
    await waitFor(() => expect(seen.some((s) => s.get("q") === "K7M2-QX9A")).toBe(true));
  });

  it("unduh CSV memakai Bearer, filter layar, dan nama berkas server", async () => {
    let auth = "";
    let query: URLSearchParams | null = null;
    server.use(
      listHandler([row()]),
      http.get(api(`/orgs/${ORG}/events/${EVENT}/participants/export`), ({ request }) => {
        auth = request.headers.get("Authorization") ?? "";
        query = new URL(request.url).searchParams;
        return new HttpResponse("﻿No,Nama\r\n", {
          headers: {
            "Content-Type": "text/csv",
            "Content-Disposition": 'attachment; filename="peserta-seminar-20261017-0900.csv"',
          },
        });
      }),
    );
    const createUrl = vi.fn(() => "blob:uji");
    Object.defineProperty(URL, "createObjectURL", { value: createUrl, configurable: true });
    Object.defineProperty(URL, "revokeObjectURL", { value: vi.fn(), configurable: true });
    const names: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      names.push(this.download);
    });
    renderPanel(`/panel/${ORG}/events/${EVENT}/peserta`);
    await screen.findAllByText("p***@example.com");
    fireEvent.change(screen.getByLabelText("Status pendaftaran"), {
      target: { value: "confirmed" },
    });
    fireEvent.change(screen.getByLabelText("Kehadiran"), { target: { value: "none" } });
    fireEvent.click(screen.getByRole("button", { name: "Unduh CSV" }));
    await waitFor(() => expect(names).toEqual(["peserta-seminar-20261017-0900.csv"]));
    expect(auth).toBe("Bearer token-uji");
    const q = query as unknown as URLSearchParams;
    expect(q.get("status")).toBe("confirmed");
    expect(q.get("attended")).toBe("false");
    expect(q.get("format")).toBe("csv");
    expect(createUrl).toHaveBeenCalled();
  });

  it("ekspor gagal: 500 audit dan 422 EXPORT_TOO_LARGE punya salinan", async () => {
    let status = 500;
    server.use(
      listHandler([row()]),
      http.get(api(`/orgs/${ORG}/events/${EVENT}/participants/export`), () =>
        status === 500
          ? HttpResponse.json({ code: "INTERNAL" }, { status: 500 })
          : HttpResponse.json(
              { code: "EXPORT_TOO_LARGE", detail: "Lebih dari 50.000 baris. Persempit filter." },
              { status: 422 },
            ),
      ),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}/peserta`);
    await screen.findAllByText("p***@example.com");
    fireEvent.click(screen.getByRole("button", { name: "Unduh CSV" }));
    expect(await screen.findByText("Ekspor gagal dicatat. Silakan coba lagi.")).toBeInTheDocument();
    status = 422;
    fireEvent.click(screen.getByRole("button", { name: "Unduh JSON" }));
    expect(
      await screen.findByText("Lebih dari 50.000 baris. Persempit filter."),
    ).toBeInTheDocument();
  });

  it("cetak daftar hadir memuat ekspor JSON peserta lunas dengan kolom tanda tangan", async () => {
    let query: URLSearchParams | null = null;
    server.use(
      listHandler([row()]),
      http.get(api(`/orgs/${ORG}/events/${EVENT}/participants/export`), ({ request }) => {
        query = new URL(request.url).searchParams;
        return HttpResponse.json({
          event: {
            id: EVENT,
            title: "Seminar Nasional Kepemimpinan",
            starts_at: "2026-10-24T01:00:00Z",
            ends_at: "2026-10-24T05:00:00Z",
            requires_npm: true,
          },
          npm_included: true,
          generated_at: "2026-10-17T02:00:00Z",
          items: [
            {
              no: 1,
              registration_id: REG,
              name: "Ayu Lestari",
              npm: "2210001",
              status: "confirmed",
              short_code: "K7M2QX9A",
              is_free: false,
              payment_method: "QRIS",
              registered_at: "2026-10-10T03:00:00Z",
              attended: false,
              checked_in_at: null,
              entry_method: null,
              certificate_serial: null,
              certificate_revoked: false,
            },
          ],
        });
      }),
    );
    const print = vi.fn();
    vi.spyOn(window, "print").mockImplementation(print);
    renderPanel(`/panel/${ORG}/events/${EVENT}/peserta`);
    await screen.findAllByText("p***@example.com");
    fireEvent.click(screen.getByRole("button", { name: "Cetak daftar hadir" }));
    const preview = (await screen.findByRole("heading", { name: "Pratinjau daftar hadir" }))
      .parentElement?.parentElement as HTMLElement;
    const table = await within(preview).findByRole("table");
    expect(within(table).getByRole("columnheader", { name: "Tanda tangan" })).toBeInTheDocument();
    expect(within(table).getByRole("columnheader", { name: "NPM" })).toBeInTheDocument();
    expect(within(table).getByText("Ayu Lestari")).toBeInTheDocument();
    // Kode tiket = kredensial gerbang, tidak dicetak di lembar yang berpindah tangan.
    expect(within(table).queryByText("K7M2QX9A")).not.toBeInTheDocument();
    expect(within(table).queryByRole("columnheader", { name: "Kode tiket" })).toBeNull();
    const q = query as unknown as URLSearchParams;
    expect(q.get("format")).toBe("json");
    expect(q.get("status")).toBe("confirmed");
    // Salinan cetak dipasang langsung di body.
    expect(document.body.querySelector(".pp-print-root")).not.toBeNull();
    fireEvent.click(within(preview).getByRole("button", { name: "Cetak" }));
    expect(print).toHaveBeenCalled();
  });

  it("pembayaran manual dari daftar: validasi, body, dan peringatan kode bayar dibatalkan", async () => {
    let body: unknown;
    server.use(
      listHandler([row({ status: "pending_payment" })]),
      http.post(api(`/orgs/${ORG}/registrations/${REG}/manual-payment`), async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(
          {
            payment_id: "pay-1",
            merchant_ref: "EBH-M-1",
            registration_id: REG,
            registration_status: "confirmed",
            method: "MANUAL_TRANSFER",
            amount_idr: 25000,
            paid_at: "2026-10-17T02:00:00Z",
            superseded_attempts: 1,
            warning: "Kode bayar Tripay peserta yang masih aktif sudah dibatalkan di sistem.",
          },
          { status: 201 },
        );
      }),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}/peserta`);
    const buttons = await screen.findAllByRole("button", {
      name: "Catat pembayaran manual: Peserta Demo",
    });
    fireEvent.click(buttons[0] as HTMLElement);
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Catat pembayaran" }));
    expect(
      within(dialog).getByText("Isi bukti pembayaran 3 sampai 100 karakter."),
    ).toBeInTheDocument();
    expect(body).toBeUndefined();
    fireEvent.click(within(dialog).getByLabelText("Transfer ke panitia"));
    fireEvent.change(within(dialog).getByLabelText("Bukti pembayaran"), {
      target: { value: "  TRF   0917 " },
    });
    fireEvent.change(within(dialog).getByLabelText("Catatan"), {
      target: { value: "Diterima bendahara" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Catat pembayaran" }));
    await waitFor(() =>
      expect(body).toEqual({ method: "transfer", proof: "TRF 0917", note: "Diterima bendahara" }),
    );
    expect(await within(dialog).findByText("Pembayaran tercatat")).toBeInTheDocument();
    expect(within(dialog).getByText(/Transfer \(manual\) sebesar/)).toBeInTheDocument();
    expect(
      within(dialog).getByText(/Kode bayar Tripay peserta yang masih aktif sudah dibatalkan/),
    ).toBeInTheDocument();
  });

  it("pembayaran manual 409 REGISTRATION_NOT_PENDING memakai salinan panitia", async () => {
    server.use(
      listHandler([row({ status: "pending_payment" })]),
      http.post(api(`/orgs/${ORG}/registrations/${REG}/manual-payment`), () =>
        HttpResponse.json({ code: "REGISTRATION_NOT_PENDING", detail: "x" }, { status: 409 }),
      ),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}/peserta`);
    const buttons = await screen.findAllByRole("button", {
      name: "Catat pembayaran manual: Peserta Demo",
    });
    fireEvent.click(buttons[0] as HTMLElement);
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByLabelText("Bukti pembayaran"), {
      target: { value: "KW-001" },
    });
    fireEvent.change(within(dialog).getByLabelText("Catatan"), { target: { value: "Tunai" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Catat pembayaran" }));
    expect(
      await within(dialog).findByText(/Pendaftaran ini tidak sedang menunggu pembayaran/),
    ).toBeInTheDocument();
  });

  it("event gratis tidak menampilkan tombol pembayaran manual", async () => {
    server.use(
      ...baseHandlers(event({ is_free: true, price_idr: 0 })),
      listHandler([row({ status: "pending_payment" })]),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}/peserta`);
    await screen.findAllByText("p***@example.com");
    expect(screen.queryByRole("button", { name: /Catat pembayaran manual/ })).toBeNull();
  });
});

function p360(
  over: { status?: string; amount?: number; payments?: unknown[] } = {},
): Participant360 {
  return {
    user: {
      id: USER,
      full_name: "Peserta Demo",
      email_masked: "p***@example.com",
      npm_masked: null,
    },
    registrations: [
      {
        registration: {
          id: REG,
          event: {
            id: EVENT,
            slug: "seminar-nasional-bem",
            title: "Seminar Nasional Kepemimpinan",
            starts_at: "2026-10-24T01:00:00Z",
            ends_at: "2026-10-24T10:00:00Z",
            status: "published",
          },
          status: (over.status ?? "confirmed") as "confirmed",
          amount_idr: over.amount ?? 25000,
          certificate_name: null,
          journey: {
            code: "ticket_issued",
            flags: [],
            reason: null,
            next_action: { kind: "none", deadline_at: null },
          },
          ticket: null,
          certificate: null,
          created_at: "2026-10-15T00:00:00Z",
        },
        payments: (over.payments ?? [
          {
            id: "pay-9",
            status: "PAID",
            method: "MANUAL_CASH",
            amount_idr: 25000,
            total_idr: 25000,
            merchant_ref: "EBH-M-9",
            expires_at: null,
            paid_at: "2026-10-15T00:05:00Z",
            simulated: false,
            created_at: "2026-10-15T00:01:00Z",
          },
        ]) as Participant360["registrations"][number]["payments"],
        attendance: null,
      },
    ],
    timeline: [],
    generated_at: "2026-10-17T02:20:00Z",
  } as Participant360;
}

describe("view 360", () => {
  it("status email, kirim ulang 202 dengan sisa kuota, kuitansi, dan label Tunai", async () => {
    let posted = 0;
    server.use(
      http.get(api(`/orgs/${ORG}/participants/${USER}/360`), () => HttpResponse.json(p360())),
      http.post(api(`/orgs/${ORG}/registrations/${REG}/emails/ticket/resend`), () => {
        posted += 1;
        return HttpResponse.json(
          { status: "queued", resend_id: "r", used_24h: 1, remaining_24h: 2 },
          { status: 202 },
        );
      }),
    );
    renderPanel(`/panel/${ORG}/peserta/${USER}`);
    expect(await screen.findByText("Email tiket")).toBeInTheDocument();
    expect(screen.getByText("Belum ada sertifikat")).toBeInTheDocument();
    expect(screen.getByText("Sertifikat terbit setelah event ditutup.")).toBeInTheDocument();
    expect(screen.getByText(/^Lunas Tunai, Rp/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Lihat kuitansi" })).toHaveAttribute(
      "href",
      `/panel/${ORG}/pembayaran/pay-9/kuitansi`,
    );
    expect(screen.getByText("0 dari 3 kali dalam 24 jam")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Kirim ulang email tiket" }));
    expect(
      await screen.findByText("Masuk antrean. Terpakai 1 kali, sisa 2 kali dalam 24 jam."),
    ).toBeInTheDocument();
    expect(posted).toBe(1);
  });

  it("kirim ulang tidak tersedia: tombol nonaktif dengan alasan, state tak dikenal netral", async () => {
    server.use(
      http.get(api(`/orgs/${ORG}/participants/${USER}/360`), () => HttpResponse.json(p360())),
      http.get(api(`/orgs/${ORG}/registrations/${REG}/emails`), () =>
        HttpResponse.json({
          registration_id: REG,
          ticket: {
            state: "suppressed",
            label: "Tidak dikirim",
            level: "warning",
            last_at: null,
            sent_at: null,
            hint: "Alamat belum diizinkan.",
          },
          certificate: {
            state: "brand_new_state",
            label: "Status baru",
            level: "info",
            last_at: null,
            sent_at: null,
          },
          ticket_resend: {
            allowed: false,
            code: "RESEND_TOO_SOON",
            reason: "Tunggu jeda 2 menit.",
            limit_24h: 3,
            used_24h: 2,
            next_allowed_at: "2026-10-17T02:30:00Z",
          },
          items: [],
          generated_at: "2026-10-17T02:20:00Z",
        }),
      ),
    );
    renderPanel(`/panel/${ORG}/peserta/${USER}`);
    const button = await screen.findByRole("button", { name: "Kirim ulang email tiket" });
    expect(button).toBeDisabled();
    expect(screen.getByText(/Tunggu jeda 2 menit\. Bisa dikirim ulang lagi/)).toBeInTheDocument();
    expect(screen.getByText("Status baru")).toBeInTheDocument();
    expect(screen.getByText("Alamat belum diizinkan.")).toBeInTheDocument();
  });

  it("kirim ulang 409 dan 429 menampilkan salinan dan sisa waktu", async () => {
    let code = "EMAIL_IN_PROGRESS";
    server.use(
      http.get(api(`/orgs/${ORG}/participants/${USER}/360`), () => HttpResponse.json(p360())),
      http.post(api(`/orgs/${ORG}/registrations/${REG}/emails/ticket/resend`), () =>
        code === "RESEND_LIMIT"
          ? HttpResponse.json(
              { code, detail: "Batas." },
              { status: 429, headers: { "Retry-After": "120" } },
            )
          : HttpResponse.json({ code, detail: "x" }, { status: 409 }),
      ),
    );
    renderPanel(`/panel/${ORG}/peserta/${USER}`);
    const button = await screen.findByRole("button", { name: "Kirim ulang email tiket" });
    fireEvent.click(button);
    expect(
      await screen.findByText(/Email tiket masih dalam antrean pengiriman/),
    ).toBeInTheDocument();
    code = "RESEND_LIMIT";
    await waitFor(() => expect(button).not.toBeDisabled());
    fireEvent.click(button);
    expect(
      await screen.findByText(
        "Batas kirim ulang tercapai: 3 kali per tiket dalam 24 jam. Coba lagi dalam 2 menit.",
      ),
    ).toBeInTheDocument();
  });

  it("pendaftaran menunggu bayar menampilkan tombol pembayaran manual, tanpa kuitansi", async () => {
    server.use(
      http.get(api(`/orgs/${ORG}/participants/${USER}/360`), () =>
        HttpResponse.json(
          p360({
            status: "pending_payment",
            payments: [
              {
                id: "pay-u",
                status: "UNPAID",
                method: "QRIS",
                amount_idr: 25000,
                total_idr: 25750,
                merchant_ref: "EBH-U",
                expires_at: "2026-10-17T05:00:00Z",
                paid_at: null,
                simulated: true,
                created_at: "2026-10-17T01:00:00Z",
              },
            ],
          }),
        ),
      ),
    );
    renderPanel(`/panel/${ORG}/peserta/${USER}`);
    const btn = await screen.findByRole("button", { name: "Catat pembayaran manual" });
    expect(screen.queryByRole("link", { name: "Lihat kuitansi" })).toBeNull();
    fireEvent.click(btn);
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/langsung dari Peserta Demo/)).toBeInTheDocument();
  });
});

describe("pendaftaran di tempat", () => {
  async function openWalkin() {
    renderPanel(`/panel/${ORG}/events/${EVENT}/kehadiran`);
    fireEvent.click(await screen.findByRole("button", { name: "Daftarkan peserta di tempat" }));
    return screen.findByRole("dialog");
  }

  it("validasi lokal: identitas, privasi, dan pembayaran event berbayar (usia diputuskan server)", async () => {
    server.use(listHandler([]));
    const dialog = await openWalkin();
    fireEvent.click(within(dialog).getByRole("button", { name: "Daftarkan peserta" }));
    const summary = await within(dialog).findByRole("alert");
    expect(within(summary).getByText("Isi email atau NPM peserta.")).toBeInTheDocument();
    expect(
      within(summary).getByText(
        "Tunjukkan Pemberitahuan Privasi kepada peserta lalu centang kotak ini.",
      ),
    ).toBeInTheDocument();
    expect(within(summary).queryByText("Pastikan usia peserta lalu centang kotak ini.")).toBeNull();
    expect(
      within(summary).getByText("Isi bukti pembayaran 3 sampai 100 karakter."),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByRole("link", { name: /Buka Pemberitahuan Privasi/ }),
    ).toHaveAttribute("href", "/privasi");
  });

  it("akun tamu dibuat: body WalkinCreate lengkap dan langkah berikutnya", async () => {
    let body: Record<string, unknown> | undefined;
    server.use(
      listHandler([]),
      http.post(api(`/orgs/${ORG}/events/${EVENT}/walkins`), async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(
          {
            account: "guest_created",
            user_id: USER,
            participant_name: "Citra Dewi",
            email_masked: "ci***@kampus.ac.id",
            registration_id: REG,
            payment: {
              payment_id: "pay-w",
              merchant_ref: "EBH-W",
              registration_id: REG,
              registration_status: "confirmed",
              method: "MANUAL_CASH",
              amount_idr: 25000,
              paid_at: "2026-10-17T02:00:00Z",
              superseded_attempts: 0,
            },
            registration: { id: REG, status: "confirmed" },
          },
          { status: 201 },
        );
      }),
    );
    const dialog = await openWalkin();
    fireEvent.change(within(dialog).getByLabelText(/Email peserta/), {
      target: { value: "citra@kampus.ac.id" },
    });
    fireEvent.change(within(dialog).getByLabelText(/Nama lengkap/), {
      target: { value: "Citra  Dewi" },
    });
    fireEvent.change(within(dialog).getByLabelText("Bukti pembayaran"), {
      target: { value: "KW-17" },
    });
    fireEvent.change(within(dialog).getByLabelText("Catatan"), { target: { value: "Meja 1" } });
    fireEvent.click(within(dialog).getByLabelText(/minimal 18 tahun/));
    fireEvent.click(within(dialog).getByLabelText(/Pemberitahuan Privasi versi 1\.0/));
    fireEvent.click(within(dialog).getByRole("button", { name: "Daftarkan peserta" }));
    expect(
      await within(dialog).findByText(
        "Akun tamu dibuat. Peserta dapat mengaktifkannya lewat Lupa kata sandi dengan email yang sama.",
      ),
    ).toBeInTheDocument();
    expect(body).toEqual({
      privacy_notice_version: "1.0",
      email: "citra@kampus.ac.id",
      full_name: "Citra Dewi",
      adult_confirmed: true,
      payment: { method: "cash", proof: "KW-17", note: "Meja 1" },
    });
    expect(within(dialog).getByText("ci***@kampus.ac.id")).toBeInTheDocument();
    expect(within(dialog).getByText(/Catat kehadiran lewat Check-in manual/)).toBeInTheDocument();
    expect(within(dialog).getByRole("link", { name: "Lihat 360 peserta" })).toHaveAttribute(
      "href",
      `/panel/${ORG}/peserta/${USER}`,
    );
  });

  it("galat walk-in: 409 ACCOUNT_UNVERIFIED dan 429 RATE_LIMITED memakai salinan", async () => {
    let status = 409;
    server.use(
      ...baseHandlers(event({ is_free: true, price_idr: 0, allow_minors: true })),
      listHandler([]),
      http.post(api(`/orgs/${ORG}/events/${EVENT}/walkins`), () =>
        status === 409
          ? HttpResponse.json({ code: "ACCOUNT_UNVERIFIED", detail: "x" }, { status: 409 })
          : HttpResponse.json(
              { code: "RATE_LIMITED", detail: "x" },
              { status: 429, headers: { "Retry-After": "30" } },
            ),
      ),
    );
    const dialog = await openWalkin();
    expect(within(dialog).queryByLabelText("Bukti pembayaran")).toBeNull();
    expect(within(dialog).queryByLabelText(/minimal 18 tahun/)).toBeNull();
    fireEvent.change(within(dialog).getByLabelText(/Email peserta/), {
      target: { value: "andi@example.com" },
    });
    fireEvent.click(within(dialog).getByLabelText(/Pemberitahuan Privasi versi 1\.0/));
    fireEvent.click(within(dialog).getByRole("button", { name: "Daftarkan peserta" }));
    expect(
      await within(dialog).findByText(/sudah terdaftar tetapi belum diverifikasi/),
    ).toBeInTheDocument();
    status = 429;
    fireEvent.click(within(dialog).getByRole("button", { name: "Daftarkan peserta" }));
    expect(
      await within(dialog).findByText(
        "Terlalu banyak pendaftaran di tempat dalam satu menit. Coba lagi dalam 30 detik.",
      ),
    ).toBeInTheDocument();
  });

  it("versi pemberitahuan privasi diambil dari Me, bukan konstanta bundel", async () => {
    let body: Record<string, unknown> | undefined;
    // Me dari login/refresh memuat versi pemberitahuan aktif di server.
    authStore.reset({
      status: "authenticated",
      token: "token-uji",
      expiresAt: Date.now() + 600_000,
      user: { id: "u1", active_privacy_notice_version: "1.1" } as NonNullable<
        ReturnType<typeof authStore.getState>["user"]
      >,
    });
    server.use(
      ...baseHandlers(event({ is_free: true, price_idr: 0, allow_minors: true })),
      listHandler([]),
      http.post(api(`/orgs/${ORG}/events/${EVENT}/walkins`), async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ code: "ALREADY_REGISTERED", detail: "x" }, { status: 409 });
      }),
    );
    const dialog = await openWalkin();
    fireEvent.change(within(dialog).getByLabelText(/Email peserta/), {
      target: { value: "andi@kampus.ac.id" },
    });
    fireEvent.click(await within(dialog).findByLabelText(/Pemberitahuan Privasi versi 1\.1/));
    fireEvent.click(within(dialog).getByRole("button", { name: "Daftarkan peserta" }));
    expect(
      await within(dialog).findByText(/sudah terdaftar dan terkonfirmasi/),
    ).toBeInTheDocument();
    expect(body?.privacy_notice_version).toBe("1.1");
  });

  it("akun peserta yang sudah ada: 409 ACCOUNT_SELF_SERVICE, NPM kosong tidak diblokir klien", async () => {
    server.use(
      ...baseHandlers(
        event({ is_free: true, price_idr: 0, allow_minors: true, requires_npm: true }),
      ),
      listHandler([]),
    );
    const dialog = await openWalkin();
    fireEvent.change(within(dialog).getByLabelText(/Email peserta/), {
      target: { value: "peserta@example.com" },
    });
    fireEvent.click(within(dialog).getByLabelText(/Pemberitahuan Privasi versi/));
    fireEvent.click(within(dialog).getByRole("button", { name: "Daftarkan peserta" }));
    expect(
      await within(dialog).findByText(/sudah terdaftar sebagai akun peserta/),
    ).toBeInTheDocument();
  });

  it("200: pendaftaran online menunggu bayar dikonfirmasi lewat pembayaran manual", async () => {
    server.use(
      listHandler([]),
      http.post(api(`/orgs/${ORG}/events/${EVENT}/walkins`), () =>
        HttpResponse.json(
          {
            account: "existing",
            user_id: USER,
            participant_name: "Peserta Demo",
            email_masked: "p***@example.com",
            registration_id: REG,
            payment: null,
            registration: { status: "confirmed" },
            warning: "Kode bayar Tripay lama dibatalkan.",
          },
          { status: 200 },
        ),
      ),
    );
    const dialog = await openWalkin();
    fireEvent.change(within(dialog).getByLabelText(/Email peserta/), {
      target: { value: "peserta@example.com" },
    });
    fireEvent.change(within(dialog).getByLabelText("Bukti pembayaran"), {
      target: { value: "KW-18" },
    });
    fireEvent.change(within(dialog).getByLabelText("Catatan"), { target: { value: "Meja 2" } });
    fireEvent.click(within(dialog).getByLabelText(/minimal 18 tahun/));
    fireEvent.click(within(dialog).getByLabelText(/Pemberitahuan Privasi versi 1\.0/));
    fireEvent.click(within(dialog).getByRole("button", { name: "Daftarkan peserta" }));
    expect(
      await within(dialog).findByText(/kini terkonfirmasi lewat pembayaran manual/),
    ).toBeInTheDocument();
    expect(within(dialog).getByText("Kode bayar Tripay lama dibatalkan.")).toBeInTheDocument();
  });
});
