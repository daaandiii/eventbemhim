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
  added_by: string | null;
  added_at: string;
};

const ORG_BEM = "10000000-0000-4000-8000-000000000001";
const ORG_HIMA = "10000000-0000-4000-8000-000000000002";

export const adminDb = {
  members: [] as Member[],
  dlq: [] as { message_id: string; type: string; attempt: number; last_error: string }[],
  requeued: [] as string[],
};

export function resetAdminDb(): void {
  adminDb.members = [
    {
      org_id: ORG_BEM,
      user_id: "20000000-0000-4000-8000-000000000001",
      email: "panitia.bem@example.com",
      full_name: "Panitia BEM Contoh",
      added_by: null,
      added_at: "2026-10-01T02:00:00Z",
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

export const adminHandlers = [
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
    const { email } = (await request.json()) as { email: string };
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
      ],
    }),
  ),
  http.get(p("/api/v1/admin/queues/:queue/dlq"), ({ params }) => {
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
        { key: "partner_webhook_failed", label: "Webhook mitra absensi yang gagal", count: -1 },
      ],
      emails_24h: { sent: 12, failed: 1 },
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
