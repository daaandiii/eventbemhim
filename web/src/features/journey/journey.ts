import type { EventDetail, Journey, JourneyCode, Registration } from "@/api/types";
import { type CopyKey, t } from "@/copy/id";
import { formatDateLong, formatRupiah, formatTime } from "@/lib/idfmt";

/**
 * Pemetaan journey (PLAN §4g, MASTER §8, MICROCOPY §8 dan §9). Fungsi murni tanpa React
 * agar bisa dites tabel.
 */

export type Tone = "success" | "warning" | "info" | "danger" | "neutral";

export type JourneyIconName =
  | "ClockCountdown"
  | "HourglassHigh"
  | "WarningCircle"
  | "Ticket"
  | "QrCode"
  | "CheckCircle"
  | "Certificate"
  | "MinusCircle"
  | "CalendarX"
  | "XCircle"
  | "ArrowUUpLeft";

export type CtaKind =
  | "pay"
  | "choose_method"
  | "show_ticket"
  | "check_cert_name"
  | "download_certificate"
  | "register_again"
  | "see_events";

export type JourneyView = {
  variant: string;
  tone: Tone;
  icon: JourneyIconName;
  title: string;
  help: string;
  cta?: { kind: CtaKind; label: string };
};

export type JourneyContext = {
  /** Registrasi lengkap bila ada (untuk tenggat, nominal, jam hadir). */
  registration?:
    | (Pick<Registration, "hold_until" | "amount_idr" | "payment" | "ticket"> &
        Partial<Pick<Registration, "refunds">>)
    | null;
  eventStartsAt?: string;
};

function deadlineOf(journey: Journey, ctx: JourneyContext): string | null {
  return (
    journey.next_action.deadline_at ??
    ctx.registration?.payment?.expires_at ??
    ctx.registration?.hold_until ??
    null
  );
}

const CANCEL_PARTICIPANT = new Set(["participant", "user_cancelled", "participant_cancelled"]);
const CANCEL_EVENT = new Set(["event_cancelled"]);
/** Alasan lama (sebelum BL-44) untuk pembayaran yang masuk setelah kuota penuh. */
const EXPIRED_REFUND = new Set(["late_payment_full", "paid_after_full"]);
/**
 * Alasan expired/cancelled dengan kasus pengembalian dana (BL-44). pending dan declined:
 * next_action none, jadi tidak ada ajakan daftar lagi agar peserta tidak membayar dua kali.
 */
const REFUND_HOLD = new Set(["refund_pending", "refund_declined"]);

/** Kasus pengembalian dana terakhir yang sudah selesai (untuk nominal dan tanggal). */
function completedRefund(ctx: JourneyContext) {
  const done = (ctx.registration?.refunds ?? []).filter(
    (r) => r.status === "completed" && r.completed_at,
  );
  return done.length > 0 ? done[done.length - 1] : undefined;
}

/**
 * Bantuan untuk event yang dibatalkan. Backend tetap memakai reason event_cancelled dan menaruh
 * keputusan panitia hanya di registration.refunds, jadi teks mengikuti status kasus di sana.
 */
function eventCancelledHelp(ctx: JourneyContext): string {
  const refunds = ctx.registration?.refunds ?? [];
  if (refunds.some((r) => r.status === "completed")) {
    const refund = completedRefund(ctx);
    return refund?.completed_at
      ? t("journey.refund_completed.help", {
          jumlah: formatRupiah(refund.amount_idr, { zeroAsFree: false }),
          tanggal: formatDateLong(refund.completed_at),
        })
      : t("journey.refund_completed.helpNoDate");
  }
  if (refunds.some((r) => r.status === "declined")) return t("journey.refund_declined.help");
  return t("journey.cancelled_event.help");
}

