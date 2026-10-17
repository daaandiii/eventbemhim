import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { HttpResponse, http } from "msw/http";
import { createMemoryRouter, RouterProvider } from "react-router";
import { beforeAll, beforeEach, describe, expect, it } from "vitest";
import { authStore } from "@/auth/store";
import type {
  AttendanceSummary,
  CloseInfo,
  DashboardSummary,
  OrgEvent,
  Participant360,
} from "@/features/panel/types";
import { server } from "@/mocks/server";
import { panelRoutes } from "@/pages/panel/routes";

const ORG = "11111111-1111-4111-8111-111111111111";
const EVENT = "22222222-2222-4222-8222-222222222222";
const USER = "33333333-3333-4333-8333-333333333333";

const orgRef = { id: ORG, slug: "bem-unipi", name: "BEM UNIPI", short_code: "BEM" };

function me(memberships = [{ org_id: ORG, org_slug: "bem-unipi", org_name: "BEM UNIPI" }]) {
  return {
    id: "u1",
    email: "panitia.bem@example.com",
    full_name: "Panitia BEM Demo",
    is_admin: false,
    is_demo: true,
    memberships: memberships.map((m) => ({ ...m, added_at: "2026-10-01T00:00:00Z" })),
  };
}

function event(over: Partial<OrgEvent> = {}): OrgEvent {
  return {
    id: EVENT,
    org: orgRef,
    slug: "seminar-nasional-bem",
    title: "Seminar Nasional Kepemimpinan",
    status: "published",
    starts_at: "2026-10-17T01:00:00Z",
    ends_at: "2026-10-17T10:00:00Z",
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

function summary(over: Partial<AttendanceSummary> = {}): AttendanceSummary {
  return {
    event_id: EVENT,
    event_status: "published",
    confirmed: 10,
    attended: 7,
    not_attended: 3,
    rejections: 1,
    tickets_unsynced: 0,
    certificates: 0,
    last_scan_at: "2026-10-17T02:12:00Z",
    by_entry_method: { qr: 6, manual: 1 },
    generated_at: "2026-10-17T02:15:00Z",
    ...over,
  };
}

const api = (path: string) => `*/api/v1${path}`;

function baseHandlers() {
  return [
    http.get(api("/me"), () => HttpResponse.json(me())),
    http.post(api(`/orgs/${ORG}/stream/ticket`), () =>
      HttpResponse.json({ code: "STREAM_UNAVAILABLE" }, { status: 503 }),
    ),
    http.get(api(`/orgs/${ORG}/events/${EVENT}`), () => HttpResponse.json(event())),
    http.get(api(`/orgs/${ORG}/events/${EVENT}/attendance-summary`), () =>
      HttpResponse.json(summary()),
    ),
  ];
}

function renderPanel(path: string) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity }, mutations: { retry: false } },
  });
  const router = createMemoryRouter(
    [
      { path: "/panel", children: panelRoutes },
      { path: "/login", element: <h1>Masuk</h1> },
    ],
    { initialEntries: [path] },
  );
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return { router };
}

// Muat semua chunk lazy panel sekali agar tes pertama tidak kalah balapan dengan transform modul.
beforeAll(async () => {
  await Promise.all([
    import("@/pages/panel/OrgPicker"),
    import("@/pages/panel/PanelLayout"),
    import("@/pages/panel/Dashboard"),
    import("@/pages/panel/Events"),
    import("@/pages/panel/EventLayout"),
    import("@/pages/panel/EventOverview"),
    import("@/pages/panel/Participants"),
    import("@/pages/panel/Gates"),
    import("@/pages/panel/Attendance"),
    import("@/pages/panel/Participant360"),
    import("@/pages/panel/Funds"),
    import("@/pages/panel/Refunds"),
    import("@/pages/panel/Audit"),
  ]);
}, 30_000);

beforeEach(() => {
  authStore.reset({ status: "authenticated", token: "token-uji", expiresAt: Date.now() + 600_000 });
  server.use(...baseHandlers());
});

