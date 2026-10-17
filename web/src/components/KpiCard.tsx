import type { Icon } from "@phosphor-icons/react";
import { DemoChip } from "@/components/StatusBadge";
import { formatNumber } from "@/lib/idfmt";
import { cn } from "@/lib/utils";

type KpiVariant = "default" | "teal" | "ink";

type KpiCardProps = {
  label: string;
  value: number;
  /** konteks, mis. "dari 120 kursi" */
  context?: string;
  /** 0..1, bar progres opsional (aria-hidden karena angka sudah tertulis) */
  progress?: number;
  demo?: boolean;
  /** formatter nilai (default titik ribuan) */
  format?: (n: number) => string;
  /**
   * default = kartu putih; teal = teal padat, teks putih; ink = ink padat, angka lime
   * (sorotan, mis. saldo). Pakai teal/ink paling banyak satu per baris KPI.
   */
  variant?: KpiVariant;
  /** Ikon kecil di pojok kanan atas (dekoratif). */
  icon?: Icon;
  className?: string;
};

const surface: Record<KpiVariant, string> = {
  default: "bg-card text-foreground shadow-card",
  teal: "surface-inverse bg-primary text-primary-foreground shadow-raised",
  ink: "surface-inverse bg-ink text-ink-foreground shadow-raised",
};
const labelTone: Record<KpiVariant, string> = {
  default: "text-muted-foreground",
  teal: "text-ink-muted",
  ink: "text-ink-muted",
};
const valueTone: Record<KpiVariant, string> = {
  default: "text-foreground",
  teal: "text-primary-foreground",
  ink: "text-spark",
};
const contextTone: Record<KpiVariant, string> = {
  default: "text-muted-foreground",
  teal: "text-ink-muted",
  ink: "text-ink-subtle",
};
const iconTone: Record<KpiVariant, string> = {
  default: "bg-muted text-primary",
  teal: "bg-white/15 text-primary-foreground",
  ink: "bg-white/10 text-spark",
};
const track: Record<KpiVariant, string> = {
  default: "bg-muted",
  teal: "bg-white/20",
  ink: "bg-white/15",
};
const fill: Record<KpiVariant, string> = {
  default: "bg-primary",
  teal: "bg-white",
  ink: "bg-spark",
};

/**
 * Ukuran angka mengikuti lebar kartu (unit cqi, wadah @container) dan panjang teks: maksimal
 * 52px, mengecil agar Rupiah panjang tetap satu baris di kartu sempit. Lebar satu glyph
 * Bricolage 800 dihitung kira-kira 0,6em.
 */
function valueFontSize(text: string): string {
  const fit = Math.floor((100 / (0.6 * Math.max(text.length, 3))) * 10) / 10;
  return `min(3.25rem, ${fit}cqi)`;
}

/** Kartu KPI arah B: label, ikon opsional, angka Bricolage 800 tabular, konteks, bar opsional. */
export function KpiCard({
  label,
  value,
  context,
  progress,
  demo,
  format = formatNumber,
  variant = "default",
  icon: IconCmp,
  className,
}: KpiCardProps) {
  const text = format(value);
  return (
    <div className={cn("flex flex-col rounded-2xl p-5", surface[variant], className)}>
      {/* Wadah @container: di kartu sempit (2 kolom di HP 320-360 px) ikon dekoratif disembunyikan
          agar label satu kata seperti "Pengeluaran" tidak terpotong atau menabrak ikon. */}
      <div className="mb-3.5 flex items-start justify-between gap-2 @container">
        <p
          className={cn(
            "min-w-0 text-[13px] leading-5 font-bold wrap-break-word",
            labelTone[variant],
          )}
        >
          {label}
        </p>
        {IconCmp ? (
          <span
            aria-hidden="true"
            className={cn(
              "hidden size-8 shrink-0 items-center justify-center rounded-sm @min-[8rem]:inline-flex",
              iconTone[variant],
            )}
          >
            <IconCmp weight="bold" className="size-[18px]" />
          </span>
        ) : null}
      </div>
      {demo ? (
        <DemoChip inverse={variant !== "default"} className="-mt-1.5 mb-3 self-start" />
      ) : null}
      <div className="mt-auto @container">
        <p
          className={cn(
            // text-4xl = cadangan bila peramban belum mengenal unit cqi.
            "font-display text-4xl leading-none font-extrabold tracking-[-0.04em] whitespace-nowrap tabular-nums",
            valueTone[variant],
          )}
          style={{ fontSize: valueFontSize(text) }}
        >
          {text}
        </p>
      </div>
      {context ? (
        <p className={cn("mt-2 text-[13px] leading-5 font-semibold", contextTone[variant])}>
          {context}
        </p>
      ) : null}
      {progress !== undefined ? (
        <div
          aria-hidden="true"
          className={cn("mt-3 h-2 w-full overflow-hidden rounded-full", track[variant])}
        >
          <div
            className={cn("h-full rounded-full", fill[variant])}
            style={{ width: `${Math.min(100, Math.max(0, progress * 100))}%` }}
          />
        </div>
      ) : null}
    </div>
  );
}