/** Tampilan journey untuk alasan refund_pending/refund_completed/refund_declined, atau null. */
function refundView(journey: Journey, ctx: JourneyContext): JourneyView | null {
  switch (journey.reason) {
    case "refund_pending":
      return {
        variant: "refund_pending",
        tone: "warning",
        icon: "HourglassHigh",
        title: t("journey.refund_pending.title"),
        help: t("journey.refund_pending.help"),
      };
    case "refund_declined":
      return {
        variant: "refund_declined",
        tone: "neutral",
        icon: "XCircle",
        title: t("journey.refund_declined.title"),
        help: t("journey.refund_declined.help"),
      };
    case "refund_completed": {
      const refund = completedRefund(ctx);
      const again = journey.next_action.kind === "register_again";
      return {
        variant: "refund_completed",
        tone: "neutral",
        icon: "ArrowUUpLeft",
        title: t("journey.refund_completed.title"),
        help: refund?.completed_at
          ? t("journey.refund_completed.help", {
              jumlah: formatRupiah(refund.amount_idr, { zeroAsFree: false }),
              tanggal: formatDateLong(refund.completed_at),
            })
          : t("journey.refund_completed.helpNoDate"),
        cta: again
          ? { kind: "register_again", label: t("journey.expired.cta") }
          : { kind: "see_events", label: t("journey.refunded.cta") },
      };
    }
    default:
      return null;
  }
}

/** Judul + bantuan dua baris dan CTA next_action untuk satu journey. */
export function journeyView(journey: Journey, ctx: JourneyContext = {}): JourneyView {
  const flags = new Set(journey.flags);
  const deadline = deadlineOf(journey, ctx);
  const jam = deadline ? formatTime(deadline).replace(" WIB", "") : "";
  const reason = journey.reason ?? "";

  if (journey.code === "expired" || journey.code === "cancelled") {
    const refund = refundView(journey, ctx);
    if (refund) return refund;
  }

  switch (journey.code) {
    case "awaiting_payment": {
      const hasMethod = Boolean(
        ctx.registration?.payment && ctx.registration.payment.status !== "EXPIRED",
      );
      if (ctx.registration && !hasMethod) {
        return {
          variant: "awaiting_method",
          tone: "warning",
          icon: "ClockCountdown",
          title: t("journey.awaiting_method.title"),
          help: t("journey.awaiting_method.help", { jam }),
          cta: { kind: "choose_method", label: t("journey.awaiting_method.cta") },
        };
      }
      return {
        variant: "awaiting_payment",
        tone: "warning",
        icon: "ClockCountdown",
        title: t("journey.awaiting_payment.title"),
        help: t("journey.awaiting_payment.help", { jam }),
        cta: { kind: "pay", label: t("journey.awaiting_payment.cta") },
      };
    }
    case "ticket_pending":
      if (flags.has("delayed")) {
        return {
          variant: "ticket_pending_delayed",
          tone: "warning",
          icon: "WarningCircle",
          title: t("journey.ticket_pending_delayed.title"),
          help: t("journey.ticket_pending_delayed.help"),
        };
      }
      return {
        variant: "ticket_pending",
        tone: "info",
        icon: "HourglassHigh",
        title: t("journey.ticket_pending.title"),
        help: t("journey.ticket_pending.help"),
      };
    case "ticket_issued":
      if (flags.has("ready_to_scan")) {
        return {
          variant: "ready_to_scan",
          tone: "info",
          icon: "QrCode",
          title: t("journey.ready_to_scan.title"),
          help: t("journey.ready_to_scan.help"),
          cta: { kind: "show_ticket", label: t("journey.ready_to_scan.cta") },
        };
      }
      return {
        variant: "ticket_issued",
        tone: "info",
        icon: "Ticket",
        title: t("journey.ticket_issued.title"),
        help: t("journey.ticket_issued.help", {
          tanggal: ctx.eventStartsAt ? formatDateLong(ctx.eventStartsAt) : "hari event",
        }),
        cta: { kind: "show_ticket", label: t("journey.ticket_issued.cta") },
      };
    case "checked_in": {
      const usedAt = ctx.registration?.ticket?.used_at;
      return {
        variant: "checked_in",
        tone: "success",
        icon: "CheckCircle",
        title: t("journey.checked_in.title"),
        help: usedAt
          ? t("journey.checked_in.help", { jam: formatTime(usedAt).replace(" WIB", "") })
          : t("journey.checked_in.helpNoTime"),
        cta: { kind: "check_cert_name", label: t("journey.checked_in.cta") },
      };
    }
    case "certificate_issued":
      return {
        variant: "certificate_issued",
        tone: "success",
        icon: "Certificate",
        title: t("journey.certificate_issued.title"),
        help: t("journey.certificate_issued.help"),
        cta: { kind: "download_certificate", label: t("journey.certificate_issued.cta") },
      };
    case "absent":
      return {
        variant: "absent",
        tone: "neutral",
        icon: "MinusCircle",
        title: t("journey.absent.title"),
        help: t("journey.absent.help"),
      };
    case "expired":
      if (EXPIRED_REFUND.has(reason)) {
        return {
          variant: "expired_refund",
          tone: "neutral",
          icon: "CalendarX",
          title: t("journey.expired_refund.title"),
          help: t("journey.expired_refund.help"),
        };
      }
      return {
        variant: "expired",
        tone: "neutral",
        icon: "CalendarX",
        title: t("journey.expired.title"),
        help: t("journey.expired.help"),
        cta: { kind: "register_again", label: t("journey.expired.cta") },
      };
    case "cancelled":
      if (CANCEL_PARTICIPANT.has(reason)) {
        return {
          variant: "cancelled_participant",
          tone: "neutral",
          icon: "XCircle",
          title: t("journey.cancelled.title"),
          help: t("journey.cancelled_participant.help"),
          cta: { kind: "register_again", label: t("journey.cancelled_participant.cta") },
        };
      }
      return {
        variant: CANCEL_EVENT.has(reason) ? "cancelled_event" : "cancelled_other",
        tone: "neutral",
        icon: "XCircle",
        title: t("journey.cancelled.title"),
        help: CANCEL_EVENT.has(reason)
          ? eventCancelledHelp(ctx)
          : t("journey.cancelled_other.help"),
        cta: { kind: "see_events", label: t("journey.cancelled.cta") },
      };
    case "refunded":
      return {
        variant: "refunded",
        tone: "neutral",
        icon: "ArrowUUpLeft",
        title: t("journey.refunded.title"),
        help: t("journey.refunded.help", {
          jumlah: formatRupiah(
            ctx.registration?.payment?.total_idr ?? ctx.registration?.amount_idr ?? 0,
            {
              zeroAsFree: false,
            },
          ),
        }),
        cta: { kind: "see_events", label: t("journey.refunded.cta") },
      };
  }
}

