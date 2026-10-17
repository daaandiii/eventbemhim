import { ApiError, errorMessage } from "@/api/client";
import type { Payment, Registration } from "@/api/types";
import { type CopyKey, t } from "@/copy/id";

/**
 * Aturan checkout fase 2b yang tidak bergantung pada React: validasi nomor HP (sama dengan
 * normalizePhone backend), pemetaan galat POST /registrations/{id}/payments ke salinan dengan
 * langkah lanjut, status kasus pengembalian dana, dan ketersediaan kuitansi.
 */

/** Nomor HP bentuk nasional 08xx (9 sampai 13 digit) atau null bila format salah. */
export function normalizePhone(raw: string): string | null {
  const trimmed = raw.trim();
  let out = "";
  for (let i = 0; i < trimmed.length; i++) {
    const ch = trimmed[i] as string;
    if (ch >= "0" && ch <= "9") out += ch;
    else if (ch === "+" && i === 0) out += ch;
    else if (ch === " " || ch === "-" || ch === ".") continue;
    else return null;
  }
  if (out.startsWith("+62")) out = `0${out.slice(3)}`;
  else if (out.startsWith("62")) out = `0${out.slice(2)}`;
  if (!out.startsWith("08") || out.length < 9 || out.length > 13) return null;
  return out;
}

/** Galat isian nomor HP sebelum dikirim; null bila valid. */
export function phoneError(raw: string): CopyKey | null {
  if (raw.trim() === "") return "checkout.phone.required";
  return normalizePhone(raw) ? null : "checkout.phone.invalid";
}

export type CheckoutErrorField = "phone" | "terms";

export type CheckoutErrorView = {
  /** Kalimat utama (judul Alert atau pesan di bawah field). */
  message: string;
  /** Langkah lanjut yang jelas untuk peserta. */
  next?: string;
  /** Galat ditampilkan inline di field ini, bukan sebagai Alert. */
  field?: CheckoutErrorField;
  /** Batas kode bayar tercapai: sembunyikan "Ganti metode". */
  limitReached?: boolean;
  /** Pembayaran sebelumnya sedang ditinjau: tampilkan keadaan tinjauan, tanpa ajakan bayar. */
  underReview?: boolean;
  /** Halaman perlu dimuat ulang (versi S&K berubah). */
  reload?: boolean;
};

/** Galat POST pembayaran ke tampilan dengan salinan dan langkah lanjut (BL-63, BL-64, BL-45). */
export function checkoutErrorView(error: unknown): CheckoutErrorView {
  const code = error instanceof ApiError ? error.code : undefined;
  switch (code) {
    case "PHONE_REQUIRED":
      return { message: t("checkout.phone.required"), field: "phone" };
    case "INVALID_PHONE":
      return { message: t("checkout.phone.invalid"), field: "phone" };
    case "INVALID_TERMS_VERSION":
      return {
        message: t("checkout.err.terms"),
        next: t("checkout.err.terms.next"),
        reload: true,
      };
    case "IDEMPOTENCY_KEY_REUSED":
      return { message: t("checkout.err.keyReused") };
    case "PAYMENT_ATTEMPTS_EXCEEDED":
      return {
        message: t("checkout.err.attemptsExceeded"),
        next: t("checkout.err.attemptsExceeded.next"),
        limitReached: true,
      };
    case "PAYMENT_WINDOW_TOO_SHORT":
      return { message: t("checkout.err.windowShort"), next: t("checkout.err.windowShort.next") };
    case "PAYMENT_WINDOW_ENDED":
      return {
        message: t("checkout.err.windowEnded"),
        next: t("checkout.err.windowEnded.next"),
        limitReached: true,
      };
    case "PAYMENT_UNDER_REVIEW":
      return {
        message: t("checkout.err.underReview"),
        next: t("checkout.err.underReview.next"),
        underReview: true,
      };
    case "PAYMENT_BUSY":
      return { message: t("checkout.err.busy") };
    case "PAYMENT_CREATE_FAILED":
      return { message: t("err.payment.createFailed") };
    default:
      if (error instanceof ApiError && error.status >= 500) {
        return { message: t("err.payment.down") };
      }
      return { message: errorMessage(error) };
  }
}

/**
 * Pembayaran belum lunas yang sedang ditinjau panitia (BL-58). Peserta tidak perlu membayar
 * lagi, jadi pemilih kanal, ajakan bayar, dan pembatalan disembunyikan.
 */
export function isUnderReview(payment: Payment | null | undefined): boolean {
  return Boolean(payment && payment.under_review === true && payment.status !== "PAID");
}

/** Kuitansi hanya untuk pembayaran yang pernah lunas (PAID atau REFUND). */
export function receiptAvailable(payment: Payment | null | undefined): payment is Payment {
  return Boolean(payment && (payment.status === "PAID" || payment.status === "REFUND"));
}

export function receiptHref(paymentId: string): string {
  return `/app/pembayaran/${encodeURIComponent(paymentId)}/kuitansi`;
}

export type RegistrationRefund = NonNullable<Registration["refunds"]>[number];

/**
 * pending | completed | declined. Status lain (nilai baru dari panel refund) menjadi "unknown"
 * dan dirender netral tanpa mengklaim keputusan apa pun soal dana.
 */
export type RefundState = "pending" | "completed" | "declined" | "unknown";

export function refundState(status: string | null | undefined): RefundState {
  if (status === "pending") return "pending";
  if (status === "completed") return "completed";
  if (status === "declined") return "declined";
  return "unknown";
}

/**
 * Pendaftaran sedang ditinjau: pembayaran terbaru di-hold, atau flag tingkat pendaftaran
 * (payment_under_review, belum ada di kontrak; dibaca toleran) menandai pembayaran lain yang
 * ditahan. Flag ini menutup kasus attempt lama yang dibayar terlambat saat reg.payment menunjuk
 * attempt baru yang masih UNPAID.
 */
export function registrationUnderReview(reg: Registration): boolean {
  const flag = (reg as Registration & { payment_under_review?: unknown }).payment_under_review;
  return isUnderReview(reg.payment) || flag === true;
}

const KNOWN_REASON: Record<string, CopyKey> = {
  event_cancelled: "status.refundReason.event_cancelled",
  late_payment_full: "status.refundReason.late_payment_full",
  duplicate_payment: "status.refundReason.duplicate_payment",
  manual: "checkout.refund.reason.manual",
  provider_refund: "checkout.refund.reason.provider_refund",
};

/** Label alasan kasus; alasan tak dikenal dirender netral. */
export function refundReasonLabel(reason: string | null | undefined): string {
  const key = reason ? KNOWN_REASON[reason] : undefined;
  return t(key ?? "checkout.refund.reason.other");
}

/**
 * Alasan keputusan panitia bila server mengirimnya (kontrak saat ini tidak: catatan internal
 * panitia tidak ikut). Dibaca toleran agar field yang ditambahkan kemudian langsung tampil.
 */
export function refundDecisionNote(refund: RegistrationRefund): string | null {
  const extra = refund as RegistrationRefund & {
    decision_reason?: unknown;
    decision_note?: unknown;
    reason_note?: unknown;
  };
  for (const v of [extra.decision_reason, extra.decision_note, extra.reason_note]) {
    if (typeof v === "string" && v.trim()) return v.trim();
  }
  return null;
}
