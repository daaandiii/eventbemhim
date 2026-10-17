import type { HttpHandler } from "msw";
import { HttpResponse, http } from "msw/http";
import type { components } from "@/api/schema";
import type { PaymentChannel } from "@/api/types";
import { iso, makeChannels } from "@/mocks/data";
import { db } from "@/mocks/handlers";

/**
 * Handler MSW fase 2b jalur "checkout". Dipasang sebelum handler dasar (mocks/handlers.ts) sehingga
 * menang untuk path yang sama. Ikuti kontrak openapi.yaml dan kode galat handler Go
 * (backend/internal/payment: attempt.go, terms.go, receipt.go).
 *
 * `db` dibaca hanya di dalam resolver (impor melingkar dengan handlers.ts aman karena live binding).
 */

type Receipt = components["schemas"]["PaymentReceipt"];

const p = (path: string) => `*${path}`;

function problem(status: number, code: string, title: string, detail?: string) {
  return HttpResponse.json(
    { type: "about:blank", title, status, code, detail, request_id: "req-mock-2b-checkout" },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

function authed(request: Request): boolean {
  return db.loggedIn && Boolean(request.headers.get("Authorization")?.startsWith("Bearer "));
}

/** Sama dengan normalizePhone backend: 08xx, 628xx, +628xx; 9 sampai 13 digit nasional. */
function phoneValid(raw: string): boolean {
  const trimmed = raw.trim();
  if (!/^\+?[0-9 .-]+$/.test(trimmed)) return false;
  let n = trimmed.replace(/[ .-]/g, "");
  if (n.startsWith("+62")) n = `0${n.slice(3)}`;
  else if (n.startsWith("62")) n = `0${n.slice(2)}`;
  return n.startsWith("08") && n.length >= 9 && n.length <= 13;
}

/** Kanal contoh dengan group_key, requires_phone, dan payment_mode seperti backend fase 1. */
export function checkoutChannels(): PaymentChannel[] {
  const keyFor = (group: string, code: string): PaymentChannel["group_key"] => {
    if (code.startsWith("QRIS")) return "qris";
    if (group.includes("Virtual")) return "va";
    if (group.includes("Wallet")) return "ewallet";
    if (group.includes("Store")) return "retail";
    return "other";
  };
  const items: PaymentChannel[] = makeChannels().map((c) => ({
    ...c,
    group_key: keyFor(c.group, c.code),
    requires_phone: false,
  }));
  // OVO mewajibkan nomor HP (BL-02); tampil karena allowlist contoh eksplisit, bukan "*".
  const ovo: PaymentChannel = {
    code: "OVO",
    name: "OVO",
    group: "E-Wallet",
    group_key: "ewallet",
    type: "direct",
    fee_flat_idr: 0,
    fee_percent: 3,
    fee_customer_idr: 750,
    fee_minimum_idr: 750,
    fee_maximum_idr: null,
    minimum_amount_idr: 10000,
    maximum_amount_idr: null,
    icon_url: null,
    expiry_minutes: 45,
    requires_phone: true,
  };
  const retailAt = items.findIndex((c) => c.group_key === "retail");
  items.splice(retailAt < 0 ? items.length : retailAt, 0, ovo);
  return items;
}

function receiptFor(paymentId: string): Receipt | "conflict" | null {
  const reg = db.registrations.find((r) => r.payment?.id === paymentId);
  const payment = reg?.payment;
  if (!reg || !payment) return null;
  if (payment.status !== "PAID" && payment.status !== "REFUND") return "conflict";
  const fee = payment.fee_customer_idr ?? 0;
  return {
    receipt_number: payment.merchant_ref,
    payment_id: payment.id,
    registration_id: reg.id,
    status: payment.status === "REFUND" ? "refunded" : "paid",
    status_label: payment.status === "REFUND" ? "Dana dikembalikan" : "Lunas",
    org: {
      id: "10000000-0000-4000-8000-000000000001",
      name: reg.event.org_name ?? "",
      short_code: "BEM",
    },
    event: {
      id: reg.event.id,
      title: reg.event.title,
      venue: "Aula Kampus (contoh)",
      starts_at: reg.event.starts_at,
      ends_at: reg.event.ends_at,
    },
    participant_name: reg.certificate_name ?? db.me.full_name,
    price_idr: payment.amount_idr,
    fee_customer_idr: fee,
    total_idr: payment.total_idr,
    method: payment.method,
    method_label: payment.method_name ?? payment.method,
    source: "sandbox",
    source_label: "Tripay mode sandbox",
    merchant_ref: payment.merchant_ref,
    provider_ref: payment.provider_ref ?? null,
    paid_at: payment.paid_at ?? iso(0),
    refund: null,
    valid_as_proof: false,
    notice:
      "Data contoh mode sandbox: tidak ada uang sungguhan yang ditarik, sehingga kuitansi ini bukan bukti pembayaran.",
    issued_at: iso(0),
  };
}

export const handlers: HttpHandler[] = [
  http.get(p("/api/v1/payments/mode"), () => HttpResponse.json({ payment_mode: "sandbox" })),
  http.get(p("/api/v1/payments/channels"), () =>
    HttpResponse.json({ items: checkoutChannels(), cached_at: iso(0), payment_mode: "sandbox" }),
  ),
  // Validasi kontrak baru lalu teruskan ke handler dasar (resolver tanpa respons = lanjut).
  http.post(p("/api/v1/registrations/:id/payments"), async ({ request }) => {
    if (!authed(request)) return undefined;
    const body = (await request.clone().json()) as {
      method?: string;
      customer_phone?: string;
      terms_version?: string;
    };
    if (
      body.terms_version !== undefined &&
      !/^[0-9A-Za-z.-]{1,32}$/.test(body.terms_version.trim())
    ) {
      return problem(
        422,
        "INVALID_TERMS_VERSION",
        "Versi S&K tidak valid",
        "Versi syarat dan ketentuan tidak valid. Muat ulang halaman lalu coba lagi.",
      );
    }
    const channel = checkoutChannels().find((c) => c.code === body.method);
    if (channel?.requires_phone) {
      if (!body.customer_phone?.trim()) {
        return problem(
          422,
          "PHONE_REQUIRED",
          "Nomor HP wajib",
          "Nomor HP wajib diisi untuk metode pembayaran ini.",
        );
      }
      if (!phoneValid(body.customer_phone)) {
        return problem(
          422,
          "INVALID_PHONE",
          "Nomor HP tidak valid",
          "Nomor HP tidak valid. Gunakan format 08xx atau +62 dengan 9 sampai 13 digit.",
        );
      }
    }
    return undefined;
  }),
  http.get(p("/api/v1/payments/:paymentId/receipt"), ({ request, params }) => {
    if (!authed(request)) {
      return problem(
        401,
        "UNAUTHENTICATED",
        "Belum masuk",
        "Sesi Anda berakhir. Silakan masuk lagi.",
      );
    }
    const receipt = receiptFor(String(params.paymentId));
    if (receipt === null)
      return problem(404, "NOT_FOUND", "Tidak ditemukan", "Pembayaran tidak ditemukan.");
    if (receipt === "conflict") {
      return problem(
        409,
        "RECEIPT_NOT_AVAILABLE",
        "Kuitansi belum tersedia",
        "Bukti pembayaran hanya tersedia untuk pembayaran yang sudah lunas.",
      );
    }
    return HttpResponse.json(receipt, { headers: { "Cache-Control": "no-store" } });
  }),
];