// ---------------------------------------------------------------------------
// Stepper
// ---------------------------------------------------------------------------

export type StepKey = "register" | "pay" | "ticket" | "attend" | "certificate";
export type StepState = "done" | "current" | "todo" | "stopped";
export type Step = { key: StepKey; label: string; state: StepState };

const STEP_LABEL: Record<StepKey, CopyKey> = {
  register: "step.register",
  pay: "step.pay",
  ticket: "step.ticket",
  attend: "step.attend",
  certificate: "step.certificate",
};

/** Indeks langkah aktif / tempat berhenti per journey (MASTER §8). */
function activeStep(
  code: JourneyCode,
  stepKeys: StepKey[],
): { key: StepKey; stopped: boolean } | "all_done" {
  switch (code) {
    case "awaiting_payment":
      return { key: "pay", stopped: false };
    case "ticket_pending":
      return { key: "ticket", stopped: false };
    case "ticket_issued":
      return { key: "attend", stopped: false };
    case "checked_in":
      return { key: "certificate", stopped: false };
    case "certificate_issued":
      return "all_done";
    case "absent":
      return { key: "attend", stopped: true };
    case "expired":
      return { key: stepKeys.includes("pay") ? "pay" : "ticket", stopped: true };
    case "cancelled":
    case "refunded":
      return { key: "ticket", stopped: true };
  }
}

