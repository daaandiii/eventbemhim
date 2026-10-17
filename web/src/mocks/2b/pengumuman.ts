import type { HttpHandler } from "msw";
import { HttpResponse, http } from "msw/http";
import type {
  Announcement,
  AnnouncementInput,
  AnnouncementLimits,
  Audience,
} from "@/features/panel/announcements/logic";

/**
 * Handler MSW fase 2b jalur "pengumuman" (BL-59). Mengikuti openapi.yaml dan
 * notify/announcement_http.go: batas 3 pengumuman per event per 24 jam, promosi 1 per 24 jam
 * (429 ANNOUNCEMENT_LIMIT), 422 INVALID_ANNOUNCEMENT, 409 NO_RECIPIENTS, serta halaman
 * berhenti berlangganan (GET status, POST tarik consent). Semua data di sini data contoh.
 */

const p = (path: string) => `*/api/v1${path}`;

function problem(
  status: number,
  code: string,
  detail: string,
  headers: Record<string, string> = {},
) {
  return HttpResponse.json(
    { type: "about:blank", title: "Galat", status, code, detail, request_id: "req-mock-2b-ann" },
    { status, headers: { "Content-Type": "application/problem+json", ...headers } },
  );
}

const DAY = 86_400_000;
const LIMIT = 3;
const PROMO_LIMIT = 1;
const RECIPIENTS: Record<Audience, number> = { confirmed: 42, attended: 30, promotion: 12 };

type EventStore = { items: Announcement[] };
const store = new Map<string, EventStore>();
const unsubscribed = new Set<string>();

/** Reset keadaan mock jalur ini. */
export function resetPengumumanMock(): void {
  store.clear();
  unsubscribed.clear();
}

function eventStore(eventId: string): EventStore {
  let s = store.get(eventId);
  if (!s) {
    s = { items: [] };
    store.set(eventId, s);
  }
  return s;
}

function limitsOf(s: EventStore, now = Date.now()): AnnouncementLimits {
  const recent = s.items.filter((a) => now - Date.parse(a.created_at) < DAY);
  const promos = recent.filter((a) => a.audience === "promotion");
  const used = recent.length;
  let next: string | null = null;
  if (used >= LIMIT) {
    const oldest = Math.min(...recent.map((a) => Date.parse(a.created_at)));
    next = new Date(oldest + DAY).toISOString();
  }
  return {
    limit_24h: LIMIT,
    used_24h: used,
    promotion_limit_24h: PROMO_LIMIT,
    promotion_used_24h: promos.length,
    next_allowed_at: next,
  };
}

function clean(body: Partial<AnnouncementInput>): string | null {
  if (!body.audience || !(body.audience in RECIPIENTS)) return "Pilih penerima pengumuman.";
  const subject = (body.subject ?? "").trim().split(/\s+/).join(" ");
  if (/[\r\n]/.test(body.subject ?? "") || subject.length < 3 || subject.length > 120) {
    return "Subjek harus 3 sampai 120 karakter dalam satu baris, tanpa karakter khusus.";
  }
  const text = (body.body ?? "").trim();
  if (text.length < 10 || text.length > 3000) {
    return "Isi pengumuman harus 10 sampai 3000 karakter teks biasa.";
  }
  return null;
}

type Gate = { code: string; status: number; detail: string; next?: string | null } | null;

function gate(s: EventStore, audience: Audience): Gate {
  const l = limitsOf(s);
  if (l.used_24h >= l.limit_24h) {
    return {
      status: 429,
      code: "ANNOUNCEMENT_LIMIT",
      detail:
        "Batas 3 pengumuman per event dalam 24 jam sudah tercapai. Gabungkan informasi berikutnya ke pengumuman selanjutnya.",
      next: l.next_allowed_at,
    };
  }
  if (audience === "promotion" && l.promotion_used_24h >= l.promotion_limit_24h) {
    return {
      status: 429,
      code: "ANNOUNCEMENT_LIMIT",
      detail: "Promosi untuk event ini hanya boleh dikirim sekali dalam 24 jam.",
      next: new Date(Date.now() + DAY).toISOString(),
    };
  }
  if (RECIPIENTS[audience] === 0) {
    return {
      status: 409,
      code: "NO_RECIPIENTS",
      detail:
        "Belum ada penerima untuk pengumuman ini (mis. belum ada peserta terkonfirmasi atau yang hadir).",
    };
  }
  return null;
}

