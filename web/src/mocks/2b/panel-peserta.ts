import { type HttpHandler, HttpResponse, http } from "msw";

/**
 * Handler MSW fase 2b jalur "panel-peserta". Dipasang sebelum handler dasar (mocks/handlers.ts) sehingga
 * menang untuk path yang sama. Ikuti kontrak openapi.yaml dan kode galat handler Go.
 *
 * Endpoint: participants/export (CSV/JSON), registrations/{id}/emails, emails/ticket/resend,
 * registrations/{id}/manual-payment, events/{eventId}/walkins. Data contoh berlabel "(contoh)".
 */

const p = (path: string) => `*${path}`;

function problem(status: number, code: string, detail: string, headers?: Record<string, string>) {
  return HttpResponse.json(
    { type: "about:blank", title: code, status, code, detail },
    { status, headers: { "Content-Type": "application/problem+json", ...headers } },
  );
}

const EXPORT_ROWS = [
  {
    no: 1,
    registration_id: "50000000-0000-4000-8000-000000000001",
    name: "Ayu Lestari (contoh)",
    npm: null,
    status: "confirmed",
    short_code: "K7M2QX9A",
    is_free: false,
    payment_method: "QRIS",
    registered_at: "2026-10-10T03:00:00Z",
    attended: true,
    checked_in_at: "2026-10-17T01:05:00Z",
    entry_method: "qr",
    certificate_serial: null,
    certificate_revoked: false,
  },
  {
    no: 2,
    registration_id: "50000000-0000-4000-8000-000000000002",
    name: "Bima Saputra (contoh)",
    npm: null,
    status: "confirmed",
    short_code: "P4D8LZ2C",
    is_free: false,
    payment_method: "MANUAL_CASH",
    registered_at: "2026-10-11T03:00:00Z",
    attended: false,
    checked_in_at: null,
    entry_method: null,
    certificate_serial: null,
    certificate_revoked: false,
  },
] as const;

function exportJson(eventId: string, status: string | null, attended: string | null) {
  const items = EXPORT_ROWS.filter(
    (r) =>
      (!status || r.status === status) && (attended === null || String(r.attended) === attended),
  ).map((r, i) => ({ ...r, no: i + 1 }));
  return {
    event: {
      id: eventId,
      title: "Seminar Nasional Kepemimpinan (contoh)",
      starts_at: "2026-10-24T01:00:00Z",
      ends_at: "2026-10-24T05:00:00Z",
      requires_npm: false,
    },
    npm_included: false,
    generated_at: new Date().toISOString(),
    items,
  };
}

function exportCsv(json: ReturnType<typeof exportJson>): string {
  const head =
    "No,Nama di sertifikat,Status,Kode tiket,Metode bayar,Waktu daftar (WIB),Hadir,Waktu hadir (WIB),Metode masuk,Nomor sertifikat";
  const lines = json.items.map((r) =>
    [
      r.no,
      r.name,
      r.status,
      r.short_code ?? "",
      r.payment_method ?? "",
      r.registered_at,
      r.attended ? "Ya" : "Tidak",
      r.checked_in_at ?? "",
      r.entry_method ?? "",
      "",
    ].join(","),
  );
  return `﻿${[head, ...lines].join("\r\n")}\r\n`;
}

function emails(registrationId: string) {
  return {
    registration_id: registrationId,
    ticket: {
      state: "sent",
      label: "Terkirim",
      level: "info",
      last_at: "2026-10-12T02:00:00Z",
      sent_at: "2026-10-12T02:00:05Z",
    },
    certificate: {
      state: "none",
      label: "Belum ada sertifikat",
      hint: "Sertifikat terbit setelah event ditutup.",
      level: "info",
      last_at: null,
      sent_at: null,
    },
    ticket_resend: {
      allowed: true,
      limit_24h: 3,
      used_24h: 0,
      next_allowed_at: null,
    },
    items: [
      {
        template: "ticket_ready",
        template_label: "Tiket siap",
        status: "sent",
        reason: null,
        status_label: "Terkirim",
        level: "info",
        to_masked: "ay***@example.com",
        resend: false,
        created_at: "2026-10-12T02:00:00Z",
        sent_at: "2026-10-12T02:00:05Z",
      },
    ],
    generated_at: new Date().toISOString(),
  };
}

const resendCount = new Map<string, number>();

type ManualBody = { method?: string; proof?: string; note?: string };

/** Sama dengan payment.ManualPayment.Normalize: 422 INVALID_METHOD / PROOF_REQUIRED / NOTE_REQUIRED. */
function validateManual(body: ManualBody | null | undefined) {
  const method = (body?.method ?? "").trim().toLowerCase();
  const proof = (body?.proof ?? "").trim().split(/\s+/).join(" ");
  const note = (body?.note ?? "").trim();
  if (method !== "cash" && method !== "transfer")
    return problem(
      422,
      "INVALID_METHOD",
      "Metode pembayaran manual harus cash (tunai) atau transfer.",
    );
  if (proof.length < 3 || proof.length > 100)
    return problem(
      422,
      "PROOF_REQUIRED",
      "Bukti pembayaran wajib diisi: nomor kuitansi atau referensi transfer, 3 sampai 100 karakter.",
    );
  if (note.length < 1 || note.length > 500)
    return problem(422, "NOTE_REQUIRED", "Catatan wajib diisi (maksimal 500 karakter).");
  return null;
}

