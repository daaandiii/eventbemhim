import { ApiError } from "@/api/client";
import type { components } from "@/api/schema";
import { type PanelCopyKey, pt } from "@/copy/panel";
import type { Tone } from "@/features/journey/journey";
import { problemText } from "@/features/panel/event/errors";
import { formatDateTime } from "@/lib/idfmt";

/*
 * Logika murni pengumuman panitia (BL-59), mengikuti notify/announcement.go dan
 * announcement_http.go: batas panjang subjek/isi, gerbang kirim, dan statistik email_log.
 */

type S = components["schemas"];

export type Audience = S["AnnouncementRequest"]["audience"];
export type AnnouncementInput = S["AnnouncementRequest"];
export type AnnouncementLimits = S["AnnouncementLimits"];
export type AnnouncementPreview = S["AnnouncementPreview"];
export type AnnouncementCreated = S["AnnouncementCreated"];
export type Announcement = S["Announcement"];
export type AnnouncementList = S["AnnouncementList"];

export const AUDIENCES: readonly Audience[] = ["confirmed", "attended", "promotion"] as const;

export const SUBJECT_MIN = 3;
export const SUBJECT_MAX = 120;
export const BODY_MIN = 10;
export const BODY_MAX = 3000;

const runes = (s: string) => Array.from(s).length;

// Karakter kontrol (selain baris baru dan tab di isi) dan pengubah arah teks ditolak backend.
// biome-ignore lint/suspicious/noControlCharactersInRegex: cerminan unicode.IsControl di backend.
const SUBJECT_BAD = /[\u0000-\u001f\u007f-\u009f‎‏‪-‮⁦-⁩]/;
// biome-ignore lint/suspicious/noControlCharactersInRegex: cerminan CleanBody di backend.
const BODY_BAD = /[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f-\u009f‎‏‪-‮⁦-⁩]/;

/** Subjek seperti CleanSubject: spasi (termasuk baris baru) dirapatkan jadi satu baris. */
export function normalizeSubject(s: string): string {
  return s.trim().split(/\s+/).filter(Boolean).join(" ");
}

