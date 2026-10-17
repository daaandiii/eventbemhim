import type { HttpHandler } from "msw";
import { HttpResponse, http } from "msw/http";
import type {
  CloseInfoX,
  EventCancelInfo,
  EventCertificate,
  EventPoster,
  EventWarning,
  OrgContact,
  OrgEventX,
} from "@/features/panel/event/types";

/**
 * Handler MSW fase 2b jalur "panel-event". Dipasang sebelum handler dasar (mocks/handlers.ts) sehingga
 * menang untuk path yang sama. Ikuti kontrak openapi.yaml dan kode galat handler Go
 * (events/orgcontact.go, events/warnings.go, events/cancel.go, events/posters.go,
 * certificate/http.go, certificate/list.go). Semua data di sini data contoh.
 */

const p = (path: string) => `*/api/v1${path}`;

function problem(status: number, code: string, detail: string) {
  return HttpResponse.json(
    { type: "about:blank", title: "Galat", status, code, detail, request_id: "req-mock-2b-pe" },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

const HOUR = 3_600_000;
const iso = (offsetMs: number) => new Date(Date.now() + offsetMs).toISOString();

type Store = {
  contacts: Map<string, OrgContact>;
  events: Map<string, OrgEventX>;
  posters: Map<string, Blob>;
  certs: Map<string, EventCertificate[]>;
};

const store: Store = {
  contacts: new Map(),
  events: new Map(),
  posters: new Map(),
  certs: new Map(),
};

/** Reset keadaan mock jalur ini (untuk tes yang memakai handler dasar). */
export function resetPanelEventMock(): void {
  store.contacts.clear();
  store.events.clear();
  store.posters.clear();
  store.certs.clear();
}

function contactOf(orgId: string): OrgContact {
  let c = store.contacts.get(orgId);
  if (!c) {
    c = {
      contact_name: "Sekretariat Contoh",
      contact_whatsapp: "+6281200000000",
      contact_email: "sekretariat.contoh@example.com",
      group_link: null,
      updated_at: iso(-48 * HOUR),
    };
    store.contacts.set(orgId, c);
  }
  return c;
}

function demoEvent(orgId: string, eventId: string): OrgEventX {
  return {
    id: eventId,
    org: { id: orgId, slug: "org-contoh", name: "Organisasi Contoh", short_code: "OC" },
    slug: "seminar-data-contoh",
    title: "Seminar Data Contoh",
    status: "published",
    starts_at: iso(-1 * HOUR),
    ends_at: iso(5 * HOUR),
    timezone: "Asia/Jakarta",
    capacity: 100,
    seats_taken: 12,
    seats_available: 88,
    price_idr: 25_000,
    is_free: false,
    summary: "Data contoh untuk pengembangan panel.",
    description: null,
    venue: "Aula Contoh",
    registration_opens_at: null,
    registration_closes_at: null,
    close_grace_minutes: 120,
    cert_title: "",
    cert_signatories: [],
    requires_npm: false,
    allow_minors: false,
    version: 1,
    created_at: iso(-72 * HOUR),
    updated_at: iso(-72 * HOUR),
    closed_at: null,
    contact_name: null,
    contact_whatsapp: null,
    contact_email: null,
    group_link: null,
    poster: null,
    cancelled_at: null,
    cancel_reason: null,
  };
}

function withContact(e: OrgEventX): OrgEventX {
  const org = store.contacts.get(e.org.id) ?? contactOf(e.org.id);
  const person = e.contact_name || e.contact_whatsapp || e.contact_email ? e : org;
  const group = e.group_link ?? org.group_link ?? null;
  const contact =
    person.contact_name || person.contact_whatsapp || person.contact_email || group
      ? {
          name: person.contact_name ?? null,
          whatsapp: person.contact_whatsapp ?? null,
          whatsapp_url: person.contact_whatsapp
            ? `https://wa.me/${person.contact_whatsapp.replace(/^\+/, "")}`
            : null,
          email: person.contact_email ?? null,
          group_link: group,
        }
      : null;
  return { ...e, contact };
}

function eventOf(orgId: string, eventId: string): OrgEventX {
  let e = store.events.get(eventId);
  if (!e) {
    e = demoEvent(orgId, eventId);
    store.events.set(eventId, e);
  }
  return e;
}

/** Validasi kontak seperti events/orgcontact.go normalizeContact. */
function contactProblem(c: Record<string, unknown>): Response | null {
  const s = (k: string) => (typeof c[k] === "string" ? (c[k] as string).trim() : "");
  const name = s("contact_name");
  if (name && (name.length < 2 || name.length > 80)) {
    return problem(422, "INVALID_CONTACT_NAME", "Nama narahubung 2 sampai 80 karakter.");
  }
  const wa = s("contact_whatsapp").replace(/[\s.\-()]/g, "");
  if (wa && !/^(\+?62|0)8\d{8,11}$/.test(wa)) {
    return problem(
      422,
      "INVALID_CONTACT_WHATSAPP",
      "Nomor WhatsApp harus nomor seluler Indonesia, misalnya 0812 3456 7890 atau +62 812 3456 7890.",
    );
  }
  const email = s("contact_email");
  if (email && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    return problem(422, "INVALID_CONTACT_EMAIL", "Alamat email narahubung tidak valid.");
  }
  const link = s("group_link");
  if (link && (!/^https:\/\/[^\s/]+\.[^\s/]+/i.test(link) || link.length > 300)) {
    return problem(
      422,
      "INVALID_GROUP_LINK",
      "Tautan grup harus alamat lengkap yang diawali https://, maksimal 300 karakter.",
    );
  }
  return null;
}

function normContact(v: unknown): string | null {
  return typeof v === "string" && v.trim() ? v.trim() : null;
}

function priceWarnings(price: number): EventWarning[] {
  if (price > 0 && price < 10_000) {
    return [
      {
        code: "PRICE_NO_VIRTUAL_ACCOUNT",
        message:
          "Harga di bawah Rp10.000: kanal Virtual Account tidak tersedia. Peserta membayar lewat kanal lain seperti QRIS atau e-wallet.",
      },
    ];
  }
  return [];
}

function closeInfo(e: OrgEventX): CloseInfoX {
  const now = Date.now();
  const started = now >= new Date(e.starts_at).getTime();
  const early = started && now < new Date(e.ends_at).getTime();
  const messages: string[] = [];
  if (!started) messages.push("Event belum dimulai sehingga belum dapat ditutup.");
  else if (early)
    messages.push("Event belum selesai. Menutup sekarang berarti penutupan lebih awal.");
  messages.push("8 peserta hadir akan menerima sertifikat.");
  return {
    event_id: e.id,
    status: e.status,
    closed_at: e.closed_at,
    starts_at: e.starts_at,
    ends_at: e.ends_at,
    auto_close_at: new Date(
      new Date(e.ends_at).getTime() + e.close_grace_minutes * 60_000,
    ).toISOString(),
    attended: 8,
    absent: 4,
    names_to_check: 1,
    tickets_unsynced: 0,
    certificates_issued: e.status === "closed" ? 8 : 0,
    messages,
    can_close: e.status === "published" && started,
    early_close: e.status === "published" && early,
  };
}

function cancelInfo(e: OrgEventX): EventCancelInfo {
  const started = Date.now() >= new Date(e.starts_at).getTime();
  const attended = started ? 3 : 0;
  return {
    event_id: e.id,
    status: e.status,
    version: e.version,
    starts_at: e.starts_at,
    ends_at: e.ends_at,
    cancelled_at: e.cancelled_at ?? null,
    cancel_reason: e.cancel_reason ?? null,
    can_cancel: e.status === "draft" || e.status === "published",
    started,
    ended: Date.now() >= new Date(e.ends_at).getTime(),
    confirmed: 10,
    pending_payment: 2,
    attended,
    attended_confirmation_required: attended > 0,
    tickets_active: 10,
    attempts_active: 2,
    paid_payments: e.price_idr > 0 ? 10 : 0,
    paid_total_idr: e.price_idr > 0 ? 10 * e.price_idr : 0,
    messages:
      attended > 0
        ? [
            `${attended} peserta sudah tercatat hadir dan tidak akan menerima sertifikat bila event dibatalkan.`,
          ]
        : [],
  };
}

function certsOf(eventId: string): EventCertificate[] {
  let list = store.certs.get(eventId);
  if (!list) {
    const names: [string | null, string][] = [
      ["Rani Peserta Contoh", "Rani Peserta Contoh"],
      ["BUDI", "Budi Santoso"],
      ["Citra Lestari", "Citra Lestari"],
    ];
    list = names.map(([recipient, account], i) => ({
      id: `cert-contoh-${i + 1}`,
      registration_id: `reg-contoh-${i + 1}`,
      user_id: `user-contoh-${i + 1}`,
      serial: `EBH-CONTOH-${String(i + 1).padStart(6, "0")}`,
      recipient_name: recipient,
      account_name: account,
      status: "valid",
      current_version: 1,
      name_needs_check: recipient === "BUDI",
      issued_at: iso(-2 * HOUR),
      revoked_at: null,
      updated_at: iso(-2 * HOUR),
      pdf_url: `/api/v1/certificates/cert-contoh-${i + 1}/pdf`,
    }));
    store.certs.set(eventId, list);
  }
  return list;
}

export const handlers: HttpHandler[] = [
  // Kontak organisasi (GET/PUT /orgs/{orgId}/contact).
  http.get(p("/orgs/:orgId/contact"), ({ params }) =>
    HttpResponse.json(contactOf(String(params.orgId))),
  ),
  http.put(p("/orgs/:orgId/contact"), async ({ params, request }) => {
    const body = ((await request.json()) ?? {}) as Record<string, unknown>;
    const bad = contactProblem(body);
    if (bad) return bad;
    const next: OrgContact = {
      contact_name: normContact(body.contact_name),
      contact_whatsapp: normContact(body.contact_whatsapp),
      contact_email: normContact(body.contact_email),
      group_link: normContact(body.group_link),
      updated_at: new Date().toISOString(),
    };
    store.contacts.set(String(params.orgId), next);
    return HttpResponse.json(next);
  }),

  // Event panel: GET dan PATCH (kontak, harga + warnings, SLUG_LOCKED, jendela pendaftaran).
  http.get(p("/orgs/:orgId/events/:eventId"), ({ params }) => {
    const { warnings: _w, ...e } = eventOf(String(params.orgId), String(params.eventId));
    return HttpResponse.json(withContact(e));
  }),
  http.patch(p("/orgs/:orgId/events/:eventId"), async ({ params, request }) => {
    const e = eventOf(String(params.orgId), String(params.eventId));
    const body = ((await request.json()) ?? {}) as Record<string, unknown>;
    if (body.version !== e.version) {
      return problem(
        409,
        "VERSION_CONFLICT",
        "Event sudah diubah orang lain. Muat ulang lalu coba lagi.",
      );
    }
    if (e.status === "closed" || e.status === "cancelled") {
      return problem(
        409,
        "EVENT_LOCKED",
        "Event yang sudah ditutup atau dibatalkan tidak dapat diubah.",
      );
    }
    if (typeof body.slug === "string" && body.slug !== e.slug && e.status !== "draft") {
      return problem(
        409,
        "SLUG_LOCKED",
        "Slug tidak dapat diubah setelah event dipublikasikan karena tautan yang sudah dibagikan akan berhenti berfungsi.",
      );
    }
    const bad = contactProblem(body);
    if (bad) return bad;
    const price = typeof body.price_idr === "number" ? body.price_idr : e.price_idr;
    if (price !== e.price_idr && price > 0 && price < 1_000) {
      return problem(422, "INVALID_PRICE", "Harga harus Rp0 (gratis) atau minimal Rp1.000.");
    }
    const next: OrgEventX = { ...e, version: e.version + 1, updated_at: new Date().toISOString() };
    for (const [k, v] of Object.entries(body)) {
      if (k === "version") continue;
      (next as Record<string, unknown>)[k] =
        k.startsWith("contact_") || k === "group_link" ? normContact(v) : v;
    }
    next.is_free = next.price_idr === 0;
    store.events.set(e.id, next);
    const warnings = price !== e.price_idr ? priceWarnings(price) : [];
    return HttpResponse.json({ ...withContact(next), warnings });
  }),

  // Tutup event: GET info + POST {confirm_early}.
  http.get(p("/orgs/:orgId/events/:eventId/close"), ({ params }) =>
    HttpResponse.json(closeInfo(eventOf(String(params.orgId), String(params.eventId)))),
  ),
  http.post(p("/orgs/:orgId/events/:eventId/close"), async ({ params, request }) => {
    const e = eventOf(String(params.orgId), String(params.eventId));
    const body = ((await request.json().catch(() => ({}))) ?? {}) as { confirm_early?: boolean };
    const info = closeInfo(e);
    if (e.status === "closed") return HttpResponse.json(info);
    if (!info.can_close) {
      return problem(409, "EVENT_NOT_STARTED", "Event belum dimulai sehingga belum dapat ditutup.");
    }
    if (info.early_close && body.confirm_early !== true) {
      return problem(
        409,
        "EARLY_CLOSE_CONFIRMATION_REQUIRED",
        "Event belum selesai. Konfirmasi penutupan lebih awal diperlukan.",
      );
    }
    const next = {
      ...e,
      status: "closed" as const,
      closed_at: new Date().toISOString(),
      version: e.version + 1,
    };
    store.events.set(e.id, next);
    return HttpResponse.json(closeInfo(next));
  }),

  // Batalkan event beralasan: GET dampak + POST {reason, version, confirm_attended}.
  http.get(p("/orgs/:orgId/events/:eventId/cancel"), ({ params }) =>
    HttpResponse.json(cancelInfo(eventOf(String(params.orgId), String(params.eventId)))),
  ),
  http.post(p("/orgs/:orgId/events/:eventId/cancel"), async ({ params, request }) => {
    const e = eventOf(String(params.orgId), String(params.eventId));
    const body = ((await request.json()) ?? {}) as {
      reason?: string;
      version?: number;
      confirm_attended?: boolean;
    };
    // Sama dengan normalizeCancelReason: CRLF menjadi LF, trim tepi, hitung rune.
    const reason = (body.reason ?? "").replace(/\r\n/g, "\n").trim();
    const reasonLen = Array.from(reason).length;
    if (reasonLen < 5 || reasonLen > 500) {
      return problem(
        422,
        "INVALID_CANCEL_REASON",
        "Alasan pembatalan wajib diisi, 5 sampai 500 karakter. Alasan ini ditampilkan kepada peserta.",
      );
    }
    if (e.status === "cancelled")
      return problem(409, "EVENT_ALREADY_CANCELLED", "Event ini sudah dibatalkan.");
    if (e.status === "closed") {
      return problem(
        409,
        "EVENT_ALREADY_CLOSED",
        "Event yang sudah ditutup tidak dapat dibatalkan.",
      );
    }
    if (body.version !== undefined && body.version !== e.version) {
      return problem(
        409,
        "VERSION_CONFLICT",
        "Event sudah diubah orang lain. Muat ulang lalu coba lagi.",
      );
    }
    const info = cancelInfo(e);
    if (info.attended_confirmation_required && body.confirm_attended !== true) {
      return problem(
        409,
        "ATTENDED_CONFIRMATION_REQUIRED",
        `${info.attended} peserta sudah tercatat hadir. Konfirmasi bahwa mereka tidak akan menerima sertifikat.`,
      );
    }
    const next: OrgEventX = {
      ...e,
      status: "cancelled",
      version: e.version + 1,
      cancelled_at: new Date().toISOString(),
      cancel_reason: reason,
    };
    store.events.set(e.id, next);
    return HttpResponse.json({
      event: withContact(next),
      registrations_cancelled: info.confirmed + info.pending_payment,
      confirmed_cancelled: info.confirmed,
      pending_cancelled: info.pending_payment,
      attended: info.attended,
      tickets_voided: info.tickets_active,
      attempts_superseded: info.attempts_active,
      refunds_created: info.paid_payments,
      refund_total_idr: info.paid_total_idr,
    });
  }),

  // Poster: GET rendisi panel, PUT berkas mentah, DELETE idempoten.
  http.get(p("/orgs/:orgId/events/:eventId/poster"), ({ params }) => {
    const blob = store.posters.get(String(params.eventId));
    if (!blob) return problem(404, "NOT_FOUND", "Poster tidak ditemukan.");
    return new HttpResponse(blob, {
      headers: { "Content-Type": blob.type || "image/jpeg", "Cache-Control": "private, no-store" },
    });
  }),
  http.put(p("/orgs/:orgId/events/:eventId/poster"), async ({ params, request }) => {
    const e = eventOf(String(params.orgId), String(params.eventId));
    if (e.status === "closed" || e.status === "cancelled") {
      return problem(
        409,
        "EVENT_LOCKED",
        "Event yang sudah ditutup atau dibatalkan tidak dapat diubah.",
      );
    }
    const type = request.headers.get("Content-Type") ?? "";
    const buf = await request.arrayBuffer();
    if (buf.byteLength === 0)
      return problem(422, "POSTER_REQUIRED", "Pilih berkas poster terlebih dahulu.");
    if (buf.byteLength > 2 * 1024 * 1024)
      return problem(413, "POSTER_TOO_LARGE", "Ukuran poster maksimal 2 MB.");
    if (type !== "image/jpeg" && type !== "image/png") {
      return problem(415, "UNSUPPORTED_POSTER_FORMAT", "Format poster harus JPEG atau PNG.");
    }
    store.posters.set(e.id, new Blob([buf], { type }));
    const poster: EventPoster = {
      id: `poster-${e.id}`,
      url: `/api/v1/posters/poster-${e.id}`,
      og_url: `/api/v1/posters/poster-${e.id}/og`,
      content_type: type,
      width: 1080,
      height: 1350,
      size_bytes: buf.byteLength,
      updated_at: new Date().toISOString(),
    };
    store.events.set(e.id, { ...e, poster });
    return HttpResponse.json(poster);
  }),
  http.delete(p("/orgs/:orgId/events/:eventId/poster"), ({ params }) => {
    const e = eventOf(String(params.orgId), String(params.eventId));
    store.posters.delete(e.id);
    store.events.set(e.id, { ...e, poster: null });
    return new HttpResponse(null, { status: 204 });
  }),

  // Sertifikat event: daftar (needs_check, q, cursor, limit) + terbit ulang.
  http.get(p("/orgs/:orgId/events/:eventId/certificates"), ({ params, request }) => {
    const all = certsOf(String(params.eventId));
    const url = new URL(request.url);
    const needs = url.searchParams.get("needs_check");
    if (needs !== null && needs !== "true" && needs !== "false") {
      return problem(400, "INVALID_QUERY", "Parameter needs_check harus true atau false.");
    }
    const q = (url.searchParams.get("q") ?? "").trim().toLowerCase();
    const items = all.filter(
      (c) =>
        (needs !== "true" || c.name_needs_check) &&
        (!q ||
          (c.recipient_name ?? "").toLowerCase().includes(q) ||
          (c.account_name ?? "").toLowerCase().includes(q)),
    );
    return HttpResponse.json({
      items,
      pagination: { next_cursor: null, limit: Number(url.searchParams.get("limit") ?? 50) },
      total_count: all.length,
      needs_check_count: all.filter((c) => c.name_needs_check).length,
    });
  }),
  http.post(p("/orgs/:orgId/certificates/:certId/reissue"), async ({ params, request }) => {
    const body = ((await request.json()) ?? {}) as {
      reason_code?: string;
      recipient_name?: string;
    };
    if (!body.reason_code || !/^[a-z][a-z_]{2,39}$/.test(body.reason_code)) {
      return problem(422, "REASON_REQUIRED", "Pilih alasan penerbitan ulang (reason_code).");
    }
    let name: string | undefined;
    if (body.recipient_name !== undefined) {
      name = body.recipient_name.trim().replace(/\s+/g, " ");
      if (name.length < 3 || name.length > 80) {
        return problem(
          422,
          "INVALID_CERTIFICATE_NAME",
          "Nama di sertifikat harus 3 sampai 80 karakter tanpa karakter khusus.",
        );
      }
    }
    for (const list of store.certs.values()) {
      const i = list.findIndex((c) => c.id === params.certId);
      if (i < 0) continue;
      const c = list[i];
      const next: EventCertificate = {
        ...c,
        recipient_name: name ?? c.recipient_name,
        name_needs_check: name ? false : c.name_needs_check,
        current_version: c.current_version + 1,
        updated_at: new Date().toISOString(),
      };
      list[i] = next;
      return HttpResponse.json({
        certificate_id: c.id,
        version: next.current_version,
        certificate: next,
      });
    }
    return problem(404, "NOT_FOUND", "Sertifikat tidak ditemukan.");
  }),
];