describe("panel panitia", () => {
  it("tamu dialihkan ke /login dengan next", async () => {
    authStore.reset({ status: "anonymous" });
    const { router } = renderPanel(`/panel/${ORG}`);
    expect(
      await screen.findByRole("heading", { name: "Masuk" }, { timeout: 5000 }),
    ).toBeInTheDocument();
    expect(router.state.location.search).toContain(encodeURIComponent(`/panel/${ORG}`));
  });

  it("pemilih org menampilkan semua keanggotaan", async () => {
    const two = me([
      { org_id: ORG, org_slug: "bem-unipi", org_name: "BEM UNIPI" },
      { org_id: "44444444-4444-4444-8444-444444444444", org_slug: "hima-ti", org_name: "HIMA TI" },
    ]);
    server.use(http.get(api("/me"), () => HttpResponse.json(two)));
    renderPanel("/panel");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Pilih penyelenggara" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /BEM UNIPI/ })).toHaveAttribute(
      "href",
      `/panel/${ORG}`,
    );
    expect(screen.getByRole("link", { name: /HIMA TI/ })).toBeInTheDocument();
  });

  it("dashboard: KPI, funnel kumulatif, penghitung hadir dari attendance-summary", async () => {
    const dash: DashboardSummary = {
      org: orgRef,
      events_active: 2,
      registrations_total: 20,
      confirmed_total: 10,
      checked_in_total: 7,
      certificates_total: 0,
      revenue_net_idr: 250000,
      funnel: [
        { milestone: "registered", count: 20 },
        { milestone: "paid", count: 10 },
        { milestone: "ticket_issued", count: 10 },
        { milestone: "checked_in", count: 7 },
        { milestone: "certificate_issued", count: 0 },
      ],
      upcoming_events: [event()],
      stuck: [
        { stage: "payment_hold_lapsed", count: 0 },
        { stage: "pass_unsynced", count: 2 },
      ],
    };
    server.use(http.get(api(`/orgs/${ORG}/dashboard`), () => HttpResponse.json(dash)));
    renderPanel(`/panel/${ORG}`);
    expect(await screen.findByRole("heading", { level: 1, name: "BEM UNIPI" })).toBeInTheDocument();
    expect(screen.getByText("Berapa pendaftar yang sampai ke tiap tahap?")).toBeInTheDocument();
    expect(screen.getAllByText("10 (50%)").length).toBeGreaterThan(0);
    expect(screen.getAllByText("7 (35%)").length).toBeGreaterThan(0);
    expect(screen.getByText("2 tiket belum tersinkron ke absensi")).toBeInTheDocument();
    expect(screen.getAllByText("Data contoh").length).toBeGreaterThan(0);
    // Penghitung hadir langsung membaca attendance-summary (bukan increment klien).
    expect(await screen.findByText("dari 10 peserta lunas")).toBeInTheDocument();
    expect(screen.getByText("Rp250.000")).toBeInTheDocument();
  });

  it("gerbang: buat perangkat menampilkan QR, kode 8 karakter, dan tautan pasang", async () => {
    let body: unknown;
    server.use(
      http.get(api(`/orgs/${ORG}/events/${EVENT}/gates`), () => HttpResponse.json({ items: [] })),
      http.get(api(`/orgs/${ORG}/events/${EVENT}/gates/scans`), () =>
        HttpResponse.json({
          items: [
            {
              scan_id: "s1",
              ticket_ref: "t1",
              event_ref: EVENT,
              device_id: "d0",
              device_label: "Gerbang utara",
              result: "VALID",
              reason: null,
              entry_method: "qr",
              scanned_at: "2026-10-17T02:12:00Z",
              received_at: "2026-10-17T02:12:01Z",
            },
          ],
        }),
      ),
      http.post(api(`/orgs/${ORG}/events/${EVENT}/gates`), async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(
          {
            device: {
              id: "d1",
              event_ref: EVENT,
              label: "Gerbang selatan",
              status: "pending_enroll",
              valid_from: "2026-10-17T00:00:00Z",
              valid_until: "2026-10-17T11:00:00Z",
              revoked_at: null,
              last_seen_at: null,
              created_at: "2026-10-17T02:00:00Z",
            },
            enroll_token: "tok123",
            enroll_code: "ABCD2345",
            enroll_expires_at: "2026-10-17T02:15:00Z",
            enroll_url: "http://127.0.0.1:3017/absensi/pasang#t=tok123",
          },
          { status: 201 },
        );
      }),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}/gerbang`);
    expect(await screen.findByText("Belum ada perangkat untuk event ini.")).toBeInTheDocument();
    expect(await screen.findByText("Gerbang utara")).toBeInTheDocument();
    expect(screen.getByText("Valid")).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Pemindaian terbaru, sumber: Absensi" }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Tambah perangkat" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByLabelText("Label perangkat"), {
      target: { value: "Gerbang selatan" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Tambah perangkat" }));

    expect(await screen.findByTestId("enroll-code")).toHaveTextContent("ABCD2345");
    expect(body).toEqual({ label: "Gerbang selatan" });
    const link = screen.getByRole("link", {
      name: "http://127.0.0.1:3017/absensi/pasang#t=tok123",
    });
    expect(link).toHaveAttribute("href", "http://127.0.0.1:3017/absensi/pasang#t=tok123");
    expect(screen.getByRole("dialog").querySelector("svg")).not.toBeNull();
  });

  it("tutup event: GET info, dialog informatif, lalu POST close", async () => {
    const info: CloseInfo = {
      event_id: EVENT,
      status: "published",
      closed_at: null,
      ends_at: "2026-10-17T10:00:00Z",
      auto_close_at: "2026-10-17T11:00:00Z",
      attended: 8,
      absent: 2,
      names_to_check: 1,
      tickets_unsynced: 0,
      certificates_issued: 0,
      messages: [],
    };
    let closed = false;
    server.use(
      http.get(api(`/orgs/${ORG}/events/${EVENT}/close`), () => HttpResponse.json(info)),
      http.post(api(`/orgs/${ORG}/events/${EVENT}/close`), () => {
        closed = true;
        return HttpResponse.json({ ...info, status: "closed", closed_at: "2026-10-17T10:30:00Z" });
      }),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}`);
    fireEvent.click(await screen.findByRole("button", { name: "Tutup event" }));
    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText("8 peserta hadir akan menerima sertifikat"),
    ).toBeInTheDocument();
    expect(within(dialog).getByText("2 peserta tidak hadir")).toBeInTheDocument();
    expect(within(dialog).getByText("1 nama perlu dicek")).toBeInTheDocument();
    expect(
      within(dialog).getByRole("button", { name: "Pratinjau sertifikat" }),
    ).toBeInTheDocument();
    fireEvent.click(within(dialog).getByRole("button", { name: "Tutup event" }));
    await waitFor(() => expect(closed).toBe(true));
  });

  it("batalkan event tetap aktif walau sudah ada peserta lunas (fase 2b: POST cancel beralasan)", async () => {
    renderPanel(`/panel/${ORG}/events/${EVENT}`);
    expect(await screen.findByRole("button", { name: "Batalkan event" })).toBeEnabled();
    expect(
      screen.queryByText("Event yang sudah punya peserta lunas tidak bisa dibatalkan."),
    ).toBeNull();
  });

  it("view 360: kartu status dan timeline dengan badge sumber serta ID permintaan", async () => {
    const data: Participant360 = {
      user: {
        id: USER,
        full_name: "Peserta Demo",
        email_masked: "p***@example.com",
        npm_masked: null,
      },
      registrations: [
        {
          registration: {
            id: "r1",
            event: {
              id: EVENT,
              slug: "seminar-nasional-bem",
              title: "Seminar Nasional Kepemimpinan",
              starts_at: "2026-10-17T01:00:00Z",
              ends_at: "2026-10-17T10:00:00Z",
              status: "published",
            },
            status: "confirmed",
            amount_idr: 25000,
            certificate_name: "Peserta Demo",
            journey: {
              code: "checked_in",
              flags: [],
              reason: null,
              next_action: { kind: "none", deadline_at: null },
            },
            ticket: {
              id: "t1",
              status: "used",
              version: 2,
              ready_to_scan: true,
              issued_at: "2026-10-16T00:00:00Z",
            },
            certificate: null,
            created_at: "2026-10-15T00:00:00Z",
          },
          payments: [
            {
              id: "p1",
              status: "PAID",
              method: "BRIVA",
              amount_idr: 25000,
              total_idr: 29250,
              merchant_ref: "EBH-1",
              expires_at: null,
              paid_at: "2026-10-15T00:05:00Z",
              simulated: true,
              created_at: "2026-10-15T00:01:00Z",
            },
          ],
          attendance: {
            id: "a1",
            ticket_id: "t1",
            source: "absensi",
            entry_method: "qr",
            external_scan_id: "s1",
            scanned_at: "2026-10-17T02:12:00Z",
            received_at: "2026-10-17T02:12:01Z",
          },
        },
      ],
      timeline: [
        {
          at: "2026-10-17T02:12:01Z",
          action: "attendance.recorded",
          title: "Kehadiran tercatat",
          source_system: "absensi",
          request_id: "req-abc",
          correlation_id: "corr-xyz",
          audit_seq: 42,
        },
        {
          at: "2026-10-15T00:05:00Z",
          action: "payment.paid",
          title: "Pembayaran diterima",
          source_system: "tripay",
          request_id: null,
          correlation_id: "corr-pay",
          audit_seq: 40,
        },
      ],
      generated_at: "2026-10-17T02:20:00Z",
    };
    server.use(
      http.get(api(`/orgs/${ORG}/participants/${USER}/360`), () => HttpResponse.json(data)),
    );
    renderPanel(`/panel/${ORG}/peserta/${USER}`);
    expect(
      await screen.findByRole("heading", { level: 1, name: "Peserta Demo" }),
    ).toBeInTheDocument();
    expect(screen.getByText("p***@example.com")).toBeInTheDocument();
    expect(screen.getByText("Kehadiran tercatat")).toBeInTheDocument();
    expect(screen.getByText("Absensi")).toBeInTheDocument();
    expect(screen.getByText("Tripay")).toBeInTheDocument();
    expect(screen.getByText("req-abc")).toBeInTheDocument();
    expect(screen.getByText("corr-xyz")).toBeInTheDocument();
    // Label MICROCOPY, bukan enum mentah ("PAID BRIVA", "used, v2").
    expect(screen.getByText(/^Lunas BRIVA, Rp\s?29\.250 \(Simulasi\)$/)).toBeInTheDocument();
    expect(screen.getByText("Sudah dipakai, versi 2")).toBeInTheDocument();
  });

  it("refund: kasus tidak dikembalikan bisa ditandai dikembalikan, catatan dan metode wajib", async () => {
    let sent: unknown;
    server.use(
      http.get(api(`/orgs/${ORG}/refunds`), () =>
        HttpResponse.json({
          items: [
            {
              id: "rf1",
              payment_id: "p1",
              registration_id: "r1",
              event_id: EVENT,
              event_title: "Seminar Nasional Kepemimpinan",
              participant_name: "Peserta Demo",
              merchant_ref: "EBH-1",
              payment_method: "QRIS",
              amount: 25000,
              reason: "Event dibatalkan",
              status: "declined",
              method: null,
              note: null,
              completed_at: null,
              created_at: "2026-10-16T00:00:00Z",
            },
          ],
        }),
      ),
      http.post(api(`/orgs/${ORG}/refunds/rf1/mark-completed`), async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({ id: "rf1", status: "completed", ledger_entry_id: "l1" });
      }),
    );
    renderPanel(`/panel/${ORG}/refund`);
    const rows = await screen.findAllByRole("button", { name: "Tandai sudah dikembalikan" });
    fireEvent.click(rows[0]);
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Tandai sudah dikembalikan" }));
    expect(await within(dialog).findByText("Catatan wajib diisi.")).toBeInTheDocument();
    expect(sent).toBeUndefined();
    fireEvent.change(within(dialog).getByLabelText(/Catatan/), {
      target: { value: "Transfer BRI 17 Okt" },
    });
    fireEvent.change(within(dialog).getByLabelText(/Metode pengembalian/), {
      target: { value: "Transfer BRI" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Tandai sudah dikembalikan" }));
    await waitFor(() =>
      expect(sent).toEqual({ note: "Transfer BRI 17 Okt", method: "Transfer BRI" }),
    );
  });

  it("peserta: email dimasking, filter status dikirim ke API, tautan 360", async () => {
    const seen: string[] = [];
    server.use(
      http.get(api(`/orgs/${ORG}/events/${EVENT}/participants`), ({ request }) => {
        seen.push(new URL(request.url).searchParams.get("status") ?? "");
        return HttpResponse.json({
          items: [
            {
              registration_id: "r1",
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
            },
          ],
          pagination: { next_cursor: null, limit: 50, total: null },
        });
      }),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}/peserta`);
    expect((await screen.findAllByText("p***@example.com")).length).toBeGreaterThan(0);
    expect(screen.queryByText(/peserta@example.com/)).toBeNull();
    const links = screen.getAllByRole("link", { name: "Lihat 360" });
    expect(links[0]).toHaveAttribute("href", `/panel/${ORG}/peserta/${USER}`);
    fireEvent.change(screen.getByLabelText("Status pendaftaran"), {
      target: { value: "confirmed" },
    });
    await waitFor(() => expect(seen).toContain("confirmed"));
  });

  it("dana: tambah sponsor memanggil /ledger/sponsor dan label Data contoh tampil", async () => {
    let posted: unknown;
    server.use(
      http.get(api(`/orgs/${ORG}/events`), () =>
        HttpResponse.json({ items: [event()], pagination: { next_cursor: null, limit: 200 } }),
      ),
      http.get(api(`/orgs/${ORG}/ledger`), () =>
        HttpResponse.json({
          items: [
            {
              id: "l1",
              org_id: ORG,
              event_id: EVENT,
              event_title: "Seminar Nasional Kepemimpinan",
              amount: 25000,
              direction: "in",
              kind: "ticket_income",
              source_type: "payment",
              source_id: "p1",
              reverses_entry_id: null,
              description: "Tiket EBH-1",
              occurred_at: "2026-10-15T00:05:00Z",
              created_at: "2026-10-15T00:05:00Z",
            },
          ],
          summary: { total_in: 25000, total_out: 0, net: 25000 },
          next_before: null,
        }),
      ),
      http.post(api(`/orgs/${ORG}/ledger/sponsor`), async ({ request }) => {
        posted = await request.json();
        return HttpResponse.json(
          { id: "l2", kind: "sponsor", direction: "in", amount: 500000 },
          { status: 201 },
        );
      }),
    );
    renderPanel(`/panel/${ORG}/dana`);
    expect(
      await screen.findByRole("heading", { level: 1, name: "Dana & sponsor" }),
    ).toBeInTheDocument();
    expect((await screen.findAllByText("Tiket EBH-1")).length).toBeGreaterThan(0);
    expect(screen.getAllByText("Data contoh").length).toBeGreaterThan(0);
    expect(screen.getByRole("button", { name: "Ekspor CSV" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Tambah sponsor" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByLabelText("Nominal (Rp)"), {
      target: { value: "500000" },
    });
    fireEvent.change(within(dialog).getByLabelText("Keterangan"), {
      target: { value: "Sponsor konsumsi Koperasi" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Tambah sponsor" }));
    await waitFor(() =>
      expect(posted).toEqual({ amount: 500000, description: "Sponsor konsumsi Koperasi" }),
    );
  });
});
