import { HttpResponse, http } from "msw/http";
import type {
  EventDetail,
  Me,
  Payment,
  Registration,
  RegistrationCreate,
  TokenResponse,
} from "@/api/types";
import { handlers2b } from "@/mocks/2b";
import { adminHandlers, resetAdminDb } from "@/mocks/admin";
import {
  DEMO_PASSWORD,
  iso,
  makeActivity,
  makeChannels,
  makeEvents,
  makeMe,
  makePayment,
  makeRegistrations,
} from "@/mocks/data";

/**
 * Handler MSW untuk dev (VITE_MSW=on) dan tes. Keadaan disimpan di memori modul dan bisa
 * direset lewat resetMockDb(). Path memakai awalan * agar cocok di origin mana pun.
 */

type Db = {
  me: Me;
  events: ReturnType<typeof makeEvents>;
  registrations: Registration[];
  loggedIn: boolean;
  token: string;
};

function freshDb(): Db {
  const me = makeMe();
  const events = makeEvents();
  return { me, events, registrations: makeRegistrations(me, events), loggedIn: false, token: "" };
}

export const db: Db = freshDb();

export function resetMockDb(opts: { loggedIn?: boolean } = {}): void {
  Object.assign(db, freshDb());
  resetAdminDb();
  if (opts.loggedIn) {
    db.loggedIn = true;
    db.token = "mock-access-token";
  }
}

const p = (path: string) => `*${path}`;

