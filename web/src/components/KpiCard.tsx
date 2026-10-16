import { DemoChip } from "@/components/StatusBadge";
import { formatNumber } from "@/lib/idfmt";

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
};

/** Kartu KPI (MASTER §9.6): label, angka Bricolage tabular, konteks, bar opsional. */
export function KpiCard({
  label,
  value,
  context,
  progress,
  demo,
  format = formatNumber,
}: KpiCardProps) {
  return (
    <div className="flex flex-col gap-1 rounded-lg border border-border bg-card p-4 md:p-6">
      <div className="flex items-start justify-between gap-2">
        <p className="text-sm font-bold text-muted-foreground">{label}</p>
        {demo ? <DemoChip /> : null}
      </div>
      <p className="font-display text-[32px] leading-9 font-extrabold tabular-nums md:text-4xl md:leading-10">
        {format(value)}
      </p>
      {context ? <p className="text-sm text-muted-foreground">{context}</p> : null}
      {progress !== undefined ? (
        <div aria-hidden="true" className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-muted">
          <div
            className="h-full bg-primary"
            style={{ width: `${Math.min(100, Math.max(0, progress * 100))}%` }}
          />
        </div>
      ) : null}
    </div>
  );
}
