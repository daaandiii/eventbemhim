import {
  CheckCircleIcon,
  ClockIcon,
  EnvelopeSimpleIcon,
  type Icon,
  MinusCircleIcon,
  ProhibitIcon,
  WarningCircleIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { ApiError, errorMessage } from "@/api/client";
import type { BadgeTone } from "@/components/StatusBadge";
import { type PanelCopyKey, panelCopy, pt } from "@/copy/panel";
import { PesertaApiError } from "@/features/panel/participants/api";

/** Kode galat yang punya salinan khusus konteks panitia di blok 2b:panel-peserta. */
function codeKey(code: string | undefined): PanelCopyKey | null {
  if (!code) return null;
  const key = `pp.err.${code}`;
  return key in panelCopy ? (key as PanelCopyKey) : null;
}

/** "Coba lagi dalam n detik/menit" dari Retry-After, atau string kosong. */
export function retryText(seconds: number | null | undefined): string {
  if (!seconds || seconds <= 0) return "";
  if (seconds < 90) return pt("pp.retry.seconds", { n: seconds });
  return pt("pp.retry.minutes", { n: Math.ceil(seconds / 60) });
}

/**
 * Pesan galat untuk aksi jalur panel-peserta. Urutan: salinan kode lokal (konteks panitia),
 * detail server, lalu errorMessage bersama. 429 ditambah sisa waktu dari Retry-After.
 */
export function pesertaErrorMessage(error: unknown): string {
  if (!(error instanceof ApiError)) return errorMessage(error);
  const key = codeKey(error.code);
  let message: string;
  if (key) message = pt(key);
  else if (error.status === 429 && error.problem.detail) message = error.problem.detail;
  else message = errorMessage(error);
  if (error.status === 429 && error instanceof PesertaApiError) {
    const retry = retryText(error.retryAfterSec);
    if (retry) message = `${message} ${retry}`;
  }
  return message;
}

/** Galat ekspor: 422 EXPORT_TOO_LARGE pakai detail server, 500 = audit gagal ditulis. */
export function exportErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.code === "EXPORT_TOO_LARGE")
      return error.problem.detail || pt("pp.err.EXPORT_TOO_LARGE");
    if (error.status >= 500 && error.status < 600 && error.status !== 503)
      return pt("pp.export.auditFailed");
  }
  return pesertaErrorMessage(error);
}

/** Label metode bayar: MANUAL_CASH/MANUAL_TRANSFER diterjemahkan, kanal Tripay apa adanya. */
export function paymentMethodLabel(method: string | null | undefined): string {
  if (!method) return "";
  const key = `pp.method.${method.toUpperCase()}`;
  return key in panelCopy ? pt(key as PanelCopyKey) : method;
}

/** Tone + ikon badge status email (EmailSummary.state / EmailLogItem.status); tak dikenal netral. */
export function emailStateBadge(state: string, level: string): { tone: BadgeTone; icon: Icon } {
  switch (state) {
    case "sent":
      return { tone: "info", icon: CheckCircleIcon };
    case "queued":
    case "processing":
    case "sending":
    case "waiting":
      return { tone: level === "warning" ? "warning" : "neutral", icon: ClockIcon };
    case "deferred":
      return { tone: "warning", icon: ClockIcon };
    case "suppressed":
      return { tone: "warning", icon: ProhibitIcon };
    case "failed":
      return { tone: "danger", icon: XCircleIcon };
    case "none":
    case "not_sent":
    case "erased":
      return { tone: "neutral", icon: MinusCircleIcon };
    default:
      return {
        tone: level === "warning" ? "warning" : "neutral",
        icon: level === "warning" ? WarningCircleIcon : EnvelopeSimpleIcon,
      };
  }
}
