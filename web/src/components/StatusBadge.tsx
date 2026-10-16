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
import { type JourneyIconName, journeyView, type Tone } from "@/features/journey/journey";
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

/** Tone status (MASTER §2.5): latar subtle + teks/ikon kuat, kontras minimal 4,73:1. */
export const toneClass: Record<Tone, string> = {
  success: "bg-success-subtle text-success",
  warning: "bg-warning-subtle text-warning",
  info: "bg-info-subtle text-info",
  danger: "bg-destructive-subtle text-destructive",
  neutral: "bg-muted text-muted-foreground",
};

type StatusBadgeProps = {
  tone: Tone;
  label: string;
  icon?: Icon;
  size?: "md" | "sm";
  className?: string;
};

/** Selalu ikon + label teks (MASTER §9.4). Tidak interaktif, tanpa titik, tanpa pulse. */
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
        "inline-flex w-fit max-w-full items-center gap-1.5 rounded-sm px-2 py-0.5 font-bold",
        size === "sm" ? "text-[13px] leading-[18px]" : "text-sm leading-5",
        toneClass[tone],
        className,
      )}
    >
      <IconCmp aria-hidden="true" weight="bold" className="size-4 shrink-0" />
      <span className="truncate">{label}</span>
    </span>
  );
}

/** Badge untuk journey peserta. */
export function JourneyBadge({ journey, size }: { journey: Journey; size?: "md" | "sm" }) {
  const view = journeyView(journey);
  return (
    <StatusBadge tone={view.tone} label={view.title} icon={journeyIcons[view.icon]} size={size} />
  );
}

/** Chip "Data contoh" untuk data seed (MASTER §9.12). */
export function DemoChip({ className }: { className?: string }) {
  return (
    <span title={t("demo.tooltip")} className={cn("inline-flex", className)}>
      <StatusBadge tone="neutral" label={t("demo.chip")} icon={DatabaseIcon} size="sm" />
      <span className="sr-only">{t("demo.tooltip")}</span>
    </span>
  );
}