function manualResult(registrationId: string, method: string) {
  return {
    payment_id: "60000000-0000-4000-8000-000000000001",
    merchant_ref: "EBH-MANUAL-CONTOH",
    registration_id: registrationId,
    registration_status: "confirmed",
    method: method === "transfer" ? "MANUAL_TRANSFER" : "MANUAL_CASH",
    amount_idr: 25000,
    paid_at: new Date().toISOString(),
    superseded_attempts: 0,
  };
}

export const handlers: HttpHandler[] = [
  http.get(p("/api/v1/orgs/:orgId/events/:eventId/participants/export"), ({ request, params }) => {
    const url = new URL(request.url);
    const json = exportJson(
      String(params.eventId),
      url.searchParams.get("status"),
      url.searchParams.get("attended"),
    );
    if (url.searchParams.get("format") === "json") return HttpResponse.json(json);
    return new HttpResponse(exportCsv(json), {
      headers: {
        "Content-Type": "text/csv; charset=utf-8",
        "Content-Disposition": 'attachment; filename="peserta-seminar-contoh-20261017-0900.csv"',
        "Cache-Control": "no-store",
      },
    });
  }),

  http.get(p("/api/v1/orgs/:orgId/registrations/:registrationId/emails"), ({ params }) =>
    HttpResponse.json(emails(String(params.registrationId))),
  ),

  http.post(
    p("/api/v1/orgs/:orgId/registrations/:registrationId/emails/ticket/resend"),
    ({ params }) => {
      const id = String(params.registrationId);
      const used = resendCount.get(id) ?? 0;
      if (used >= 3)
        return problem(429, "RESEND_LIMIT", "Batas kirim ulang 3 kali per 24 jam tercapai.", {
          "Retry-After": "3600",
        });
      resendCount.set(id, used + 1);
      return HttpResponse.json(
        {
          status: "queued",
          resend_id: "70000000-0000-4000-8000-000000000001",
          used_24h: used + 1,
          remaining_24h: Math.max(3 - used - 1, 0),
        },
        { status: 202 },
      );
    },
  ),

  http.post(
    p("/api/v1/orgs/:orgId/registrations/:registrationId/manual-payment"),
    async ({ request, params }) => {
      const body = (await request.json().catch(() => null)) as ManualBody | null;
      const invalid = validateManual(body);
      if (invalid) return invalid;
      return HttpResponse.json(
        manualResult(String(params.registrationId), String(body?.method).toLowerCase()),
        { status: 201 },
      );
    },
  ),

  http.post(p("/api/v1/orgs/:orgId/events/:eventId/walkins"), async ({ request }) => {
    const body = (await request.json().catch(() => null)) as {
      email?: string;
      npm?: string;
      full_name?: string;
      privacy_notice_version?: string;
      payment?: ManualBody | null;
    } | null;
    if (!body?.privacy_notice_version)
      return problem(
        422,
        "CONSENT_REQUIRED",
        "Peserta wajib menyetujui pemberitahuan privasi sebelum didaftarkan.",
      );
    const email = (body.email ?? "").trim().toLowerCase();
    if (!email && !(body.npm ?? "").trim())
      return problem(422, "IDENTITY_REQUIRED", "Isi email atau NPM peserta.");
    if (body.payment) {
      const invalid = validateManual(body.payment);
      if (invalid) return invalid;
    }
    const known = email.endsWith("@example.com") && !email.startsWith("baru");
    if (!known && !(body.full_name ?? "").trim())
      return problem(
        422,
        "FULL_NAME_REQUIRED",
        "Email ini belum punya akun. Isi nama lengkap peserta untuk membuat akun tamu.",
      );
    // Kontrak nyata (walkin.go): akun peserta yang sudah ada hanya lolos lewat jalur konfirmasi
    // pendaftaran online menunggu bayar (200 + pembayaran manual); tanpa itu 409 ACCOUNT_SELF_SERVICE.
    if (known && !body.payment)
      return problem(
        409,
        "ACCOUNT_SELF_SERVICE",
        "Email ini sudah terdaftar sebagai akun peserta. Minta peserta mendaftar sendiri lewat aplikasi, lalu catat pembayarannya di sini bila event berbayar.",
      );
    const [local = "pe", domain = "example.com"] = (email || "peserta@example.com").split("@");
    return HttpResponse.json(
      {
        account: known ? "existing" : "guest_created",
        user_id: "33333333-3333-4333-8333-333333333399",
        participant_name: body.full_name?.trim() || "Peserta Contoh",
        email_masked: `${local.slice(0, 2)}***@${domain}`,
        registration_id: "40000000-0000-4000-8000-000000000099",
        payment: body.payment
          ? manualResult("40000000-0000-4000-8000-000000000099", String(body.payment.method))
          : null,
        registration: { id: "40000000-0000-4000-8000-000000000099", status: "confirmed" },
      },
      { status: known ? 200 : 201 },
    );
  }),
];

/** Untuk tes: kosongkan penghitung kirim ulang. */
export function resetPanelPesertaMock(): void {
  resendCount.clear();
}
