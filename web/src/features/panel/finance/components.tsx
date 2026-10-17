import type { ReactNode } from "react";
import { CopyButton } from "@/components/CopyButton";
import { Field } from "@/components/ui/input";
import { pt } from "@/copy/panel";
import { ToneBadge } from "@/features/panel/components";
import { countChars, NOTE_MAX, type StatusView } from "@/features/panel/finance/format";
import { segmentClass, segmentTrackClass } from "@/features/panel/ui";
import { cn } from "@/lib/utils";

/*
 * Potongan UI bersama halaman keuangan panel (kasus refund, tinjauan pembayaran, dana, kuitansi).
 * Primitif generik tetap dari components/ui dan features/panel/ui.
 */

export const textareaClass =
  "min-h-28 w-full rounded-md border border-input bg-card px-4 py-3 text-base text-foreground focus-visible:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring aria-invalid:border-2 aria-invalid:border-destructive";

/** Catatan/alasan wajib (textarea) dengan penghitung karakter; batas 500 seperti server. */
export function NoteField({
  label,
  help,
  value,
  onChange,
  error,
  max = NOTE_MAX,
}: {
  label: string;
  help?: ReactNode;
  value: string;
  onChange: (v: string) => void;
  error?: string;
  max?: number;
}) {
  const used = countChars(value);
  return (
    <Field
      label={label}
      error={error}
      help={
        <>
          {help ? <span className="block">{help}</span> : null}
          <span className="block">{pt("fin.note.counter", { n: used, max })}</span>
        </>
      }
    >
      {(p) => (
        <textarea
          {...p}
          rows={3}
          value={value}
          maxLength={max}
          onChange={(e) => onChange(e.target.value)}
          className={textareaClass}
        />
      )}
    </Field>
  );
}

/** Lencana status dari StatusView (ikon + label, bukan warna saja). */
export function StatusPill({ view, size = "sm" }: { view: StatusView; size?: "sm" | "md" }) {
  return <ToneBadge tone={view.tone} label={view.label} icon={view.icon} size={size} />;
}

/** Rujukan (merchant_ref / provider_ref) dengan tombol salin; token panjang dipecah di HP. */
export function RefLine({ label, value }: { label: string; value: string | null | undefined }) {
  if (!value) return null;
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
      <span className="text-muted-foreground">{label}</span>
      <span className="font-mono text-sm break-all">{value}</span>
      <CopyButton
        value={value}
        size="sm"
        variant="ghost"
        label={pt("fin.copy")}
        aria-label={pt("fin.copyLabel", { label })}
      />
    </div>
  );
}

/** Daftar label: nilai rapat untuk rincian nominal di sel tabel atau kartu. */
export function KeyValues({
  rows,
  className,
}: {
  rows: { label: string; value: ReactNode; strong?: boolean }[];
  className?: string;
}) {
  return (
    <dl className={cn("grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 text-sm", className)}>
      {rows.map((r) => (
        <div key={r.label} className="contents">
          <dt className="text-muted-foreground">{r.label}</dt>
          <dd className={cn("text-right tabular-nums wrap-break-word", r.strong && "font-bold")}>
            {r.value}
          </dd>
        </div>
      ))}
    </dl>
  );
}

/** Filter segmen tingkat dua (tombol aria-pressed, sesuai konvensi repo) dengan lencana jumlah opsional. */
export function SegmentTabs<T extends string>({
  label,
  value,
  onChange,
  options,
}: {
  label: string;
  value: T;
  onChange: (v: T) => void;
  options: { value: T; label: string; count?: number | null }[];
}) {
  return (
    <div className="-mx-4 -my-1 overflow-x-auto px-4 py-1 sm:-mx-1 sm:px-1">
      <fieldset aria-label={label} className={segmentTrackClass}>
        {options.map((o) => (
          <button
            key={o.value}
            type="button"
            aria-pressed={value === o.value}
            onClick={() => onChange(o.value)}
            className={segmentClass(value === o.value)}
          >
            {o.label}
            {typeof o.count === "number" ? (
              <span
                className={cn(
                  "inline-flex min-w-6 items-center justify-center rounded-full px-1.5 text-xs tabular-nums",
                  value === o.value ? "bg-white/20" : "bg-card text-foreground",
                )}
              >
                <span className="sr-only">{pt("fin.count.sr")}</span>
                {o.count}
              </span>
            ) : null}
          </button>
        ))}
      </fieldset>
    </div>
  );
}
