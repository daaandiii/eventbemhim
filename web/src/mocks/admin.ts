import { HttpResponse, http } from "msw/http";

/**
 * Handler MSW area admin (dev VITE_MSW=on dan tes). Bentuk respons mengikuti
 * backend/internal/admin, internal/ops, dan internal/auditapi.
 */

const p = (path: string) => `*${path}`;
const now = () => new Date().toISOString();

function problem(status: number, code: string, detail: string) {
  return HttpResponse.json(
    { type: "about:blank", title: detail, status, code, detail, request_id: "req-mock-admin" },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

type Member = {
  org_id: string;
  user_id: string;
  email: string;
  full_name: string;
  role: string;
  added_by: string | null;
  added_at: string;
};

const ORG_ROLE_SET = new Set(["ketua", "bendahara", "sekretaris", "gerbang", "anggota"]);
const ketuaCount = (orgId: string) =>
  adminDb.members.filter((m) => m.org_id === orgId && m.role === "ketua").length;

const ORG_BEM = "10000000-0000-4000-8000-000000000001";
const ORG_HIMA = "10000000-0000-4000-8000-000000000002";

type Dsr = {
  id: string;
  user_id: string | null;
  subject_email: string | null;
  subject_name: string | null;
  subject_erased: boolean;
  kind: string;
  status: string;
  received_at: string;
  due_at: string;
  overdue: boolean;
  note: string | null;
  created_by: string | null;
  handled_by: string | null;
  handled_by_email: string | null;
  resolved_at: string | null;
  created_at: string;
  updated_at: string;
};

type Recon = Record<string, unknown> & { id: string };

export const adminDb = {
  members: [] as Member[],
  dlq: [] as { message_id: string; type: string; attempt: number; last_error: string }[],
  requeued: [] as string[],
  dsr: [] as Dsr[],
  erased: [] as string[],
  reconRuns: [] as number[],
  reconRunning: false,
  paymentMode: "sandbox" as "sandbox" | "production" | "off",
};

const HOUR = 60 * 60 * 1000;
const ADMIN_ID = "00000000-0000-4000-8000-000000000009";
const DSR_DEADLINE = 72 * HOUR;
const ago = (ms: number) => new Date(Date.now() - ms).toISOString();

function dsrRow(
  id: string,
  subject: { user_id: string | null; email: string | null; name: string | null },
  kind: string,
  status: string,
  receivedAgoMs: number,
): Dsr {
  const received = Date.now() - receivedAgoMs;
  return {
    id,
    user_id: subject.user_id,
    subject_email: subject.email,
    subject_name: subject.name,
    subject_erased: subject.user_id === null,
    kind,
    status,
    received_at: new Date(received).toISOString(),
    due_at: new Date(received + DSR_DEADLINE).toISOString(),
    overdue: false,
    note: null,
    created_by: ADMIN_ID,
    handled_by: null,
    handled_by_email: null,
    resolved_at: status === "completed" || status === "rejected" ? ago(HOUR) : null,
    created_at: new Date(received).toISOString(),
    updated_at: new Date(received).toISOString(),
  };
}

const dsrOpen = (s: string) => s === "received" || s === "in_progress";
/** overdue dihitung saat dibaca, sama dengan scanDSR di backend. */
const dsrView = (d: Dsr): Dsr => ({
  ...d,
  overdue: dsrOpen(d.status) && Date.now() > new Date(d.due_at).getTime(),
});

export function resetAdminDb(): void {
  adminDb.members = [
    {
      org_id: ORG_BEM,
      user_id: "20000000-0000-4000-8000-000000000001",
      email: "panitia.bem@example.com",
      full_name: "Panitia BEM Contoh",
      role: "ketua",
      added_by: null,
      added_at: "2026-10-01T02:00:00Z",
    },
    {
      org_id: ORG_BEM,
      user_id: "20000000-0000-4000-8000-000000000002",
      email: "bendahara@example.com",
      full_name: "Bendahara Contoh",
      role: "bendahara",
      added_by: "20000000-0000-4000-8000-000000000001",
      added_at: "2026-10-02T02:00:00Z",
    },
  ];
  adminDb.dlq = [
    {
      message_id: "msg-0001",
      type: "ticket.issued",
      attempt: 5,
      last_error: "absensi: status 503",
    },
  ];
  adminDb.requeued = [];
  const rani = {
    user_id: "00000000-0000-4000-8000-000000000001",
    email: "peserta.contoh@example.com",
    name: "Rani Peserta Contoh",
  };
  adminDb.dsr = [
    dsrRow("50000000-0000-4000-8000-000000000001", rani, "erasure", "received", 80 * HOUR),
    dsrRow("50000000-0000-4000-8000-000000000002", rani, "access", "in_progress", 10 * HOUR),
    {
      ...dsrRow(
        "50000000-0000-4000-8000-000000000003",
        { user_id: null, email: null, name: null },
        "erasure",
        "completed",
        200 * HOUR,
      ),
      handled_by: ADMIN_ID,
      handled_by_email: "admin.contoh@example.com",
    },
  ];
  adminDb.erased = [];
  adminDb.reconRuns = [];
  adminDb.reconRunning = false;
  adminDb.paymentMode = "sandbox";
}
resetAdminDb();

const users = [
  {
    id: "00000000-0000-4000-8000-000000000009",
    email: "admin.contoh@example.com",
    full_name: "Admin Contoh",
    npm: null,
    role: "admin",
    email_verified: true,
    has_password: true,
    google_linked: false,
    is_demo: true,
    created_at: "2026-10-01T01:00:00Z",
    erased_at: null,
  },
  {
    id: "00000000-0000-4000-8000-000000000001",
    email: "peserta.contoh@example.com",
    full_name: "Rani Peserta Contoh",
    npm: "2210010001",
    role: "participant",
    email_verified: true,
    has_password: true,
    google_linked: true,
    is_demo: true,
    created_at: "2026-10-02T01:00:00Z",
    erased_at: null,
  },
];

function orgs() {
  return [
    { id: ORG_BEM, slug: "bem-unipi", name: "BEM UNIPI", short_code: "BEM", logo_url: null },
    {
      id: ORG_HIMA,
      slug: "hima-si",
      name: "HIMA Sistem Informasi",
      short_code: "HIMASI",
      logo_url: null,
    },
  ].map((o) => ({
    ...o,
    member_count: adminDb.members.filter((m) => m.org_id === o.id).length,
    created_at: "2026-10-01T00:00:00Z",
  }));
}

const reviewItems = [
  {
    payment_id: "60000000-0000-4000-8000-000000000001",
    org_id: ORG_BEM,
    org_name: "BEM UNIPI",
    event_id: "30000000-0000-4000-8000-000000000001",
    event_title: "Seminar Nasional Contoh",
    registration_id: "40000000-0000-4000-8000-000000000001",
    registration_status: "pending_payment",
    participant_name: "Rani Peserta Contoh",
    participant_email_masked: "pe***@example.com",
    merchant_ref: "EB-BEM-0001",
    provider_ref: "T0001CONTOH",
    provider: "tripay",
    method: "QRIS",
    status: "UNPAID",
    amount_idr: 50000,
    fee_customer_idr: 1100,
    fee_merchant_idr: 0,
    total_amount_idr: 49000,
    amount_received_idr: null,
    expires_at: ago(-HOUR),
    paid_at: null,
    superseded: false,
    refund_state: null,
    sandbox: true,
    review_open: true,
    review_reason: "amount_mismatch",
    review_reason_label: "Nominal dari Tripay berbeda dengan tagihan",
    flagged_at: ago(3 * HOUR),
    recheck_count: 0,
    next_recheck_at: null,
    last_checked_at: null,
    resolution: null,
    resolution_label: "",
    resolved_at: null,
    review_note: null,
    allowed_actions: ["recheck", "accept", "refund", "dismiss"],
    updated_at: ago(3 * HOUR),
  },
  {
    payment_id: "60000000-0000-4000-8000-000000000002",
    org_id: ORG_HIMA,
    org_name: "HIMA Sistem Informasi",
    event_id: "30000000-0000-4000-8000-000000000002",
    event_title: "Workshop UI Contoh",
    registration_id: "40000000-0000-4000-8000-000000000002",
    registration_status: "confirmed",
    participant_name: "Bima Peserta Contoh",
    participant_email_masked: "bi***@example.com",
    merchant_ref: "EB-HIMASI-0002",
    provider_ref: "T0002CONTOH",
    provider: "tripay",
    method: "BRIVA",
    status: "PAID",
    amount_idr: 25000,
    sandbox: true,
    review_open: false,
    review_reason: "provider_unreachable",
    review_reason_label: "Tripay tidak bisa dihubungi saat pembayaran kedaluwarsa",
    flagged_at: ago(30 * HOUR),
    recheck_count: 2,
    resolution: "provider_paid",
    resolution_label: "Lunas menurut Tripay",
    resolved_at: ago(20 * HOUR),
    allowed_actions: [],
    updated_at: ago(20 * HOUR),
  },
];

function reconciliation(id: string, status: string, agoMs: number, items: unknown[]): Recon {
  const finished = Date.now() - agoMs;
  return {
    id,
    source: "schedule",
    payment_mode: "sandbox",
    status,
    status_label:
      { ok: "Cocok", differences: "Ada selisih", partial: "Sebagian", failed: "Gagal" }[status] ??
      status,
    window_from: new Date(finished - 3 * 24 * HOUR).toISOString(),
    window_to: new Date(finished).toISOString(),
    summary: {
      provider_paid: 12,
      local_paid: status === "ok" ? 12 : 11,
      matched: status === "ok" ? 12 : 11,
      differences: items.length,
      applied: 0,
      flagged: items.length,
      info: 0,
      foreign: 0,
      pages_scanned: 1,
      verified: 1,
      unverified: 0,
      verify_errors: 0,
      undecodable: 0,
      truncated: false,
      items_truncated: false,
    },
    items,
    error: null,
    started_at: new Date(finished - 40_000).toISOString(),
    finished_at: new Date(finished).toISOString(),
  };
}

/** Putaran "partial" karena batas cek detail (truncated=false), seperti reconRun.status(). */
function partialReconciliation(): Recon {
  const r = reconciliation("70000000-0000-4000-8000-000000000003", "partial", 8 * HOUR, []);
  return {
    ...r,
    summary: { ...(r.summary as Record<string, unknown>), unverified: 2, other_mode: 1 },
  } as Recon;
}

export const adminHandlers = [
  http.get(p("/api/v1/admin/dsr-requests"), ({ request }) => {
    const status = new URL(request.url).searchParams.get("status") ?? "";
    if (!["", "open", "received", "in_progress", "completed", "rejected"].includes(status)) {
      return problem(400, "INVALID_STATUS", "Parameter status tidak valid.");
    }
    const all = adminDb.dsr.map(dsrView);
    const items = all
      .filter((d) => !status || (status === "open" ? dsrOpen(d.status) : d.status === status))
      .sort((a, b) => b.created_at.localeCompare(a.created_at));
    const open = all.filter((d) => dsrOpen(d.status));
    return HttpResponse.json({
      items,
      pagination: { next_cursor: null, limit: 50 },
      summary: { open: open.length, overdue: open.filter((d) => d.overdue).length },
    });
  }),
  http.post(p("/api/v1/admin/dsr-requests"), async ({ request }) => {
    const body = (await request.json()) as {
      email?: string;
      user_id?: string;
      kind: string;
      received_at?: string;
      note?: string;
    };
    if (!body.email === !body.user_id) {
      return problem(400, "INVALID_SUBJECT", "Isi salah satu: email atau user_id subjek.");
    }
    const user = users.find(
      (u) => (body.email && u.email === body.email.toLowerCase()) || u.id === body.user_id,
    );
    if (!user) {
      return problem(
        404,
        "SUBJECT_NOT_FOUND",
        "Akun subjek tidak ditemukan. Bila tidak ada akun, tidak ada data yang perlu diekspor atau dihapus.",
      );
    }
    const received = body.received_at ? new Date(body.received_at).getTime() : Date.now();
    const row: Dsr = {
      ...dsrRow(
        `50000000-0000-4000-8000-${String(adminDb.dsr.length + 1).padStart(12, "0")}`,
        { user_id: user.id, email: user.email, name: user.full_name },
        body.kind,
        "received",
        Date.now() - received,
      ),
      note: body.note ?? null,
      created_at: now(),
      updated_at: now(),
    };
    adminDb.dsr.push(row);
    return HttpResponse.json(dsrView(row), { status: 201 });
  }),
  http.get(p("/api/v1/admin/dsr-requests/:dsrId"), ({ params }) => {
    const row = adminDb.dsr.find((d) => d.id === params.dsrId);
    if (!row) return problem(404, "NOT_FOUND", "Permintaan hak subjek tidak ditemukan.");
    return HttpResponse.json(dsrView(row));
  }),
  http.patch(p("/api/v1/admin/dsr-requests/:dsrId"), async ({ params, request }) => {
    const row = adminDb.dsr.find((d) => d.id === params.dsrId);
    if (!row) return problem(404, "NOT_FOUND", "Permintaan hak subjek tidak ditemukan.");
    const body = (await request.json()) as { status?: string; note?: string | null };
    if (!dsrOpen(row.status)) {
      return problem(
        409,
        "DSR_CLOSED",
        "Permintaan ini sudah selesai atau ditolak sehingga tidak bisa diubah.",
      );
    }
    const to = body.status ?? row.status;
    const ok =
      to === row.status ||
      to === "completed" ||
      to === "rejected" ||
      (to === "in_progress" && row.status === "received");
    if (!ok) return problem(422, "INVALID_TRANSITION", "Perubahan status tidak valid.");
    const note = body.note === undefined ? row.note : body.note?.trim() || null;
    if (to === "rejected" && !note) {
      return problem(422, "NOTE_REQUIRED", "Tulis alasan penolakan di catatan.");
    }
    if (to !== row.status) {
      row.handled_by = ADMIN_ID;
      row.handled_by_email = "admin.contoh@example.com";
    }
    row.status = to;
    row.note = note;
    row.resolved_at = to === "completed" || to === "rejected" ? now() : null;
    row.updated_at = now();
    return HttpResponse.json(dsrView(row));
  }),
  http.get(p("/api/v1/admin/dsr-requests/:dsrId/export"), ({ params }) => {
    const row = adminDb.dsr.find((d) => d.id === params.dsrId);
    if (!row) return problem(404, "NOT_FOUND", "Permintaan hak subjek tidak ditemukan.");
    if (!dsrOpen(row.status)) {
      return problem(409, "DSR_CLOSED", "Permintaan ini sudah selesai atau ditolak.");
    }
    if (!row.user_id) {
      return problem(409, "SUBJECT_UNAVAILABLE", "Akun subjek sudah tidak ada.");
    }
    return HttpResponse.json(
      {
        exported_at: now(),
        profile: { email: row.subject_email },
        registrations: [],
        activity: [],
      },
      {
        headers: {
          "Content-Disposition": `attachment; filename="data-pribadi-dsr-${row.id.slice(0, 8)}.json"`,
        },
      },
    );
  }),
  http.post(p("/api/v1/admin/dsr-requests/:dsrId/erase"), async ({ params, request }) => {
    const row = adminDb.dsr.find((d) => d.id === params.dsrId);
    if (!row) return problem(404, "NOT_FOUND", "Permintaan hak subjek tidak ditemukan.");
    const body = (await request.json()) as { confirm?: string };
    if (body.confirm !== "HAPUS") {
      return problem(422, "CONFIRMATION_REQUIRED", "Ketik HAPUS untuk mengonfirmasi.");
    }
    if (!dsrOpen(row.status)) {
      return problem(409, "DSR_CLOSED", "Permintaan ini sudah selesai atau ditolak.");
    }
    if (!row.user_id) return problem(409, "SUBJECT_UNAVAILABLE", "Akun subjek sudah tidak ada.");
    if (row.kind !== "erasure") {
      return problem(409, "DSR_KIND_MISMATCH", "Penghapusan akun hanya untuk permintaan erasure.");
    }
    adminDb.erased.push(row.user_id);
    for (const d of adminDb.dsr) {
      if (d.user_id === row.user_id) {
        d.subject_email = null;
        d.subject_name = null;
        d.subject_erased = true;
      }
    }
    row.status = "completed";
    row.resolved_at = now();
    row.handled_by = ADMIN_ID;
    row.handled_by_email = "admin.contoh@example.com";
    row.updated_at = now();
    return HttpResponse.json(dsrView(row));
  }),
  http.get(p("/api/v1/admin/payments/review"), ({ request }) => {
    const url = new URL(request.url);
    const org = url.searchParams.get("org_id") ?? "";
    const state = url.searchParams.get("state") || "open";
    const event = url.searchParams.get("event_id") ?? "";
    if (!["open", "resolved"].includes(state)) {
      return problem(400, "INVALID_QUERY", "Parameter state tidak valid.");
    }
    const items = reviewItems.filter(
      (i) =>
        (!org || i.org_id === org) &&
        (!event || i.event_id === event) &&
        i.review_open === (state === "open"),
    );
    return HttpResponse.json({
      items,
      pagination: { next_cursor: null, limit: 50, total: items.length },
    });
  }),
  http.get(p("/api/v1/admin/payments/reconciliations"), () => {
    const runs = adminDb.reconRuns.map((days, i) => ({
      ...reconciliation(`70000000-0000-4000-8000-00000000010${i}`, "ok", 1000, []),
      source: "manual",
      window_from: new Date(Date.now() - days * 24 * HOUR).toISOString(),
    }));
    return HttpResponse.json({
      items: [
        ...runs.reverse(),
        reconciliation("70000000-0000-4000-8000-000000000001", "differences", 2 * HOUR, [
          {
            kind: "amount_diff",
            kind_label: "Total berbeda dengan Tripay",
            severity: "difference",
            action: "flagged",
            payment_id: "60000000-0000-4000-8000-000000000001",
            org_id: ORG_BEM,
            event_id: "30000000-0000-4000-8000-000000000001",
            merchant_ref: "EB-BEM-0001",
            reference: "T0001CONTOH",
            local_status: "UNPAID",
            provider_status: "PAID",
            local_total_idr: 51100,
            provider_total_idr: 49000,
            detail: "Ditandai untuk ditinjau panitia.",
          },
        ]),
        partialReconciliation(),
        reconciliation("70000000-0000-4000-8000-000000000002", "ok", 26 * HOUR, []),
      ],
    });
  }),
  http.post(p("/api/v1/admin/payments/reconciliations"), ({ request }) => {
    const raw = new URL(request.url).searchParams.get("days");
    const days = raw === null ? 3 : Number(raw);
    if (!Number.isInteger(days) || days < 1 || days > 14) {
      return problem(400, "INVALID_QUERY", "Parameter days harus 1 sampai 14.");
    }
    if (adminDb.paymentMode === "off") {
      return problem(503, "PAYMENT_UNAVAILABLE", "Pembayaran online belum dikonfigurasi.");
    }
    if (adminDb.reconRunning) {
      return problem(
        409,
        "RECONCILE_RUNNING",
        "Rekonsiliasi lain sedang berjalan. Tunggu beberapa menit lalu muat ulang daftar.",
      );
    }
    adminDb.reconRuns.push(days);
    return HttpResponse.json({ started: true, days }, { status: 202 });
  }),
  http.get(p("/api/v1/admin/users"), ({ request }) => {
    const url = new URL(request.url);
    const q = (url.searchParams.get("q") ?? "").toLowerCase();
    const role = url.searchParams.get("role") ?? "";
    const items = users.filter(
      (u) =>
        (!q || u.email.includes(q) || u.full_name.toLowerCase().includes(q)) &&
        (!role || u.role === role),
    );
    return HttpResponse.json({ items, pagination: { next_cursor: null, limit: 50, total: null } });
  }),
  http.get(p("/api/v1/admin/orgs"), () =>
    HttpResponse.json({
      items: orgs(),
      pagination: { next_cursor: null, limit: 200, total: null },
    }),
  ),
  http.post(p("/api/v1/admin/orgs"), async ({ request }) => {
    const body = (await request.json()) as { slug: string; name: string; short_code: string };
    if (orgs().some((o) => o.slug === body.slug)) {
      return problem(409, "ORG_EXISTS", "Slug atau kode singkat sudah dipakai org lain.");
    }
    return HttpResponse.json(
      { id: "10000000-0000-4000-8000-000000000003", ...body, logo_url: null, created_at: now() },
      { status: 201 },
    );
  }),
  http.get(p("/api/v1/admin/orgs/:orgId/members"), ({ params }) => {
    const items = adminDb.members.filter((m) => m.org_id === params.orgId);
    return HttpResponse.json({ items, pagination: { next_cursor: null, limit: 1, total: null } });
  }),
  http.post(p("/api/v1/admin/orgs/:orgId/members"), async ({ params, request }) => {
    const { email, role } = (await request.json()) as { email: string; role?: string };
    const user = users.find((u) => u.email === email.toLowerCase());
    if (!user) {
      return problem(
        422,
        "USER_NOT_ELIGIBLE",
        "Pengguna dengan email tersebut belum terdaftar atau belum memverifikasi email.",
      );
    }
    if (adminDb.members.some((m) => m.org_id === params.orgId && m.user_id === user.id)) {
      return problem(409, "ALREADY_MEMBER", "Pengguna sudah menjadi anggota org ini.");
    }
    const member: Member = {
      org_id: String(params.orgId),
      user_id: user.id,
      email: user.email,
      full_name: user.full_name,
      role:
        role ??
        (adminDb.members.some((m) => m.org_id === params.orgId && m.role === "ketua")
          ? "anggota"
          : "ketua"),
      added_by: users[0]?.id ?? null,
      added_at: now(),
    };
    adminDb.members.push(member);
    return HttpResponse.json(member, { status: 201 });
  }),
  http.delete(p("/api/v1/admin/orgs/:orgId/members/:userId"), ({ params }) => {
    const before = adminDb.members.length;
    adminDb.members = adminDb.members.filter(
      (m) => !(m.org_id === params.orgId && m.user_id === params.userId),
    );
    if (adminDb.members.length === before)
      return problem(404, "NOT_FOUND", "Anggota tidak ditemukan.");
    return new HttpResponse(null, { status: 204 });
  }),
  // Panel panitia: kelola anggota oleh ketua (BL-60), berbagi data dengan endpoint admin.
  http.get(p("/api/v1/orgs/:orgId/members"), ({ params }) => {
    const items = adminDb.members.filter((m) => m.org_id === params.orgId);
    return HttpResponse.json({ items, pagination: { next_cursor: null, limit: 200, total: null } });
  }),
  http.post(p("/api/v1/orgs/:orgId/members"), async ({ params, request }) => {
    const { email, role } = (await request.json()) as { email: string; role: string };
    if (!ORG_ROLE_SET.has(role)) return problem(422, "INVALID_ROLE", "Peran tidak dikenal.");
    const user = users.find((u) => u.email === email.toLowerCase());
    if (!user) {
      return problem(
        422,
        "USER_NOT_ELIGIBLE",
        "Pengguna dengan email tersebut belum terdaftar atau belum memverifikasi email.",
      );
    }
    if (adminDb.members.some((m) => m.org_id === params.orgId && m.user_id === user.id)) {
      return problem(409, "ALREADY_MEMBER", "Pengguna sudah menjadi anggota org ini.");
    }
    const member: Member = {
      org_id: String(params.orgId),
      user_id: user.id,
      email: user.email,
      full_name: user.full_name,
      role,
      added_by: null,
      added_at: now(),
    };
    adminDb.members.push(member);
    return HttpResponse.json(member, { status: 201 });
  }),
  http.patch(p("/api/v1/orgs/:orgId/members/:userId"), async ({ params, request }) => {
    const { role } = (await request.json()) as { role: string };
    if (!ORG_ROLE_SET.has(role)) return problem(422, "INVALID_ROLE", "Peran tidak dikenal.");
    const m = adminDb.members.find((x) => x.org_id === params.orgId && x.user_id === params.userId);
    if (!m) return problem(404, "NOT_FOUND", "Anggota tidak ditemukan.");
    if (m.role === "ketua" && role !== "ketua" && ketuaCount(String(params.orgId)) <= 1) {
      return problem(409, "LAST_KETUA", "Organisasi wajib punya minimal satu ketua.");
    }
    m.role = role;
    return HttpResponse.json(m);
  }),
  http.delete(p("/api/v1/orgs/:orgId/members/:userId"), ({ params }) => {
    const m = adminDb.members.find((x) => x.org_id === params.orgId && x.user_id === params.userId);
    if (!m) return problem(404, "NOT_FOUND", "Anggota tidak ditemukan.");
    if (m.role === "ketua" && ketuaCount(String(params.orgId)) <= 1) {
      return problem(409, "LAST_KETUA", "Organisasi wajib punya minimal satu ketua.");
    }
    adminDb.members = adminDb.members.filter((x) => x !== m);
    return new HttpResponse(null, { status: 204 });
  }),
  http.get(p("/api/v1/admin/system/health"), () =>
    HttpResponse.json({
      status: "degraded",
      checked_at: now(),
      checks: [
        { name: "database", status: "ok", latency_ms: 2 },
        { name: "rabbitmq", status: "ok", latency_ms: 11 },
        { name: "absensi", status: "degraded", detail: "tidak bisa dihubungi", latency_ms: 3001 },
        { name: "smtp", status: "ok", detail: "mode log (email tidak dikirim)", latency_ms: 0 },
        { name: "tripay", status: "ok", latency_ms: 210 },
        {
          name: "google",
          status: "disabled",
          detail: "login Google belum dikonfigurasi",
          latency_ms: 0,
        },
        { name: "privacy_notice", status: "ok", detail: "versi 1.0 berlaku", latency_ms: 1 },
        {
          name: "payment_mode",
          status: "ok",
          detail: "sandbox (pembayaran uji, tidak ada uang sungguhan)",
          latency_ms: 0,
        },
        {
          name: "email",
          status: "degraded",
          detail: "Mode log: email tidak dikirim ke penerima.",
          latency_ms: 0,
        },
        {
          name: "payment_review",
          status: "degraded",
          detail: "1 pembayaran perlu ditinjau",
          latency_ms: 3,
        },
      ],
      config: { mail_delivery: "log", tripay_callback_verify: "on", db_least_privilege: true },
    }),
  ),
  http.get(p("/api/v1/admin/queues"), () =>
    HttpResponse.json({
      checked_at: now(),
      queues: [
        {
          name: "eventbem.absensi-sync",
          type: "quorum",
          state: "running",
          messages: 0,
          messages_ready: 0,
          messages_unacknowledged: 0,
          consumers: 1,
          is_dlq: false,
        },
        {
          name: "eventbem.absensi-sync.dlq",
          type: "quorum",
          state: "running",
          messages: adminDb.dlq.length,
          messages_ready: adminDb.dlq.length,
          messages_unacknowledged: 0,
          consumers: 0,
          is_dlq: true,
          original_queue: "absensi-sync",
        },
        {
          name: "eventbem.notifications-auth",
          type: "quorum",
          state: "running",
          messages: 0,
          messages_ready: 0,
          messages_unacknowledged: 0,
          consumers: 1,
          is_dlq: false,
        },
        {
          name: "eventbem.notifications-auth.dlq",
          type: "quorum",
          state: "running",
          messages: 0,
          messages_ready: 0,
          messages_unacknowledged: 0,
          consumers: 0,
          is_dlq: true,
          original_queue: "notifications-auth",
        },
      ],
    }),
  ),
  http.get(p("/api/v1/admin/queues/:queue/dlq"), ({ params }) => {
    if (params.queue === "notifications-auth") {
      return HttpResponse.json({
        queue: params.queue,
        dlq: "eventbem.notifications-auth.dlq",
        messages: [],
      });
    }
    if (params.queue !== "absensi-sync")
      return problem(404, "queue_not_found", "Antrean tidak ditemukan.");
    return HttpResponse.json({
      queue: params.queue,
      dlq: `eventbem.${params.queue}.dlq`,
      messages: adminDb.dlq.map((m) => ({
        ...m,
        correlation_id: "corr-0001",
        origin_queue: "eventbem.absensi-sync",
        death_reason: "rejected",
        timestamp: "2026-10-17T00:00:00Z",
        payload: { ticket_id: "t-1", email: "pe***@example.com" },
      })),
    });
  }),
  http.post(p("/api/v1/admin/queues/:queue/requeue"), async ({ params, request }) => {
    const body = (await request.json()) as { message_ids?: string[] };
    const ids = body.message_ids ?? adminDb.dlq.map((m) => m.message_id);
    adminDb.requeued.push(...ids);
    adminDb.dlq = adminDb.dlq.filter((m) => !ids.includes(m.message_id));
    return HttpResponse.json({ queue: params.queue, requeued: ids.length, message_ids: ids });
  }),
  http.get(p("/api/v1/admin/integrations/flows"), () =>
    HttpResponse.json({
      checked_at: now(),
      flows: [
        {
          key: "confirmed_without_ticket",
          label: "Pendaftaran terkonfirmasi tanpa tiket lebih dari 2 menit",
          count: 0,
        },
        {
          key: "ticket_unsynced",
          label: "Tiket belum tersinkron ke gerbang lebih dari 5 menit",
          count: 2,
        },
        {
          key: "email_deferred_1h",
          label: "Email tertunda karena kuota lebih dari 1 jam",
          count: 0,
        },
        {
          key: "email_blocked_24h",
          label:
            "Email tertahan konfigurasi (allowlist, SMTP, batas kiriman) dalam 24 jam terakhir",
          count: 3,
        },
        { key: "partner_webhook_failed", label: "Webhook mitra absensi yang gagal", count: -1 },
      ],
      emails_24h: { sent: 12, failed: 1, deferred: 2 },
      email_breakdown_24h: [
        { status: "sent", label: "Terkirim", level: "info", count: 12 },
        {
          status: "suppressed",
          reason: "not_allowlisted",
          label: "Ditahan: penerima di luar allowlist",
          hint: "Tambahkan alamat ke MAIL_SMTP_RECIPIENT_ALLOWLIST atau pakai * untuk semua.",
          level: "warning",
          count: 3,
        },
        {
          status: "deferred",
          reason: "global_quota",
          label: "Ditunda: kuota per jam habis",
          level: "info",
          count: 2,
        },
      ],
      email_warnings: [
        {
          key: "suppressed:not_allowlisted",
          level: "warning",
          title: "Email ditahan allowlist",
          detail: "3 email peserta tidak dikirim karena alamatnya di luar allowlist SMTP.",
          count: 3,
        },
        {
          key: "deferred",
          level: "info",
          title: "Email tertunda kuota",
          detail: "Email akan dicoba lagi otomatis setelah kuota per jam tersedia.",
          count: 2,
        },
      ],
      config: { mail_delivery: "log", tripay_callback_verify: "on" },
    }),
  ),
  http.get(p("/api/v1/admin/audit"), () =>
    HttpResponse.json({
      items: [
        {
          seq: 42,
          ts: "2026-10-17T01:00:00Z",
          actor_type: "admin",
          actor_id: "00000000-0000-4000-8000-000000000009",
          source_system: "core",
          action: "admin.dlq.requeued",
          entity_type: "queue",
          entity_id: null,
          subject_user_id: null,
          org_id: null,
          event_id: null,
          request_id: "req-1",
          correlation_id: null,
          details: { count: 1 },
        },
      ],
      next_before_seq: null,
    }),
  ),
  http.get(p("/api/v1/admin/audit/verify"), () =>
    HttpResponse.json({
      valid: true,
      valid_until_seq: 42,
      first_broken_seq: null,
      head: { seq: 42, last_mac: "abc" },
      checkpoint_ok: true,
      checkpoint_seq: 40,
      checked_at: now(),
    }),
  ),
];
