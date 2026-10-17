import { type CopyKey, t } from "@/copy/id";
import { type PanelCopyKey, pt } from "@/copy/panel";
import type { Tone } from "@/features/journey/journey";
import type {
  DeviceStatus,
  EventStatus,
  FunnelStep,
  Milestone,
  RegStatus,
  ScanResult,
} from "@/features/panel/types";

/** Urutan milestone funnel (backend journey.Milestones). */
export const MILESTONES: Milestone[] = [
  "registered",
  "paid",
  "ticket_issued",
  "checked_in",
  "certificate_issued",
];

export type FunnelRow = { milestone: Milestone; label: string; count: number; ratio: number };

/**
 * Funnel kumulatif: dilengkapi ke 5 tahap berurutan, rasio terhadap tahap pertama (Daftar).
 * Backend sudah kumulatif; nilai yang tidak menurun dipaksa tidak naik (min dengan tahap
 * sebelumnya) agar bar tidak pernah lebih panjang dari tahap di atasnya.
 */
export function funnelRows(steps: FunnelStep[] | null | undefined): FunnelRow[] {
  const byMilestone = new Map((steps ?? []).map((s) => [s.milestone, s.count]));
  const base = byMilestone.get("registered") ?? 0;
  let prev = Number.POSITIVE_INFINITY;
  return MILESTONES.map((m) => {
    const raw = Math.max(0, byMilestone.get(m) ?? 0);
    const count = Math.min(raw, prev);
    prev = count;
    return {
      milestone: m,
      label: pt(`funnel.${m}` as PanelCopyKey),
      count,
      ratio: base > 0 ? count / base : 0,
    };
  });
}

export function eventStatusView(status: EventStatus | string): { tone: Tone; label: string } {
  switch (status) {
    case "draft":
      return { tone: "neutral", label: pt("event.status.draft") };
    case "published":
      return { tone: "success", label: pt("event.status.published") };
    case "closed":
      return { tone: "info", label: pt("event.status.closed") };
    case "cancelled":
      return { tone: "danger", label: pt("event.status.cancelled") };
    default:
      return { tone: "neutral", label: status };
  }
}

export function regStatusLabel(status: RegStatus | string): string {
  const key = `reg.status.${status}` as PanelCopyKey;
  return key in REG_KEYS ? pt(key) : status;
}

const REG_KEYS: Record<string, true> = {
  "reg.status.pending_payment": true,
  "reg.status.confirmed": true,
  "reg.status.expired": true,
  "reg.status.cancelled": true,
  "reg.status.refunded": true,
};

/** Label status attempt pembayaran (MICROCOPY §10); kode tak dikenal ditampilkan apa adanya. */
export function paymentStatusLabel(status: string): string {
  const key = `status.payment.${status.toUpperCase()}` as CopyKey;
  return key in PAYMENT_KEYS ? t(key) : status;
}

const PAYMENT_KEYS: Record<string, true> = {
  "status.payment.CREATING": true,
  "status.payment.UNPAID": true,
  "status.payment.PAID": true,
  "status.payment.EXPIRED": true,
  "status.payment.FAILED": true,
  "status.payment.CREATE_FAILED": true,
  "status.payment.REFUND": true,
};

/** Label status tiket (issued/used/void) untuk panel. */
export function ticketStatusLabel(status: string): string {
  const key = `ticket.status.${status}` as PanelCopyKey;
  return key in TICKET_KEYS ? pt(key) : status;
}

const TICKET_KEYS: Record<string, true> = {
  "ticket.status.issued": true,
  "ticket.status.used": true,
  "ticket.status.void": true,
};

export function deviceStatusView(status: DeviceStatus | string): { tone: Tone; label: string } {
  switch (status) {
    case "pending_enroll":
      return { tone: "warning", label: pt("device.status.pending_enroll") };
    case "active":
      return { tone: "success", label: pt("device.status.active") };
    case "revoked":
      return { tone: "danger", label: pt("device.status.revoked") };
    case "expired":
      return { tone: "neutral", label: pt("device.status.expired") };
    default:
      return { tone: "neutral", label: status };
  }
}

/**
 * Tone hasil pindai (arah B): VALID lime + teks ink, SUDAH DIPAKAI rust + teks putih, sama
 * dengan kosakata layar pemindai. Ikon per hasil ada di ScanResultBadge.
 */
const SCAN_TONE: Record<ScanResult, Tone> = {
  VALID: "success",
  ALREADY_RECORDED: "neutral",
  DUPLIKAT: "danger",
  SALAH_EVENT: "danger",
  DICABUT: "danger",
  BELUM_DIBUKA: "warning",
  KEDALUWARSA: "warning",
  TIDAK_DIKENAL: "danger",
  INVALID_FORMAT: "danger",
};

export function scanResultView(result: ScanResult | string): { tone: Tone; label: string } {
  if (result in SCAN_TONE) {
    return {
      tone: SCAN_TONE[result as ScanResult],
      label: pt(`scan.${result}` as PanelCopyKey),
    };
  }
  return { tone: "neutral", label: result };
}

export function entryMethodLabel(method: string): string {
  switch (method) {
    case "qr":
      return pt("entry.qr");
    case "short_code":
      return pt("entry.short_code");
    case "manual":
      return pt("entry.manual");
    case "panel":
      return pt("entry.panel");
    default:
      return method;
  }
}

export type SourceKind = "core" | "absensi" | "tripay" | "panel" | "worker" | "other";

/**
 * Sumber sistem pada timeline/audit (core|absensi|tripay|worker|panel). Sumber adalah kategori,
 * bukan status, jadi badge-nya dibedakan lewat ikon per kind, bukan warna status.
 */
export function sourceView(source: string): { kind: SourceKind; label: string } {
  switch (source) {
    case "absensi":
      return { kind: "absensi", label: pt("source.absensi") };
    case "tripay":
      return { kind: "tripay", label: pt("source.tripay") };
    case "panel":
      return { kind: "panel", label: pt("source.panel") };
    case "core":
    case "api":
      return { kind: "core", label: pt("source.core") };
    default:
      if (source.startsWith("worker") || source === "smtp") {
        return { kind: "worker", label: pt("source.worker") };
      }
      return { kind: "other", label: source };
  }
}

export function ledgerKindLabel(kind: string, isReversal = false): string {
  if (isReversal) return pt("kind.reversal");
  const key = `kind.${kind}` as PanelCopyKey;
  return KIND_KEYS.has(kind) ? pt(key) : kind;
}

const KIND_KEYS = new Set(["ticket_income", "fee", "sponsor", "expense", "refund"]);

/** Slug dari judul: huruf kecil, angka, tanda hubung, maksimal 80 karakter. */
export function slugify(title: string): string {
  return title
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 80)
    .replace(/-+$/g, "");
}

export const SLUG_RE = /^[a-z0-9](?:[a-z0-9-]{1,78})[a-z0-9]$/;

/** Event boleh dibatalkan hanya bila belum ada peserta lunas (backend EVENT_HAS_CONFIRMED). */
export function canCancelEvent(status: EventStatus | string, confirmed: number): boolean {
  return (status === "draft" || status === "published") && confirmed === 0;
}

/** Pemeriksa kode aksi audit sederhana (huruf kecil, titik, garis bawah). */
export function normalizeAction(value: string): string {
  return value
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9._]/g, "");
}
