import {
  ArrowUUpLeftIcon,
  CalendarXIcon,
  CertificateIcon,
  CheckCircleIcon,
  ClockCountdownIcon,
  DatabaseIcon,
  HourglassHighIcon,
  type Icon,
  InfoIcon,
  MinusCircleIcon,
  QrCodeIcon,
  TicketIcon,
  WarningCircleIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import type { Journey } from "@/api/types";
import { t } from "@/copy/id";
import {
  type JourneyIconName,
  type JourneyView,
  journeyView,
  type Tone,
} from "@/features/journey/journey";
import { cn } from "@/lib/utils";

export const journeyIcons: Record<JourneyIconName, Icon> = {
  ClockCountdown: ClockCountdownIcon,
  HourglassHigh: HourglassHighIcon,
  WarningCircle: WarningCircleIcon,
  Ticket: TicketIcon,
  QrCode: QrCodeIcon,
  CheckCircle: CheckCircleIcon,
  Certificate: CertificateIcon,
  MinusCircle: MinusCircleIcon,
  CalendarX: CalendarXIcon,
  XCircle: XCircleIcon,
  ArrowUUpLeft: ArrowUUpLeftIcon,
};

/** Tone badge: 5 tone journey + gaya khusus arah B. */
export type BadgeTone = Tone | "teal" | "ink" | "live" | "demo";

/**
 * Pemetaan tone ke gaya B. Status dibedakan ikon + teks + kecerahan, bukan warna saja:
 * success = lime, teks ink (VALID, Siap dipindai) | info = tint teal, teks teal (Lunas)
 * warning = kuning, teks coklat (Menunggu pembayaran) | danger = rust padat, teks putih
 * (SUDAH DIPAKAI) | neutral = abu bergaris putus (Kedaluwarsa, Selesai) | teal = teal padat
 * (Hadir) | ink = ink, teks lime (Sertifikat terbit) | live = ink, teks putih, titik lime
 * (Sedang berlangsung) | demo = garis putus berisi putih (Data contoh), tetap terbaca di atas
 * teal/ink; DemoChip inverse memberi versi transparan untuk permukaan gelap.
 */
export const badgeToneClass: Record<BadgeTone, string> = {
  success: "bg-spark font-extrabold text-spark-foreground",
  info: "bg-accent text-primary",
  warning: "bg-warning-subtle text-warning",
  danger: "bg-destructive font-extrabold text-destructive-foreground",
  neutral: "border-[1.5px] border-dashed border-neutral-border bg-neutral text-neutral-foreground",
  teal: "bg-primary text-primary-foreground",
  ink: "bg-ink font-extrabold text-spark",
  live: "bg-ink text-ink-foreground",
  demo: "border-[1.5px] border-dashed border-neutral-border bg-card text-muted-foreground",
};

/** Kelas per tone journey (latar + teks), juga dipakai ubin ikon kartu status. */
export const toneClass: Record<Tone, string> = {
  success: badgeToneClass.success,
  warning: badgeToneClass.warning,
  info: badgeToneClass.info,
  danger: badgeToneClass.danger,
  neutral: badgeToneClass.neutral,
};

type StatusBadgeProps = {
  tone: BadgeTone;
  label: string;
  icon?: Icon;
  size?: "md" | "sm";
  className?: string;
};

/**
 * Chip status berbentuk pil: selalu ikon + label teks (tone live memakai titik lime sebagai
 * penanda). Tidak interaktif, tanpa pulse.
 */
export function StatusBadge({
  tone,
  label,
  icon: IconCmp = InfoIcon,
  size = "md",
  className,
}: StatusBadgeProps) {
  return (
    <span
      className={cn(
        "inline-flex w-fit max-w-full shrink-0 items-center rounded-full font-bold",
        size === "sm"
          ? "h-7 gap-1.5 px-2.5 text-xs leading-4"
          : "h-8 gap-1.5 px-3 text-[13px] leading-[18px]",
        badgeToneClass[tone],
        className,
      )}
    >
      {tone === "live" ? (
        <span aria-hidden="true" className="size-2 shrink-0 rounded-full bg-spark" />
      ) : (
        <IconCmp
          aria-hidden="true"
          weight="bold"
          className={cn("shrink-0", size === "sm" ? "size-3.5" : "size-4")}
        />
      )}
      <span className="truncate">{label}</span>
    </span>
  );
}

const JOURNEY_BADGE_TONE: Partial<Record<string, BadgeTone>> = {
  ready_to_scan: "success",
  checked_in: "teal",
  certificate_issued: "ink",
};

/** Tone gaya B untuk satu tampilan journey (lebih rinci dari view.tone). */
export function journeyBadgeTone(view: JourneyView): BadgeTone {
  return JOURNEY_BADGE_TONE[view.variant] ?? view.tone;
}

/** Badge untuk journey peserta. */
export function JourneyBadge({ journey, size }: { journey: Journey; size?: "md" | "sm" }) {
  const view = journeyView(journey);
  return (
    <StatusBadge
      tone={journeyBadgeTone(view)}
      label={view.title}
      icon={journeyIcons[view.icon]}
      size={size}
    />
  );
}

/**
 * Chip "Data contoh" untuk data seed: garis putus, ikon basis data. inverse untuk permukaan
 * teal/ink (teks ink-muted, garis putih).
 */
export function DemoChip({
  className,
  inverse = false,
}: {
  className?: string;
  inverse?: boolean;
}) {
  return (
    <span title={t("demo.tooltip")} className={cn("inline-flex", className)}>
      <StatusBadge
        tone="demo"
        label={t("demo.chip")}
        icon={DatabaseIcon}
        size="sm"
        className={inverse ? "border-white/60 bg-transparent text-ink-muted" : undefined}
      />
      <span className="sr-only">{t("demo.tooltip")}</span>
    </span>
  );
}