export function journeySteps(code: JourneyCode, isFree: boolean, cancelledAt?: StepKey): Step[] {
  const keys: StepKey[] = isFree
    ? ["register", "ticket", "attend", "certificate"]
    : ["register", "pay", "ticket", "attend", "certificate"];
  const active = activeStep(code, keys);
  if (active === "all_done") {
    return keys.map((key) => ({ key, label: t(STEP_LABEL[key]), state: "done" }));
  }
  let stopKey = active.key;
  if ((code === "cancelled" || code === "refunded") && cancelledAt && keys.includes(cancelledAt)) {
    stopKey = cancelledAt;
  }
  if (!keys.includes(stopKey)) stopKey = keys[1] ?? "ticket";
  const idx = keys.indexOf(stopKey);
  return keys.map((key, i) => {
    let state: StepState = "todo";
    if (i < idx) state = "done";
    else if (i === idx) state = active.stopped ? "stopped" : "current";
    return { key, label: t(STEP_LABEL[key]), state };
  });
}

// ---------------------------------------------------------------------------
// CTA halaman event (MICROCOPY §8)
// ---------------------------------------------------------------------------

export type EventCtaAction =
  | { type: "login" }
  | { type: "register" }
  | { type: "registration"; registrationId: string }
  | { type: "ticket"; registrationId: string }
  | { type: "certificate"; registrationId: string }
  | { type: "none" };

export type EventCta = {
  key: string;
  label: string;
  help?: string;
  enabled: boolean;
  action: EventCtaAction;
};

type CtaEvent = Pick<
  EventDetail,
  | "status"
  | "is_free"
  | "seats_available"
  | "registration_opens_at"
  | "registration_closes_at"
  | "ends_at"
  | "viewer"
>;

