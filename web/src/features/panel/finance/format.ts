import {
  CheckCircleIcon,
  HourglassHighIcon,
  type Icon,
  InfoIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { ApiError, errorMessage } from "@/api/client";
import { type PanelCopyKey, pt } from "@/copy/panel";
import type { Tone } from "@/features/journey/journey";
import { ledgerKindLabel } from "@/features/panel/format";
import { formatRupiah } from "@/lib/idfmt";

/** Rupiah keuangan: nol tetap "Rp0", bukan "Gratis". */
export const rupiah = (n: number | null | undefined) =>
  formatRupiah(typeof n === "number" ? n : 0, { zeroAsFree: false });

/**
 * Kode galat keuangan yang `detail` servernya lebih tepat daripada salinan global. Beberapa kode
 * (INVALID_METHOD, INVALID_AMOUNT, CHECK_THROTTLED, PROVIDER_UNAVAILABLE) dipetakan global ke
 * salinan checkout peserta, yang menyesatkan di panel keuangan.
 */
const DETAIL_FIRST = new Set([
  "ALREADY_COMPLETED",
  "ALREADY_DECIDED",
  "INVALID_DECISION",
  "NOTE_REQUIRED",
  "INVALID_METHOD",
  "INVALID_AMOUNT",
  "INVALID_DESCRIPTION",
  "INVALID_DATE",
  "INVALID_EVENT",
  "INVALID_FUNDS_SOURCE",
  "NOT_REVERSIBLE",
  "ALREADY_REVERSED",
  "REVIEW_NOT_OPEN",
  "REVIEW_NO_PROVIDER",
  "REVIEW_ALREADY_PAID",
  "PROVIDER_NOT_PAID",
  "PROVIDER_PAID",
  "PROVIDER_UNAVAILABLE",
  "CHECK_THROTTLED",
  "INVALID_ACTION",
  "RECEIPT_NOT_AVAILABLE",
  "EXPORT_TOO_LARGE",
]);

/** Pesan galat untuk aksi keuangan: detail server untuk kode di atas, selain itu errorMessage. */
export function financeError(err: unknown): string {
  if (err instanceof ApiError && err.code && DETAIL_FIRST.has(err.code) && err.problem.detail) {
    return err.problem.detail;
  }
  return errorMessage(err);
}

/** Galat 409 yang berarti data di layar sudah usang (perlu muat ulang daftar). */
export function isStaleConflict(err: unknown): boolean {
  return (
    err instanceof ApiError &&
    ["ALREADY_COMPLETED", "ALREADY_DECIDED", "REVIEW_NOT_OPEN", "REVIEW_ALREADY_PAID"].includes(
      err.code ?? "",
    )
  );
}

export type StatusView = { tone: Tone; label: string; icon: Icon };

const REFUND_REASON_KEYS: Record<string, PanelCopyKey> = {
  event_cancelled: "fin.reason.event_cancelled",
  late_payment_full: "fin.reason.late_payment_full",
  duplicate_payment: "fin.reason.duplicate_payment",
  manual: "fin.reason.manual",
  provider_refund: "fin.reason.provider_refund",
};

/** Label alasan kasus: label server bila ada, lalu salinan lokal, lalu kode mentah. */
export function refundReasonLabel(reason: string, serverLabel?: string | null): string {
  if (serverLabel) return serverLabel;
  const key = REFUND_REASON_KEYS[reason];
  return key ? pt(key) : reason;
}

/** Status kasus refund: ikon + label. Status tak dikenal dirender netral dengan label server. */
export function refundStatusView(status: string, serverLabel?: string | null): StatusView {
  switch (status) {
    case "pending":
      return {
        tone: "warning",
        label: serverLabel || pt("fin.status.pending"),
        icon: HourglassHighIcon,
      };
    case "completed":
      return {
        tone: "neutral",
        label: serverLabel || pt("fin.status.completed"),
        icon: CheckCircleIcon,
      };
    case "declined":
      return {
        tone: "neutral",
        label: serverLabel || pt("fin.status.declined"),
        icon: XCircleIcon,
      };
    default:
      return { tone: "neutral", label: serverLabel || status, icon: InfoIcon };
  }
}

/** Status kuitansi / baris laporan pembayaran. */
export function receiptStatusView(status: string, serverLabel?: string | null): StatusView {
  switch (status) {
    case "paid":
      return {
        tone: "success",
        label: serverLabel || pt("fin.receipt.status.paid"),
        icon: CheckCircleIcon,
      };
    case "refund_pending":
      return {
        tone: "warning",
        label: serverLabel || pt("fin.status.pending"),
        icon: HourglassHighIcon,
      };
    case "refunded":
      return {
        tone: "neutral",
        label: serverLabel || pt("fin.status.completed"),
        icon: CheckCircleIcon,
      };
    case "refund_declined":
      return {
        tone: "neutral",
        label: serverLabel || pt("fin.status.declined"),
        icon: XCircleIcon,
      };
    default:
      return { tone: "neutral", label: serverLabel || status, icon: InfoIcon };
  }
}

export function fundsSourceLabel(source: string | null | undefined): string {
  if (source === "merchant") return pt("fin.source.merchant");
  if (source === "manual") return pt("fin.source.manual");
  return source ?? "";
}

/** Label jenis entri buku kas, termasuk payout (setor ke bendahara). */
export function financeKindLabel(kind: string, isReversal = false): string {
  if (!isReversal && kind === "payout") return pt("fin.kind.payout");
  return ledgerKindLabel(kind, isReversal);
}

/** Entri yang boleh dibalik dari panel: sponsor, pengeluaran, setoran; belum dibalik; bukan pembalik. */
export function canReverse(entry: {
  kind: string;
  reversed_by?: string | null;
  reverses_entry_id: string | null;
}): boolean {
  return (
    ["sponsor", "expense", "payout"].includes(entry.kind) &&
    !entry.reversed_by &&
    !entry.reverses_entry_id
  );
}

const REVIEW_ACTION_KEYS: Record<string, PanelCopyKey> = {
  recheck: "fin.review.action.recheck",
  accept: "fin.review.action.accept",
  refund: "fin.review.action.refund",
  dismiss: "fin.review.action.dismiss",
};

export function reviewActionLabel(action: string): string {
  const key = REVIEW_ACTION_KEYS[action];
  return key ? pt(key) : action;
}

/** Status pembayaran mentah (Tripay) ke label singkat. */
export function paymentMethodLabel(method: string): string {
  if (method === "MANUAL_CASH") return pt("fin.method.cash");
  if (method === "MANUAL_TRANSFER") return pt("fin.method.transfer");
  return method;
}

/** Batas catatan keputusan (sama dengan validNote server). */
export const NOTE_MAX = 500;
/** Batas metode pengembalian (MaxRefundMethodRunes server). */
export const METHOD_MAX = 50;

export function countChars(s: string): number {
  return [...s].length;
}
