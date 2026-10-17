import type { HttpHandler } from "msw";
import { HttpResponse, http } from "msw/http";
import type {
  FinanceLedgerEntry,
  FinanceSummary,
  LedgerReconciliation,
  PaymentReceipt,
  PaymentReviewItem,
  RefundCase,
} from "@/features/panel/finance/types";

/**
 * Handler MSW fase 2b jalur "panel-keuangan". Dipasang sebelum handler dasar (mocks/handlers.ts) sehingga
 * menang untuk path yang sama. Ikuti kontrak openapi.yaml dan kode galat handler Go
 * (backend/internal/ledger/{refunds,handlers,reconcile,report}.go, internal/payment/{review,receipt}.go).
 * Semua nama di sini data contoh (seed), bukan peserta sungguhan.
 */

const p = (path: string) => `*/api/v1${path}`;
const now = () => new Date().toISOString();

function problem(status: number, code: string, detail: string) {
  return HttpResponse.json(
    { type: "about:blank", title: detail, status, code, detail, request_id: "req-mock-keuangan" },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

const EVENT_ID = "22222222-2222-4222-8222-222222222222";
const EVENT_TITLE = "Seminar Nasional Kepemimpinan (contoh)";

function seedRefunds(): RefundCase[] {
  const base = {
    event_id: EVENT_ID,
    event_title: EVENT_TITLE,
    payment_method: "QRIS",
    payment_provider: "tripay",
    payment_status: "PAID" as const,
    paid_at: "2026-10-15T03:10:00Z",
    payment_total_idr: 25750,
    fee_customer_idr: 750,
    fee_merchant_idr: 750,
    method: null,
    note: null,
    completed_at: null,
    decided_at: null,
    reason_note: null,
  };
  return [
    {
      ...base,
      id: "rf-0001",
      payment_id: "pay-0001",
      registration_id: "reg-0001",
      participant_name: "Rani Peserta Contoh",
      participant_email_masked: "r***@example.com",
      registration_status: "confirmed",
      merchant_ref: "EBH-DEMO-0001",
      provider_ref: "DEV-T0001",
      amount: 25000,
      reason: "duplicate_payment",
      reason_label: "Pembayaran ganda",
      status: "pending",
      status_label: "Menunggu keputusan panitia",
      created_at: "2026-10-15T03:12:00Z",
    },
    {
      ...base,
      id: "rf-0002",
      payment_id: "pay-0002",
      registration_id: "reg-0002",
      participant_name: "Bima Peserta Contoh",
      participant_email_masked: "b***@example.com",
      registration_status: "expired",
      merchant_ref: "EBH-DEMO-0002",
      provider_ref: "DEV-T0002",
      amount: 25000,
      reason: "late_payment_full",
      reason_label: "Bayar setelah kuota penuh",
      status: "declined",
      status_label: "Tidak dikembalikan",
      note: "Peserta sudah dihubungi dan setuju dana dialihkan sebagai donasi kegiatan.",
      decided_at: "2026-10-16T02:00:00Z",
      created_at: "2026-10-15T05:00:00Z",
    },
    {
      ...base,
      id: "rf-0003",
      payment_id: "pay-0003",
      registration_id: "reg-0003",
      participant_name: "Sari Peserta Contoh",
      participant_email_masked: "s***@example.com",
      registration_status: "cancelled",
      merchant_ref: "EBH-DEMO-0003",
      provider_ref: "DEV-T0003",
      amount: 25000,
      reason: "event_cancelled",
      reason_label: "Event dibatalkan",
      status: "completed",
      status_label: "Dikembalikan",
      method: "Transfer BRI",
      note: "Ditransfer 16 Okt 2026.",
      completed_at: "2026-10-16T04:00:00Z",
      decided_at: "2026-10-16T04:00:00Z",
      created_at: "2026-10-14T05:00:00Z",
    },
  ];
}

function seedReviews(): PaymentReviewItem[] {
  return [
    {
      payment_id: "pay-0101",
      org_id: "org",
      org_name: "BEM Contoh",
      event_id: EVENT_ID,
      event_title: EVENT_TITLE,
      registration_id: "reg-0101",
      registration_status: "pending_payment",
      participant_name: "Dewi Peserta Contoh",
      participant_email_masked: "d***@example.com",
      merchant_ref: "EBH-DEMO-0101",
      provider_ref: "DEV-T0101",
      provider: "tripay",
      method: "BRIVA",
      status: "PAID",
      amount_idr: 25000,
      fee_customer_idr: 4250,
      fee_merchant_idr: 0,
      total_amount_idr: 29000,
      amount_received_idr: 29000,
      paid_at: "2026-10-16T06:00:00Z",
      sandbox: true,
      review_open: true,
      review_reason: "amount_mismatch",
      review_reason_label: "Nominal dari Tripay tidak cocok",
      flagged_at: "2026-10-16T06:01:00Z",
      recheck_count: 0,
      next_recheck_at: null,
      last_checked_at: null,
      resolution: null,
      resolved_at: null,
      review_note: null,
      allowed_actions: ["recheck", "accept", "refund", "dismiss"],
      updated_at: "2026-10-16T06:01:00Z",
    },
    {
      payment_id: "pay-0102",
      org_id: "org",
      org_name: "BEM Contoh",
      event_id: EVENT_ID,
      event_title: EVENT_TITLE,
      registration_id: "reg-0102",
      registration_status: "expired",
      participant_name: "Eko Peserta Contoh",
      participant_email_masked: "e***@example.com",
      merchant_ref: "EBH-DEMO-0102",
      provider_ref: "DEV-T0102",
      provider: "tripay",
      method: "QRIS",
      status: "EXPIRED",
      amount_idr: 25000,
      total_amount_idr: 25750,
      expires_at: "2026-10-15T08:00:00Z",
      sandbox: true,
      review_open: true,
      review_reason: "provider_unreachable",
      review_reason_label: "Tripay tidak bisa dihubungi saat kedaluwarsa",
      flagged_at: "2026-10-15T08:00:00Z",
      recheck_count: 3,
      next_recheck_at: "2026-10-17T08:00:00Z",
      last_checked_at: "2026-10-16T20:00:00Z",
      allowed_actions: ["recheck", "dismiss"],
      updated_at: "2026-10-16T20:00:00Z",
    },
  ];
}

function seedLedger(): FinanceLedgerEntry[] {
  const e = (over: Partial<FinanceLedgerEntry> & Pick<FinanceLedgerEntry, "id">) => ({
    org_id: "org",
    event_id: EVENT_ID,
    event_title: EVENT_TITLE,
    amount: 25000,
    direction: "in" as const,
    kind: "ticket_income",
    source_type: "payment",
    source_id: "pay",
    reverses_entry_id: null,
    reversed_by: null,
    description: "Tiket EBH-DEMO-0001",
    occurred_at: "2026-10-15T03:10:00Z",
    created_at: "2026-10-15T03:10:00Z",
    ...over,
  });
  return [
    e({
      id: "led-0004",
      kind: "payout",
      direction: "out",
      amount: 200000,
      source_type: "manual",
      description: "Setor ke bendahara BEM (contoh)",
      funds_source: "merchant",
      occurred_at: "2026-10-16T09:00:00Z",
    }),
    e({
      id: "led-0003",
      kind: "expense",
      direction: "out",
      amount: 150000,
      source_type: "manual",
      description: "Konsumsi pemateri (contoh)",
      occurred_at: "2026-10-16T05:00:00Z",
    }),
    e({
      id: "led-0002",
      kind: "sponsor",
      amount: 500000,
      source_type: "manual",
      description: "Sponsor Koperasi Mahasiswa (contoh)",
      occurred_at: "2026-10-14T05:00:00Z",
    }),
    e({ id: "led-0001" }),
  ];
}

export const keuanganDb = {
  refunds: seedRefunds(),
  reviews: seedReviews(),
  ledger: seedLedger(),
};

export function resetPanelKeuanganDb(): void {
  keuanganDb.refunds = seedRefunds();
  keuanganDb.reviews = seedReviews();
  keuanganDb.ledger = seedLedger();
}

function noteOf(v: unknown): string | null {
  if (typeof v !== "string") return null;
  const s = v.trim();
  return s && [...s].length <= 500 ? s : null;
}

function ledgerSummary(items: FinanceLedgerEntry[]) {
  const total_in = items.filter((x) => x.direction === "in").reduce((a, x) => a + x.amount, 0);
  const total_out = items.filter((x) => x.direction === "out").reduce((a, x) => a + x.amount, 0);
  return { total_in, total_out, net: total_in - total_out };
}

function financeSummary(): FinanceSummary {
  const sum = (kind: string) =>
    keuanganDb.ledger
      .filter((x) => x.kind === kind && !x.reversed_by && !x.reverses_entry_id)
      .reduce((a, x) => a + x.amount, 0);
  const entries = (kind: string) =>
    keuanganDb.ledger
      .filter((x) => x.kind === kind && !x.reverses_entry_id)
      .map((x): FinanceSummary["sponsors"][number] => ({
        id: x.id,
        description: x.description,
        amount_idr: x.amount,
        occurred_at: x.occurred_at,
        reversed: Boolean(x.reversed_by),
        funds_source:
          x.funds_source === "merchant"
            ? "merchant"
            : x.funds_source === "manual"
              ? "manual"
              : undefined,
      }));
  const ticket = sum("ticket_income");
  const net = ticket + sum("sponsor") - sum("expense");
  const pending = keuanganDb.refunds.filter((r) => r.status === "pending");
  return {
    event: {
      id: EVENT_ID,
      title: EVENT_TITLE,
      venue: "Aula Utama (contoh)",
      status: "published",
      starts_at: "2026-10-24T02:00:00Z",
      ends_at: "2026-10-24T06:00:00Z",
      price_idr: 25000,
      capacity: 150,
      org_name: "BEM Contoh",
    },
    participants: {
      registrations: 14,
      confirmed: 10,
      pending_payment: 2,
      cancelled: 1,
      expired: 1,
      refunded: 0,
      paid_online: 0,
      paid_sandbox: 8,
      paid_manual: 1,
      free: 0,
      attended: 7,
      attended_by_method: { qr: 6, manual: 1 },
      certificates_issued: 0,
      certificates_revoked: 0,
    },
    finance: {
      ticket_income_idr: ticket,
      ticket_income_online_idr: 0,
      ticket_income_manual_idr: 0,
      ticket_income_sandbox_idr: ticket,
      customer_fee_idr: 750,
      fee_idr: 0,
      sponsor_idr: sum("sponsor"),
      expense_idr: sum("expense"),
      refund_idr: 25000,
      refund_pending_count: pending.length,
      refund_pending_idr: pending.reduce((a, r) => a + r.amount, 0),
      refund_declined_count: keuanganDb.refunds.filter((r) => r.status === "declined").length,
      net_idr: net,
      payout_idr: sum("payout"),
      balance_idr: net - sum("payout"),
    },
    sponsors: entries("sponsor"),
    expenses: entries("expense"),
    payouts: entries("payout"),
    notes: [
      `Pemasukan tiket Rp${ticket.toLocaleString("id-ID")} berasal dari pembayaran mode sandbox atau data simulasi, bukan uang sungguhan.`,
    ],
    payment_mode: "sandbox",
    audit_seq: 42,
    generated_at: now(),
  };
}

function reconciliation(): LedgerReconciliation {
  const payout = (src: string) =>
    keuanganDb.ledger
      .filter(
        (x) =>
          x.kind === "payout" && x.funds_source === src && !x.reverses_entry_id && !x.reversed_by,
      )
      .reduce((a, x) => a + x.amount, 0);
  const s = ledgerSummary(keuanganDb.ledger);
  return {
    online: {
      count: 0,
      gross_idr: 0,
      price_idr: 0,
      fee_customer_idr: 0,
      fee_merchant_idr: 0,
      received_idr: 0,
    },
    sandbox: { count: 8, price_idr: 200000 },
    manual: { count: 1, cash_idr: 25000, transfer_idr: 0 },
    refunds: {
      completed_online_idr: 0,
      completed_manual_idr: 0,
      completed_sandbox_idr: 25000,
      pending_count: keuanganDb.refunds.filter((r) => r.status === "pending").length,
      pending_idr: 25000,
      declined_count: keuanganDb.refunds.filter((r) => r.status === "declined").length,
    },
    payouts: {
      count: keuanganDb.ledger.filter((x) => x.kind === "payout").length,
      merchant_idr: payout("merchant"),
      manual_idr: payout("manual"),
    },
    ledger: s,
    held: {
      merchant_idr: Math.max(0, 0 - payout("merchant")),
      manual_idr: 25000 - payout("manual"),
    },
    checks: [
      {
        code: "paid_without_ledger",
        ok: true,
        detail: "0 pembayaran lunas belum tercatat sebagai pemasukan tiket di buku kas.",
      },
      {
        code: "ticket_income_matches_payments",
        ok: true,
        detail: "Pemasukan tiket di buku kas Rp225.000, harga tiket pembayaran lunas Rp225.000.",
      },
      {
        code: "fee_matches_payments",
        ok: true,
        detail: "Biaya Tripay di buku kas Rp0, biaya merchant pada pembayaran lunas Rp0.",
      },
      {
        code: "refund_ledger_matches_refunds",
        ok: true,
        detail: "Refund di buku kas Rp25.000, pengecualian yang sudah dikembalikan Rp25.000.",
      },
      {
        code: "payments_need_review",
        ok: keuanganDb.reviews.every((r) => !r.review_open),
        detail: `${keuanganDb.reviews.filter((r) => r.review_open).length} pembayaran ditandai perlu ditinjau (mis. nominal dari Tripay tidak cocok).`,
      },
    ],
    payment_mode: "sandbox",
    generated_at: now(),
  };
}

function receipt(paymentId: string): PaymentReceipt | null {
  const refund = keuanganDb.refunds.find((r) => r.payment_id === paymentId);
  const review = keuanganDb.reviews.find((r) => r.payment_id === paymentId);
  if (!refund && !review) return null;
  const name = refund?.participant_name ?? review?.participant_name ?? "";
  return {
    receipt_number: refund?.merchant_ref ?? review?.merchant_ref ?? "",
    payment_id: paymentId,
    registration_id: refund?.registration_id ?? review?.registration_id ?? "",
    status: refund
      ? refund.status === "completed"
        ? "refunded"
        : refund.status === "declined"
          ? "refund_declined"
          : "refund_pending"
      : "paid",
    status_label: refund ? (refund.status_label ?? "") : "Lunas",
    org: { id: "org", name: "BEM Contoh", short_code: "BEM" },
    event: {
      id: EVENT_ID,
      title: EVENT_TITLE,
      venue: "Aula Utama (contoh)",
      starts_at: "2026-10-24T02:00:00Z",
      ends_at: "2026-10-24T06:00:00Z",
    },
    participant_name: name,
    price_idr: 25000,
    fee_customer_idr: 750,
    total_idr: 25750,
    method: "QRIS",
    method_label: "QRIS",
    source: "sandbox",
    source_label: "Tripay sandbox",
    merchant_ref: refund?.merchant_ref ?? review?.merchant_ref ?? "",
    provider_ref: refund?.provider_ref ?? review?.provider_ref ?? null,
    paid_at: "2026-10-15T03:10:00Z",
    refund: refund
      ? {
          status: refund.status as "pending" | "completed" | "declined",
          status_label: refund.status_label ?? "",
          reason: refund.reason,
          reason_label: refund.reason_label ?? "",
          amount_idr: refund.amount,
          decided_at: refund.decided_at ?? null,
        }
      : null,
    valid_as_proof: false,
    notice:
      "Pembayaran mode sandbox: tidak ada uang yang ditarik. Dokumen ini bukan bukti pembayaran sah.",
    issued_at: now(),
  };
}

export const handlers: HttpHandler[] = [
  http.get(p("/orgs/:orgId/refunds"), ({ request }) => {
    const url = new URL(request.url);
    const status = url.searchParams.get("status") ?? "";
    if (status && !["pending", "completed", "declined"].includes(status)) {
      return problem(400, "INVALID_QUERY", "Parameter status tidak valid.");
    }
    const limit = Number(url.searchParams.get("limit") ?? 50);
    const all = keuanganDb.refunds.filter((r) => !status || r.status === status);
    const start = Number(url.searchParams.get("cursor") ?? 0) || 0;
    const items = all.slice(start, start + limit);
    const next = start + limit < all.length ? String(start + limit) : null;
    return HttpResponse.json({
      items,
      pagination: { next_cursor: next, limit, total: all.length },
    });
  }),
  http.post(p("/orgs/:orgId/refunds/:refundId/decide"), async ({ params, request }) => {
    const r = keuanganDb.refunds.find((x) => x.id === params.refundId);
    if (!r) return problem(404, "NOT_FOUND", "Refund tidak ditemukan.");
    const body = (await request.json()) as { decision?: string; method?: string; note?: string };
    if (body.decision !== "refunded" && body.decision !== "not_refunded") {
      return problem(
        422,
        "INVALID_DECISION",
        "Keputusan harus refunded (dana dikembalikan) atau not_refunded (tidak dikembalikan).",
      );
    }
    const note = noteOf(body.note);
    if (!note) {
      return problem(
        422,
        "NOTE_REQUIRED",
        body.decision === "not_refunded"
          ? "Alasan tidak dikembalikan wajib diisi (maksimal 500 karakter)."
          : "Catatan wajib diisi (maksimal 500 karakter).",
      );
    }
    const method = (body.method ?? "").trim() || "manual_transfer";
    if (body.decision === "refunded" && [...method].length > 50) {
      return problem(422, "INVALID_METHOD", "Metode pengembalian maksimal 50 karakter.");
    }
    if (r.status === "completed")
      return problem(409, "ALREADY_COMPLETED", "Refund ini sudah ditandai dikembalikan.");
    if (r.status === "declined" && body.decision === "not_refunded") {
      return problem(
        409,
        "ALREADY_DECIDED",
        "Pengecualian ini sudah diputuskan tidak dikembalikan.",
      );
    }
    const t = now();
    if (body.decision === "refunded") {
      Object.assign(r, {
        status: "completed",
        status_label: "Dikembalikan",
        method,
        note,
        completed_at: t,
        decided_at: t,
      });
    } else {
      Object.assign(r, {
        status: "declined",
        status_label: "Tidak dikembalikan",
        note,
        decided_at: t,
      });
    }
    return HttpResponse.json({
      id: r.id,
      status: r.status,
      decision: body.decision,
      ledger_entry_id: body.decision === "refunded" ? `led-rev-${r.id}` : null,
    });
  }),
  http.post(p("/orgs/:orgId/refunds/:refundId/mark-completed"), async ({ params, request }) => {
    const r = keuanganDb.refunds.find((x) => x.id === params.refundId);
    if (!r) return problem(404, "NOT_FOUND", "Refund tidak ditemukan.");
    const body = (await request.json()) as { method?: string; note?: string };
    const note = noteOf(body.note);
    if (!note) return problem(422, "NOTE_REQUIRED", "Catatan wajib diisi (maksimal 500 karakter).");
    if (r.status === "completed")
      return problem(409, "ALREADY_COMPLETED", "Refund ini sudah ditandai dikembalikan.");
    const t = now();
    Object.assign(r, {
      status: "completed",
      status_label: "Dikembalikan",
      method: body.method?.trim() || "manual_transfer",
      note,
      completed_at: t,
      decided_at: t,
    });
    return HttpResponse.json({ id: r.id, status: "completed", ledger_entry_id: `led-rev-${r.id}` });
  }),
  http.get(p("/orgs/:orgId/payments/review"), ({ request }) => {
    const url = new URL(request.url);
    const state = url.searchParams.get("state") || "open";
    if (state !== "open" && state !== "resolved") {
      return problem(
        400,
        "INVALID_QUERY",
        "Parameter state (open atau resolved), event_id, limit (1-200), atau cursor tidak valid.",
      );
    }
    const eventId = url.searchParams.get("event_id");
    const items = keuanganDb.reviews.filter(
      (r) => r.review_open === (state === "open") && (!eventId || r.event_id === eventId),
    );
    return HttpResponse.json({
      items,
      pagination: { next_cursor: null, limit: 50, total: items.length },
    });
  }),
  http.post(p("/orgs/:orgId/payments/:paymentId/review"), async ({ params, request }) => {
    const item = keuanganDb.reviews.find((x) => x.payment_id === params.paymentId);
    if (!item) return problem(404, "NOT_FOUND", "Pembayaran tidak ditemukan.");
    const body = (await request.json()) as { action?: string; note?: string };
    const action = body.action ?? "";
    if (!["recheck", "accept", "refund", "dismiss"].includes(action)) {
      return problem(
        422,
        "INVALID_ACTION",
        "Aksi harus recheck (cek ulang), accept (terima), refund (catat refund), atau dismiss (tandai selesai).",
      );
    }
    const note = noteOf(body.note);
    if (action !== "recheck" && !note) {
      return problem(
        422,
        "NOTE_REQUIRED",
        "Catatan keputusan wajib diisi (maksimal 500 karakter).",
      );
    }
    if (!item.review_open) {
      return problem(
        409,
        "REVIEW_NOT_OPEN",
        "Pembayaran ini tidak sedang menunggu tinjauan. Muat ulang daftar.",
      );
    }
    if ((action === "accept" || action === "refund") && item.status !== "PAID") {
      return problem(
        409,
        "PROVIDER_NOT_PAID",
        "Tripay belum melaporkan pembayaran ini lunas, jadi belum bisa diterima atau dicatat sebagai refund.",
      );
    }
    const t = now();
    let refundId: string | undefined;
    if (action === "recheck") {
      item.recheck_count += 1;
      item.last_checked_at = t;
    } else {
      const labels: Record<string, string> = {
        accept: "Diterima panitia",
        refund: "Dicatat sebagai refund",
        dismiss: "Ditandai selesai",
      };
      const res: Record<string, string> = {
        accept: "accepted",
        refund: "refund",
        dismiss: "dismissed",
      };
      Object.assign(item, {
        review_open: false,
        resolution: res[action],
        resolution_label: labels[action],
        resolved_at: t,
        review_note: note,
        allowed_actions: [],
      });
      if (action === "refund") {
        refundId = `rf-${item.payment_id}`;
        keuanganDb.refunds.unshift({
          id: refundId,
          payment_id: item.payment_id,
          registration_id: item.registration_id,
          event_id: item.event_id,
          event_title: item.event_title,
          participant_name: item.participant_name,
          participant_email_masked: item.participant_email_masked,
          merchant_ref: item.merchant_ref,
          provider_ref: item.provider_ref,
          payment_method: item.method,
          amount: item.amount_idr,
          reason: "manual",
          reason_label: "Keputusan panitia",
          reason_note: note,
          status: "pending",
          status_label: "Menunggu keputusan panitia",
          method: null,
          note: null,
          completed_at: null,
          created_at: t,
        });
      }
    }
    return HttpResponse.json({
      payment_id: item.payment_id,
      action,
      provider_status: item.status,
      review_open: item.review_open,
      ...(refundId ? { refund_id: refundId } : {}),
      item,
    });
  }),
  http.get(p("/orgs/:orgId/events/:eventId/finance-summary"), () =>
    HttpResponse.json(financeSummary()),
  ),
  http.get(p("/orgs/:orgId/events/:eventId/payments/export"), ({ request }) => {
    const format = new URL(request.url).searchParams.get("format") ?? "csv";
    if (format === "json") {
      return HttpResponse.json({
        event: financeSummary().event,
        payment_mode: "sandbox",
        generated_at: now(),
        items: [],
        totals: {},
      });
    }
    return new HttpResponse("﻿No,Nama,Kelas\r\n1,Rani Peserta Contoh,sandbox\r\n", {
      headers: {
        "Content-Type": "text/csv; charset=utf-8",
        "Content-Disposition": 'attachment; filename="pembayaran.csv"',
      },
    });
  }),
  http.get(p("/orgs/:orgId/ledger"), () =>
    HttpResponse.json({
      items: keuanganDb.ledger,
      summary: ledgerSummary(keuanganDb.ledger),
      next_before: null,
    }),
  ),
  http.post(p("/orgs/:orgId/ledger/payout"), async ({ request }) => {
    const body = (await request.json()) as {
      amount?: number;
      description?: string;
      event_id?: string;
      occurred_at?: string;
      funds_source?: string;
    };
    const src = body.funds_source ?? "merchant";
    if (src !== "merchant" && src !== "manual") {
      return problem(
        422,
        "INVALID_FUNDS_SOURCE",
        "Sumber dana harus merchant (saldo Tripay) atau manual (uang tunai/transfer yang diterima panitia).",
      );
    }
    if (
      !Number.isInteger(body.amount) ||
      (body.amount ?? 0) <= 0 ||
      (body.amount ?? 0) > 1_000_000_000
    ) {
      return problem(
        422,
        "INVALID_AMOUNT",
        "Nominal harus lebih dari Rp0 dan paling banyak Rp1.000.000.000.",
      );
    }
    const desc = (body.description ?? "").trim();
    if (!desc || [...desc].length > 300) {
      return problem(422, "INVALID_DESCRIPTION", "Keterangan wajib diisi (maksimal 300 karakter).");
    }
    const id = `led-${Date.now()}`;
    keuanganDb.ledger.unshift({
      id,
      org_id: "org",
      event_id: body.event_id ?? null,
      event_title: body.event_id ? EVENT_TITLE : null,
      amount: body.amount ?? 0,
      direction: "out",
      kind: "payout",
      source_type: "manual",
      source_id: id,
      reverses_entry_id: null,
      reversed_by: null,
      description: desc,
      occurred_at: body.occurred_at ?? now(),
      created_at: now(),
      funds_source: src,
    });
    return HttpResponse.json(
      { id, kind: "payout", direction: "out", amount: body.amount, funds_source: src },
      { status: 201 },
    );
  }),
  http.post(p("/orgs/:orgId/ledger/:entryId/reverse"), async ({ params, request }) => {
    const entry = keuanganDb.ledger.find((x) => x.id === params.entryId);
    if (!entry) return problem(404, "NOT_FOUND", "Entri tidak ditemukan.");
    const body = (await request.json()) as { note?: string };
    if (!noteOf(body.note))
      return problem(422, "NOTE_REQUIRED", "Catatan wajib diisi (maksimal 500 karakter).");
    if (!["sponsor", "expense", "payout"].includes(entry.kind) || entry.reverses_entry_id) {
      return problem(
        422,
        "NOT_REVERSIBLE",
        "Hanya entri sponsor, pengeluaran, atau setoran ke bendahara yang bisa dibalik di sini. Pemasukan tiket dibalik lewat refund.",
      );
    }
    if (entry.reversed_by)
      return problem(409, "ALREADY_REVERSED", "Entri ini sudah pernah dibalik.");
    const id = `led-rev-${entry.id}`;
    entry.reversed_by = id;
    keuanganDb.ledger.unshift({
      ...entry,
      id,
      direction: entry.direction === "in" ? "out" : "in",
      source_type: "reversal",
      reverses_entry_id: entry.id,
      reversed_by: null,
      description: `Pembalik: ${entry.description}`,
      occurred_at: now(),
      created_at: now(),
    });
    return HttpResponse.json({ id, reverses_entry_id: entry.id }, { status: 201 });
  }),
  http.get(p("/orgs/:orgId/ledger/reconciliation"), () => HttpResponse.json(reconciliation())),
  http.get(p("/orgs/:orgId/payments/:paymentId/receipt"), ({ params }) => {
    const r = receipt(String(params.paymentId));
    if (!r) return problem(404, "NOT_FOUND", "Pembayaran tidak ditemukan.");
    const review = keuanganDb.reviews.find((x) => x.payment_id === params.paymentId);
    if (review && review.status !== "PAID" && review.status !== "REFUND") {
      return problem(
        409,
        "RECEIPT_NOT_AVAILABLE",
        "Bukti pembayaran hanya tersedia untuk pembayaran yang sudah lunas.",
      );
    }
    return HttpResponse.json(r);
  }),
];