/** Pilih CTA halaman event berdasarkan status event, viewer, dan sesi. */
export function eventCta(
  event: CtaEvent,
  opts: { authenticated: boolean; now?: Date; formatDateTime: (v: string) => string },
): EventCta {
  const now = opts.now ?? new Date();
  const none: EventCtaAction = { type: "none" };
  const viewer = event.viewer;
  const journey = viewer?.journey;
  const regId = viewer?.registration_id ?? "";

  if (event.status === "cancelled") {
    return {
      key: "cta.eventCancelled",
      label: t("cta.eventCancelled"),
      enabled: false,
      action: none,
    };
  }

  if (journey && regId) {
    const deadline = journey.next_action.deadline_at;
    switch (journey.code) {
      case "awaiting_payment":
        return {
          key: "cta.continuePayment",
          label: t("cta.continuePayment"),
          help: deadline
            ? t("cta.continuePayment.help", { jam: formatTime(deadline).replace(" WIB", "") })
            : undefined,
          enabled: true,
          action: { type: "registration", registrationId: regId },
        };
      case "ticket_pending":
        return {
          key: "cta.ticketStatus",
          label: t("cta.ticketStatus"),
          help: t("cta.ticketStatus.help"),
          enabled: true,
          action: { type: "registration", registrationId: regId },
        };
      case "ticket_issued":
        return {
          key: "cta.viewTicket",
          label: t("cta.viewTicket"),
          enabled: true,
          action: { type: "ticket", registrationId: regId },
        };
      case "checked_in":
        return {
          key: "cta.viewTicket",
          label: t("cta.viewTicket"),
          help: t("cta.viewTicket.checkedIn"),
          enabled: true,
          action: { type: "ticket", registrationId: regId },
        };
      case "certificate_issued":
        return {
          key: "cta.downloadCertificate",
          label: t("cta.downloadCertificate"),
          enabled: true,
          action: { type: "certificate", registrationId: regId },
        };
      case "absent":
      case "refunded":
        return {
          key: "cta.registrationStatus",
          label: t("cta.registrationStatus"),
          enabled: true,
          action: { type: "registration", registrationId: regId },
        };
      case "expired":
      case "cancelled": {
        // Kasus refund yang belum selesai atau ditolak: arahkan ke status, jangan ajak bayar lagi.
        if (REFUND_HOLD.has(journey.reason ?? "")) {
          return {
            key: "cta.registrationStatus",
            label: t("cta.registrationStatus"),
            enabled: true,
            action: { type: "registration", registrationId: regId },
          };
        }
        const byParticipant =
          journey.reason === "refund_completed" ||
          journey.code === "expired" ||
          CANCEL_PARTICIPANT.has(journey.reason ?? "");
        if (!byParticipant) {
          return {
            key: "cta.registrationStatus",
            label: t("cta.registrationStatus"),
            enabled: true,
            action: { type: "registration", registrationId: regId },
          };
        }
        // Daftar lagi hanya bila pendaftaran masih dibuka; selain itu jatuh ke aturan umum di bawah.
        const open = registrationWindow(event, now);
        if (open === "open" && event.seats_available > 0) {
          return {
            key: "cta.registerAgain",
            label: t("cta.registerAgain"),
            help:
              journey.code === "expired"
                ? t("cta.registerAgain.expired")
                : t("cta.registerAgain.cancelled"),
            enabled: true,
            action: { type: "register" },
          };
        }
        break;
      }
    }
  }

  if (event.status === "closed" || new Date(event.ends_at) <= now) {
    return { key: "cta.ended", label: t("cta.ended"), enabled: false, action: none };
  }
  const window = registrationWindow(event, now);
  if (window === "not_open") {
    return {
      key: "cta.notOpen",
      label: t("cta.notOpen"),
      help: event.registration_opens_at
        ? t("cta.notOpen.help", { tanggal_jam: opts.formatDateTime(event.registration_opens_at) })
        : undefined,
      enabled: false,
      action: none,
    };
  }
  if (window === "closed") {
    return { key: "cta.closed", label: t("cta.closed"), enabled: false, action: none };
  }
  if (event.seats_available <= 0) {
    return {
      key: "cta.full",
      label: t("cta.full"),
      help: t("cta.full.help"),
      enabled: false,
      action: none,
    };
  }
  if (!opts.authenticated) {
    return {
      key: "cta.loginToRegister",
      label: t("cta.loginToRegister"),
      help: t("cta.loginToRegister.help"),
      enabled: true,
      action: { type: "login" },
    };
  }
  return event.is_free
    ? {
        key: "cta.registerFree",
        label: t("cta.registerFree"),
        help: t("cta.registerFree.help"),
        enabled: true,
        action: { type: "register" },
      }
    : {
        key: "cta.register",
        label: t("cta.register"),
        help: t("cta.register.help"),
        enabled: true,
        action: { type: "register" },
      };
}

function registrationWindow(
  event: Pick<CtaEvent, "registration_opens_at" | "registration_closes_at">,
  now: Date,
): "not_open" | "open" | "closed" {
  if (event.registration_opens_at && new Date(event.registration_opens_at) > now) return "not_open";
  if (event.registration_closes_at && new Date(event.registration_closes_at) <= now)
    return "closed";
  return "open";
}

/** Prioritas kartu "Langkah berikutnya" di /app: tenggat bayar, tiket siap, lalu sertifikat. */
export function nextStepPriority(code: JourneyCode): number {
  switch (code) {
    case "awaiting_payment":
      return 0;
    case "ticket_issued":
      return 1;
    case "ticket_pending":
      return 2;
    case "certificate_issued":
      return 3;
    case "checked_in":
      return 4;
    default:
      return 99;
  }
}

/** Interval polling (PLAN §4g): 5 dtk menunggu bayar, 2 dtk tiket diproses, 15 dtk setelah ±3 mnt. */
export function pollInterval(code: JourneyCode | undefined, sinceMs: number): number | false {
  if (code !== "awaiting_payment" && code !== "ticket_pending") return false;
  if (sinceMs > 3 * 60_000) return 15_000;
  return code === "awaiting_payment" ? 5_000 : 2_000;
}