/** Isi seperti PlainParagraphs (perkiraan): CRLF jadi LF, spasi ujung baris, baris kosong beruntun. */
export function normalizeBody(s: string): string {
  return s
    .replace(/\r\n?/g, "\n")
    .split("\n")
    .map((line) => line.replace(/[ \t]+$/, ""))
    .join("\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim();
}

export type AnnouncementErrors = { subject?: string; body?: string };

/** Validasi klien; server tetap sumber kebenaran (422 INVALID_ANNOUNCEMENT). */
export function validateAnnouncement(subject: string, body: string): AnnouncementErrors {
  const errors: AnnouncementErrors = {};
  // Baris baru di subjek ditolak backend (karakter kontrol), jadi dicek pada teks mentah.
  if (/[\r\n]/.test(subject)) errors.subject = pt("ann.val.subject");
  else if (SUBJECT_BAD.test(subject)) errors.subject = pt("ann.val.control");
  else {
    const n = runes(normalizeSubject(subject));
    if (n < SUBJECT_MIN || n > SUBJECT_MAX) errors.subject = pt("ann.val.subject");
  }
  if (BODY_BAD.test(body)) errors.body = pt("ann.val.control");
  else {
    const n = runes(normalizeBody(body));
    if (n < BODY_MIN || n > BODY_MAX) errors.body = pt("ann.val.body");
  }
  return errors;
}

export function remaining(text: string, max: number): number {
  return Math.max(0, max - runes(text));
}

export function audienceLabel(audience: string): string {
  switch (audience) {
    case "confirmed":
      return pt("ann.audience.confirmed");
    case "attended":
      return pt("ann.audience.attended");
    case "promotion":
      return pt("ann.audience.promotion");
    default:
      return audience;
  }
}

export type QuotaView = {
  general: { left: number; limit: number };
  promotion: { left: number; limit: number };
  /** true bila audiens terpilih tidak bisa dikirim karena kuota. */
  blocked: boolean;
};

/** Sisa kuota 24 jam untuk audiens terpilih (promosi juga memakai kuota umum). */
export function quotaView(limits: AnnouncementLimits, audience: Audience): QuotaView {
  const general = {
    limit: limits.limit_24h,
    left: Math.max(0, limits.limit_24h - limits.used_24h),
  };
  const promotion = {
    limit: limits.promotion_limit_24h,
    left: Math.max(0, limits.promotion_limit_24h - limits.promotion_used_24h),
  };
  const blocked = general.left === 0 || (audience === "promotion" && promotion.left === 0);
  return { general, promotion, blocked };
}

export type AnnouncementStatus = "queued" | "sending" | "partial" | "done" | "empty";

/** Status riwayat dari fanned_out_at dan statistik email_log. */
export function announcementStatus(a: Announcement): AnnouncementStatus {
  if (!a.fanned_out_at) return "queued";
  const d = a.delivery;
  if (d.pending > 0) return "sending";
  if (d.failed > 0) return "partial";
  if (a.recipient_count === 0 && d.sent === 0 && d.not_sent === 0) return "empty";
  return "done";
}

const statusView: Record<AnnouncementStatus, { tone: Tone; key: PanelCopyKey }> = {
  queued: { tone: "info", key: "ann.status.queued" },
  sending: { tone: "info", key: "ann.status.sending" },
  partial: { tone: "warning", key: "ann.status.partial" },
  done: { tone: "success", key: "ann.status.done" },
  empty: { tone: "neutral", key: "ann.status.empty" },
};

export function announcementStatusView(s: AnnouncementStatus): { tone: Tone; label: string } {
  const v = statusView[s];
  return { tone: v.tone, label: pt(v.key) };
}

/** Pesan untuk preview.allowed=false: reason server diutamakan, lalu salinan per kode. */
export function blockedText(
  preview: Pick<AnnouncementPreview, "code" | "reason" | "next_allowed_at">,
) {
  if (preview.code === "ANNOUNCEMENT_LIMIT" && preview.next_allowed_at) {
    return pt("ann.err.limitAt", { waktu: formatDateTime(preview.next_allowed_at) });
  }
  if (preview.reason) return preview.reason;
  switch (preview.code) {
    case "ANNOUNCEMENT_LIMIT":
      return pt("ann.err.limit");
    case "EVENT_NOT_ACTIVE":
      return pt("ann.err.inactive");
    case "NO_RECIPIENTS":
      return pt("ann.err.noRecipients");
    default:
      return pt("ann.err.limit");
  }
}

/**
 * Teks galat POST/preview. 429 ANNOUNCEMENT_LIMIT: waktu boleh kirim dari limits terbaru bila ada
 * (Retry-After tidak terbaca lewat panelRequest), selain itu detail server. 409/422 memakai detail.
 */
export function sendErrorText(err: unknown, nextAllowedAt?: string | null): string {
  if (err instanceof ApiError && err.code === "ANNOUNCEMENT_LIMIT") {
    if (nextAllowedAt) return pt("ann.err.limitAt", { waktu: formatDateTime(nextAllowedAt) });
    return err.problem.detail || pt("ann.err.limit");
  }
  if (err instanceof ApiError && err.code === "NO_RECIPIENTS" && !err.problem.detail) {
    return pt("ann.err.noRecipients");
  }
  if (err instanceof ApiError && err.code === "EVENT_NOT_ACTIVE" && !err.problem.detail) {
    return pt("ann.err.inactive");
  }
  return problemText(err);
}

/** Kunci pembanding isian agar pratinjau lama tidak dipakai untuk mengirim isian baru. */
export function inputKey(input: AnnouncementInput): string {
  return JSON.stringify([
    input.audience,
    normalizeSubject(input.subject),
    normalizeBody(input.body),
  ]);
}
