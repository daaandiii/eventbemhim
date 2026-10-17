import {
  CheckCircleIcon,
  ClockCountdownIcon,
  HourglassHighIcon,
  type Icon,
  QuestionIcon,
  WarningCircleIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import { ApiError, errorMessage } from "@/api/client";
import type { BadgeTone } from "@/components/StatusBadge";
import { type CopyKey, t } from "@/copy/id";
import { datetimeLocalToIso } from "@/lib/idfmt";
import type { DsrRequest } from "@/pages/admin/api";

/** Logika murni halaman DSR (BL-80), dipisah agar mudah diuji. */

export const DSR_KINDS = [
  "access",
  "rectification",
  "erasure",
  "restriction",
  "consent_withdrawal",
  "objection",
  "other",
] as const;

export const DSR_STATUSES = ["received", "in_progress", "completed", "rejected"] as const;

export const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const MAX_NOTE = 1000;
const MAX_AGE_MS = 90 * 24 * 60 * 60 * 1000;
const SKEW_MS = 5 * 60 * 1000;

const kindKeys: Record<string, CopyKey> = {
  access: "admin.dsr.kind.access",
  rectification: "admin.dsr.kind.rectification",
  erasure: "admin.dsr.kind.erasure",
  restriction: "admin.dsr.kind.restriction",
  consent_withdrawal: "admin.dsr.kind.consent_withdrawal",
  objection: "admin.dsr.kind.objection",
  other: "admin.dsr.kind.other",
};

/** Label jenis; nilai yang belum dikenal ditampilkan apa adanya. */
export function dsrKindLabel(kind: string): string {
  const key = kindKeys[kind];
  return key ? t(key) : kind;
}

const statusViews: Record<string, { tone: BadgeTone; icon: Icon; key: CopyKey }> = {
  received: { tone: "warning", icon: ClockCountdownIcon, key: "admin.dsr.status.received" },
  in_progress: { tone: "info", icon: HourglassHighIcon, key: "admin.dsr.status.in_progress" },
  completed: { tone: "success", icon: CheckCircleIcon, key: "admin.dsr.status.completed" },
  rejected: { tone: "neutral", icon: XCircleIcon, key: "admin.dsr.status.rejected" },
};

/** Status sebagai ikon + label; status tak dikenal dirender netral. */
export function dsrStatusView(status: string): { tone: BadgeTone; icon: Icon; label: string } {
  const v = statusViews[status];
  return v
    ? { tone: v.tone, icon: v.icon, label: t(v.key) }
    : { tone: "neutral", icon: QuestionIcon, label: status };
}

export function dsrIsOpen(status: string): boolean {
  return status === "received" || status === "in_progress";
}

/** Status tujuan yang diizinkan backend (dsrTransitionOK), termasuk status saat ini. */
export function dsrNextStatuses(from: string): string[] {
  if (from === "received") return ["received", "in_progress", "completed", "rejected"];
  if (from === "in_progress") return ["in_progress", "completed", "rejected"];
  return [];
}

/** Durasi ringkas: "2 hari 3 jam", "5 jam 10 menit", "12 menit". */
export function formatDuration(ms: number): string {
  const totalMin = Math.max(1, Math.floor(Math.abs(ms) / 60_000));
  const d = Math.floor(totalMin / 1440);
  const h = Math.floor((totalMin % 1440) / 60);
  const m = totalMin % 60;
  if (d > 0) return t("admin.dsr.dur.days", { d, h });
  if (h > 0) return t("admin.dsr.dur.hours", { h, m });
  return t("admin.dsr.dur.minutes", { m });
}

/**
 * Tenggat permintaan terbuka: lewat = danger + "Lewat X", kurang dari 24 jam = warning,
 * selebihnya netral. Permintaan final tidak punya hitung mundur (null).
 */
export function dsrDueView(
  row: Pick<DsrRequest, "status" | "due_at" | "overdue">,
  now: Date = new Date(),
): { tone: BadgeTone; icon: Icon; label: string } | null {
  if (!dsrIsOpen(row.status)) return null;
  const left = new Date(row.due_at).getTime() - now.getTime();
  if (row.overdue || left <= 0) {
    return {
      tone: "danger",
      icon: WarningCircleIcon,
      label: t("admin.dsr.due.overdue", { waktu: formatDuration(left) }),
    };
  }
  return {
    tone: left < 24 * 60 * 60 * 1000 ? "warning" : "neutral",
    icon: ClockCountdownIcon,
    label: t("admin.dsr.due.left", { waktu: formatDuration(left) }),
  };
}

/** Nama tampilan subjek: email/nama, atau "Akun terhapus". */
export function dsrSubject(
  row: Pick<DsrRequest, "subject_erased" | "subject_email" | "subject_name">,
) {
  if (row.subject_erased || (!row.subject_email && !row.subject_name)) {
    return { primary: t("admin.dsr.subjectErased"), secondary: null as string | null };
  }
  return {
    primary: row.subject_name || row.subject_email || "-",
    secondary: row.subject_name ? row.subject_email : null,
  };
}

export type DsrCreateInput = {
  by: "email" | "id";
  email: string;
  userId: string;
  kind: string;
  receivedLocal: string;
  note: string;
};

export type DsrCreateErrors = Partial<
  Record<"email" | "userId" | "receivedLocal" | "note", string>
>;

/** Validasi sisi klien yang sama dengan createDSR (internal/admin/dsr.go). */
export function validateDsrCreate(input: DsrCreateInput, now: Date = new Date()): DsrCreateErrors {
  const errors: DsrCreateErrors = {};
  if (input.by === "email") {
    const email = input.email.trim();
    if (!EMAIL_RE.test(email) || email.length > 254) errors.email = t("admin.dsr.val.email");
  } else if (!UUID_RE.test(input.userId.trim())) {
    errors.userId = t("admin.dsr.val.userId");
  }
  if (input.receivedLocal) {
    const at = new Date(datetimeLocalToIso(input.receivedLocal)).getTime();
    if (at > now.getTime() + SKEW_MS) errors.receivedLocal = t("admin.dsr.val.receivedFuture");
    else if (at < now.getTime() - MAX_AGE_MS) errors.receivedLocal = t("admin.dsr.val.receivedOld");
  }
  if (input.note.trim().length > MAX_NOTE) errors.note = t("admin.dsr.val.note");
  return errors;
}

/** Body POST /admin/dsr-requests: tepat salah satu email/user_id; WIB -> ISO UTC. */
export function dsrCreateBody(input: DsrCreateInput) {
  const body: {
    email?: string;
    user_id?: string;
    kind: string;
    received_at?: string;
    note?: string;
  } = { kind: input.kind };
  if (input.by === "email") body.email = input.email.trim().toLowerCase();
  else body.user_id = input.userId.trim();
  if (input.receivedLocal) {
    body.received_at = new Date(datetimeLocalToIso(input.receivedLocal)).toISOString();
  }
  const note = input.note.trim();
  if (note) body.note = note;
  return body;
}

/** Kode galat yang juga dipakai jalur lain: dipetakan lokal agar salinannya khas admin. */
const localCodes: Record<string, CopyKey> = {
  PAYMENT_IN_PROGRESS: "admin.err.dsrPayment",
  ALREADY_ERASED: "admin.err.alreadyErased",
  INVALID_TRANSITION: "admin.err.transition",
  NOTE_REQUIRED: "admin.dsr.val.rejectNote",
};

export function dsrErrorMessage(error: unknown): string {
  if (error instanceof ApiError && error.code) {
    const key = localCodes[error.code];
    if (key) return t(key);
  }
  return errorMessage(error);
}

/** Jam yang berdetak tiap `ms` untuk hitung mundur tenggat. */
export function useNow(ms = 60_000): Date {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), ms);
    return () => clearInterval(id);
  }, [ms]);
  return now;
}