function problem(status: number, code: string, title: string, detail?: string) {
  return HttpResponse.json(
    { type: "about:blank", title, status, code, detail, request_id: "req-mock-0001" },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

function tokenResponse(): TokenResponse {
  db.loggedIn = true;
  db.token = `mock-access-${Date.now()}`;
  return { access_token: db.token, token_type: "Bearer", expires_in: 900, user: db.me };
}

function authed(request: Request): boolean {
  const header = request.headers.get("Authorization");
  return db.loggedIn && Boolean(header?.startsWith("Bearer "));
}

const unauthorized = () =>
  problem(401, "UNAUTHENTICATED", "Belum masuk", "Sesi Anda berakhir. Silakan masuk lagi.");

function summary(e: Db["events"][number]) {
  const { cert_title: _c, version: _v, ...rest } = e;
  return rest;
}

function viewerFor(eventId: string): EventDetail["viewer"] {
  const reg = [...db.registrations].reverse().find((r) => r.event.id === eventId);
  return reg
    ? { registration_id: reg.id, journey: reg.journey }
    : { registration_id: null, journey: null };
}

export const handlers = [
  // Fase 2b lebih dulu: MSW memakai handler pertama yang cocok, jadi mock 2b menang.
  ...handlers2b,
  ...adminHandlers,
  // Auth
  http.post(p("/api/v1/auth/login"), async ({ request }) => {
    const body = (await request.json()) as { email: string; password: string };
    if (body.email.toLowerCase() !== db.me.email || body.password !== DEMO_PASSWORD) {
      return problem(401, "INVALID_CREDENTIALS", "Gagal masuk", "Email atau kata sandi salah.");
    }
    return HttpResponse.json(tokenResponse());
  }),
  http.post(p("/api/v1/auth/refresh"), () =>
    db.loggedIn ? HttpResponse.json(tokenResponse()) : unauthorized(),
  ),
  http.post(p("/api/v1/auth/logout"), () => {
    db.loggedIn = false;
    return new HttpResponse(null, { status: 204 });
  }),
  http.post(p("/api/v1/auth/register"), () =>
    HttpResponse.json(
      { status: "accepted", message: "Bila email bisa dipakai, kode verifikasi sudah dikirim." },
      { status: 202 },
    ),
  ),
  http.post(p("/api/v1/auth/verify-email"), async ({ request }) => {
    const body = (await request.json()) as { code: string };
    if (body.code !== "123456")
      return problem(400, "OTP_WRONG", "Kode salah", "Kode salah. Sisa 4 percobaan.");
    return HttpResponse.json({ message: "Email terverifikasi." });
  }),
  http.post(p("/api/v1/auth/resend-verification"), () =>
    HttpResponse.json(
      { status: "accepted", message: "Kode baru dikirim bila akun ada." },
      { status: 202 },
    ),
  ),
  http.post(p("/api/v1/auth/forgot-password"), () =>
    HttpResponse.json(
      { status: "accepted", message: "Kode dikirim bila akun ada." },
      { status: 202 },
    ),
  ),
  http.post(p("/api/v1/auth/reset-password"), async ({ request }) => {
    const body = (await request.json()) as { code: string };
    if (body.code !== "123456")
      return problem(400, "OTP_WRONG", "Kode salah", "Kode salah. Sisa 4 percobaan.");
    return HttpResponse.json({ message: "Kata sandi diganti." });
  }),

  // Publik
  http.get(p("/api/v1/events"), ({ request }) => {
    const url = new URL(request.url);
    const q = url.searchParams.get("q")?.toLowerCase() ?? "";
    const org = url.searchParams.get("org");
    const items = db.events
      .filter((e) => e.status === "published" || e.status === "closed")
      .filter(
        (e) => !q || e.title.toLowerCase().includes(q) || e.org.name.toLowerCase().includes(q),
      )
      .filter((e) => !org || e.org.slug === org)
      .map(summary);
    return HttpResponse.json({
      items,
      pagination: { next_cursor: null, limit: 50, total: items.length },
    });
  }),
  http.get(p("/api/v1/events/:slug"), ({ request, params }) => {
    const e = db.events.find((x) => x.slug === params.slug);
    if (!e) return problem(404, "NOT_FOUND", "Tidak ditemukan", "Event tidak ditemukan.");
    const viewer = authed(request) ? viewerFor(e.id) : null;
    return HttpResponse.json({ ...e, viewer });
  }),
  http.get(p("/api/v1/verify/:code"), ({ params }) => {
    const code = String(params.code);
    if (code.startsWith("ERASED")) return problem(404, "CERTIFICATE_UNAVAILABLE", "Tidak tersedia");
    const cert = db.registrations.find((r) => r.certificate?.verify_code === code)?.certificate;
    if (!cert) return problem(404, "NOT_FOUND", "Tidak ditemukan");
    return HttpResponse.json({
      status: cert.revoked_at ? "revoked" : "valid",
      recipient_name: cert.recipient_name,
      event_title: cert.event.title,
      event_date: cert.event.starts_at.slice(0, 10),
    });
  }),
  http.get(p("/api/v1/payments/channels"), () =>
    HttpResponse.json({ items: makeChannels(), cached_at: iso(0) }),
  ),

  // Peserta
  http.get(p("/api/v1/me"), ({ request }) =>
    authed(request) ? HttpResponse.json(db.me) : unauthorized(),
  ),
  http.patch(p("/api/v1/me"), async ({ request }) => {
    if (!authed(request)) return unauthorized();
    const body = (await request.json()) as Partial<Me>;
    db.me = { ...db.me, ...body };
    return HttpResponse.json(db.me);
  }),
  http.get(p("/api/v1/me/registrations"), ({ request }) =>
    authed(request)
      ? HttpResponse.json({ items: db.registrations, pagination: { next_cursor: null, limit: 50 } })
      : unauthorized(),
  ),
  http.get(p("/api/v1/me/registrations/:id"), ({ request, params }) => {
    if (!authed(request)) return unauthorized();
    const reg = db.registrations.find((r) => r.id === params.id);
    return reg ? HttpResponse.json(reg) : problem(404, "NOT_FOUND", "Tidak ditemukan");
  }),
  http.get(p("/api/v1/me/tickets"), ({ request }) =>
    authed(request)
      ? HttpResponse.json({
          items: db.registrations.flatMap((r) => (r.ticket ? [r.ticket] : [])),
          pagination: { next_cursor: null, limit: 50 },
        })
      : unauthorized(),
  ),
  http.get(p("/api/v1/me/certificates"), ({ request }) =>
    authed(request)
      ? HttpResponse.json({
          items: db.registrations.flatMap((r) => (r.certificate ? [r.certificate] : [])),
          pagination: { next_cursor: null, limit: 50 },
        })
      : unauthorized(),
  ),
  http.get(p("/api/v1/me/activity"), ({ request }) =>
    authed(request)
      ? HttpResponse.json({ items: makeActivity(), pagination: { next_cursor: null, limit: 50 } })
      : unauthorized(),
  ),
  http.get(p("/api/v1/me/export"), ({ request }) =>
    authed(request)
      ? HttpResponse.json({
          generated_at: iso(0),
          user: db.me,
          consents: db.me.consents,
          registrations: db.registrations,
          payments: db.registrations.flatMap((r) => (r.payment ? [r.payment] : [])),
          certificates: db.registrations.flatMap((r) => (r.certificate ? [r.certificate] : [])),
          activity: makeActivity(),
        })
      : unauthorized(),
  ),
  http.post(p("/api/v1/me/erase"), async ({ request }) => {
    if (!authed(request)) return unauthorized();
    const body = (await request.json()) as { confirm: string; password?: string };
    if (body.confirm !== "HAPUS") return problem(422, "VALIDATION", "Periksa isian");
    if (body.password !== DEMO_PASSWORD)
      return problem(401, "REAUTH_REQUIRED", "Masuk ulang", "Kata sandi salah.");
    db.loggedIn = false;
    return HttpResponse.json(
      { status: "scheduled", message: "Penghapusan dijadwalkan." },
      { status: 202 },
    );
  }),
  http.post(p("/api/v1/me/consents/:purpose/withdraw"), ({ request, params }) => {
    if (!authed(request)) return unauthorized();
    const consent = db.me.consents.find((c) => c.purpose === params.purpose);
    if (!consent) return problem(404, "NOT_FOUND", "Tidak ditemukan");
    consent.status = "withdrawn";
    consent.withdrawn_at = iso(0);
    return HttpResponse.json(consent);
  }),
  http.post(p("/api/v1/events/:eventId/registrations"), async ({ request, params }) => {
    if (!authed(request)) return unauthorized();
    const e = db.events.find((x) => x.id === params.eventId);
    if (!e) return problem(404, "NOT_FOUND", "Tidak ditemukan");
    const body = (await request.json()) as RegistrationCreate;
    if (!body.adult_confirmed) return problem(422, "VALIDATION", "Periksa isian");
    const active = db.registrations.find(
      (r) => r.event.id === e.id && ["pending_payment", "confirmed"].includes(r.status),
    );
    if (active) return HttpResponse.json(active, { status: 200 });
    const id = `40000000-0000-4000-8000-${String(db.registrations.length + 10).padStart(12, "0")}`;
    const reg: Registration = {
      id,
      event: {
        id: e.id,
        slug: e.slug,
        title: e.title,
        starts_at: e.starts_at,
        ends_at: e.ends_at,
        org_name: e.org.name,
        status: e.status,
      },
      user_id: db.me.id,
      status: e.is_free ? "confirmed" : "pending_payment",
      amount_idr: e.price_idr,
      hold_until: e.is_free ? null : iso(2 * 60 * 60_000),
      certificate_name: body.certificate_name ?? db.me.full_name,
      journey: e.is_free
        ? {
            code: "ticket_pending",
            flags: [],
            reason: null,
            next_action: { kind: "wait_ticket", deadline_at: null },
          }
        : {
            code: "awaiting_payment",
            flags: [],
            reason: null,
            next_action: { kind: "pay", deadline_at: iso(2 * 60 * 60_000) },
          },
      payment: null,
      ticket: null,
      certificate: null,
      created_at: iso(0),
    };
    db.registrations.push(reg);
    return HttpResponse.json(reg, { status: 201 });
  }),
  http.post(p("/api/v1/registrations/:id/payments"), async ({ request, params }) => {
    if (!authed(request)) return unauthorized();
    if (!request.headers.get("Idempotency-Key"))
      return problem(400, "IDEMPOTENCY_KEY_REQUIRED", "Permintaan tidak lengkap");
    const reg = db.registrations.find((r) => r.id === params.id);
    if (!reg) return problem(404, "NOT_FOUND", "Tidak ditemukan");
    const body = (await request.json()) as { method: string };
    const channel = makeChannels().find((c) => c.code === body.method);
    const fee = channel?.fee_customer_idr ?? 0;
    const isQris = body.method === "QRIS";
    const payment: Payment = makePayment(reg.id, {
      method: body.method,
      method_name: channel?.name ?? body.method,
      amount_idr: reg.amount_idr,
      fee_customer_idr: fee,
      total_idr: reg.amount_idr + fee,
      pay_code: isQris || channel?.type === "redirect" ? null : "8808123456789012",
      qr_string: isQris
        ? "00020101021226670016COM.NOBUBANK.WWW01189360050300000898240214DEMOQRISCONTOH"
        : null,
      expires_at: iso((channel?.expiry_minutes ?? 120) * 60_000),
    });
    reg.payment = payment;
    reg.journey = {
      ...reg.journey,
      next_action: { kind: "pay", deadline_at: payment.expires_at ?? null },
    };
    return HttpResponse.json(payment, { status: 201 });
  }),
  http.post(p("/api/v1/payments/:id/check"), ({ request, params }) => {
    if (!authed(request)) return unauthorized();
    const reg = db.registrations.find((r) => r.payment?.id === params.id);
    if (!reg?.payment) return problem(404, "NOT_FOUND", "Tidak ditemukan");
    return HttpResponse.json(reg.payment);
  }),
  http.post(p("/api/v1/registrations/:id/cancel"), ({ request, params }) => {
    if (!authed(request)) return unauthorized();
    const reg = db.registrations.find((r) => r.id === params.id);
    if (!reg) return problem(404, "NOT_FOUND", "Tidak ditemukan");
    if (reg.payment && reg.payment.status === "UNPAID") {
      return problem(
        409,
        "ACTIVE_PAYMENT",
        "Tidak bisa dibatalkan",
        "Pendaftaran tidak bisa dibatalkan selama ada kode pembayaran aktif. Tunggu sampai kode itu kedaluwarsa.",
      );
    }
    reg.status = "cancelled";
    reg.journey = {
      code: "cancelled",
      flags: [],
      reason: "participant",
      next_action: { kind: "register_again", deadline_at: null },
    };
    return HttpResponse.json(reg);
  }),
  http.get(p("/api/v1/tickets/:id/qr"), ({ request, params }) => {
    if (!authed(request)) return unauthorized();
    const reg = db.registrations.find((r) => r.ticket?.id === params.id);
    if (!reg?.ticket) return problem(404, "NOT_FOUND", "Tidak ditemukan");
    return HttpResponse.json({
      ticket_id: reg.ticket.id,
      code: `EBH1.${reg.ticket.id}.DEMOSIGNATURE`,
      short_code: "7KQ29MXA",
      status: reg.ticket.status,
      ready_to_scan: reg.ticket.ready_to_scan,
      event: reg.ticket.event,
    });
  }),
  http.get(p("/api/v1/certificates/:id/pdf"), ({ request }) => {
    if (!authed(request)) return unauthorized();
    return new HttpResponse("%PDF-1.4\n% contoh\n", {
      headers: { "Content-Type": "application/pdf" },
    });
  }),
];