function emailText(input: AnnouncementInput): { subject: string; text: string } {
  const subject = input.subject.trim().split(/\s+/).join(" ");
  if (input.audience === "promotion") {
    return {
      subject: `Info event dari Organisasi Contoh: ${subject}`,
      text: `Halo Nama Peserta,\n\n${input.body.trim()}\n\nEvent: Seminar Data Contoh\n\nDetail dan pendaftaran: https://contoh.example.com/events/seminar-data-contoh\n\nAnda menerima email ini karena menyetujui menerima informasi event dari Organisasi Contoh.\n\nBerhenti berlangganan: https://contoh.example.com/berhenti-langganan/contoh\n`,
    };
  }
  return {
    subject: `Pengumuman Seminar Data Contoh: ${subject}`,
    text: `Halo Nama Peserta,\n\nPengumuman dari panitia Seminar Data Contoh:\n\n${input.body.trim()}\n\nAnda menerima email ini karena terdaftar sebagai peserta Seminar Data Contoh.\n`,
  };
}

export const handlers: HttpHandler[] = [
  http.get(p("/orgs/:orgId/events/:eventId/announcements"), ({ params }) => {
    const s = eventStore(String(params.eventId));
    return HttpResponse.json({ items: s.items.slice(0, 50), limits: limitsOf(s) });
  }),

  http.post(
    p("/orgs/:orgId/events/:eventId/announcements/preview"),
    async ({ params, request }) => {
      const body = (await request.json().catch(() => ({}))) as Partial<AnnouncementInput>;
      const invalid = clean(body);
      if (invalid) return problem(422, "INVALID_ANNOUNCEMENT", invalid);
      const input = body as AnnouncementInput;
      const s = eventStore(String(params.eventId));
      const g = gate(s, input.audience);
      return HttpResponse.json({
        audience: input.audience,
        recipient_count: RECIPIENTS[input.audience],
        ...emailText(input),
        allowed: g === null,
        ...(g ? { code: g.code, reason: g.detail } : {}),
        next_allowed_at: g?.next ?? null,
        limits: limitsOf(s),
      });
    },
  ),

  http.post(p("/orgs/:orgId/events/:eventId/announcements"), async ({ params, request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<AnnouncementInput>;
    const invalid = clean(body);
    if (invalid) return problem(422, "INVALID_ANNOUNCEMENT", invalid);
    const input = body as AnnouncementInput;
    const s = eventStore(String(params.eventId));
    const g = gate(s, input.audience);
    if (g) {
      const retry = g.next
        ? String(Math.max(1, Math.ceil((Date.parse(g.next) - Date.now()) / 1000)))
        : "";
      return problem(g.status, g.code, g.detail, retry ? { "Retry-After": retry } : {});
    }
    const now = new Date().toISOString();
    const item: Announcement = {
      id: crypto.randomUUID(),
      audience: input.audience,
      subject: input.subject.trim().split(/\s+/).join(" "),
      body: input.body.trim(),
      recipient_count: RECIPIENTS[input.audience],
      created_at: now,
      created_by_name: "Panitia Contoh",
      fanned_out_at: null,
      delivery: { sent: 0, pending: 0, failed: 0, not_sent: 0 },
    };
    s.items.unshift(item);
    return HttpResponse.json(
      {
        id: item.id,
        audience: item.audience,
        status: "queued",
        recipient_count: item.recipient_count,
        created_at: now,
        limits: limitsOf(s),
      },
      { status: 202 },
    );
  }),

  http.get(p("/email/unsubscribe/:token"), ({ params }) => {
    const token = String(params.token);
    if (!/^[A-Za-z0-9_-]{44}$/.test(token) || token.startsWith("x")) {
      return problem(404, "NOT_FOUND", "Tautan tidak ditemukan.");
    }
    return HttpResponse.json({
      subscribed: !unsubscribed.has(token),
      email_masked: "pe***@example.com",
      changed: false,
    });
  }),

  http.post(p("/email/unsubscribe/:token"), ({ params }) => {
    const token = String(params.token);
    if (!/^[A-Za-z0-9_-]{44}$/.test(token) || token.startsWith("x")) {
      return problem(404, "NOT_FOUND", "Tautan tidak ditemukan.");
    }
    const changed = !unsubscribed.has(token);
    unsubscribed.add(token);
    return HttpResponse.json({ subscribed: false, email_masked: "pe***@example.com", changed });
  }),
];
