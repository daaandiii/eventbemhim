import { CaretRightIcon, WarningCircleIcon } from "@phosphor-icons/react";
import type { ReactNode } from "react";
import { PageHeading } from "@/components/PageHeading";
import { cn } from "@/lib/utils";

/*
 * Primitif tampilan bersama panel panitia dan admin, arah B "Teal Berani": kartu putih radius 3xl
 * di atas latar tint, judul Bricolage, navigasi pil dengan aktif teal. Sengaja tanpa impor API,
 * SSE, atau QR agar chunk lazy admin tidak ikut memuat kode khusus panel.
 */

/** Permukaan kartu: putih, radius 3xl, bayangan lembut (tanpa garis tepi). */
export const cardClass = "flex flex-col gap-4 rounded-3xl bg-card p-5 shadow-card md:p-6";

/** Judul bagian di luar kartu (h2 halaman). */
export const sectionTitleClass =
  "font-display text-xl leading-7 font-extrabold tracking-[-0.015em] md:text-[22px]";

/** Judul di dalam kartu (h2/h3), Bricolage 700 19px seperti kartu funnel di mockup. */
export const cardTitleClass =
  "font-display text-lg leading-6 font-bold tracking-[-0.01em] md:text-[19px]";

/** Select bawaan peramban disamakan dengan Input: 48px, radius md, garis input 3,55:1. */
export const selectClass =
  "h-12 w-full min-w-0 rounded-md border border-input bg-card px-4 text-base font-normal text-foreground focus-visible:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:bg-muted disabled:text-muted-foreground";

/** Label pembungkus select: label di atas, tebal 14px. */
export const fieldLabelClass = "flex flex-col gap-1.5 text-sm font-bold text-foreground";

/** Tautan berdiri sendiri (bukan di dalam kalimat): teal tebal, area sentuh 44px. */
export const textLinkClass =
  "inline-flex min-h-11 items-center gap-1.5 font-bold text-primary underline-offset-[3px] hover:text-primary-hover hover:underline";

/**
 * Tautan di sel tabel: area sentuh tetap 44px. Margin negatif hanya di md ke atas (tabel ber-padding
 * sel); di bawah md DataTable memakai kartu tanpa padding sel, jadi margin negatif akan menumpuk.
 */
export const tableLinkClass = cn(textLinkClass, "md:-my-2.5");

/** Untuk tombol sm (44px) di sel tabel, alasan sama dengan tableLinkClass. */
export const tableButtonClass = "md:-my-2";

/**
 * Navigasi utama panel/admin berbentuk pil: aktif teal padat teks putih (6,93:1), lainnya pil
 * putih teks ink. Bedanya kecerahan latar, bukan rona saja; aria-current dipasang NavLink.
 */
export function pillNavClass({ isActive }: { isActive: boolean }): string {
  return cn(
    "inline-flex min-h-11 items-center gap-2 rounded-full px-4 text-sm font-bold whitespace-nowrap transition-colors duration-150 ease-(--ease-out) [&_svg]:size-5 [&_svg]:shrink-0",
    isActive
      ? "bg-primary text-primary-foreground shadow-1"
      : "bg-card text-foreground shadow-1 hover:bg-accent hover:text-accent-foreground",
  );
}

/** Jalur tab tingkat dua (tab event, tab refund): pil di dalam jalur tint. */
export const segmentTrackClass = "inline-flex w-max items-center gap-1 rounded-full bg-muted p-1";

/** Item jalur tab: aktif teal padat (5,88:1 terhadap jalur), lainnya teks meta (8,54:1 di tint). */
export function segmentClass(isActive: boolean): string {
  return cn(
    "inline-flex min-h-11 items-center gap-2 rounded-full px-4 text-sm font-bold whitespace-nowrap transition-colors duration-150 ease-(--ease-out)",
    isActive
      ? "bg-primary text-primary-foreground shadow-1"
      : "text-meta hover:bg-card hover:text-foreground",
  );
}

/** Kepala halaman: h1 (+ chip opsional seperti Data contoh), pengantar, aksi di kanan. */
export function PageHeader({
  title,
  lead,
  chip,
  actions,
}: {
  title: string;
  lead?: ReactNode;
  chip?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <div className="flex min-w-0 flex-col gap-2">
        <div className="flex flex-wrap items-center gap-3">
          <PageHeading>{title}</PageHeading>
          {chip}
        </div>
        {lead ? <p className="max-w-[68ch] text-base text-muted-foreground">{lead}</p> : null}
      </div>
      {actions ? <div className="flex flex-wrap gap-2 sm:justify-end">{actions}</div> : null}
    </div>
  );
}

/** Bagian halaman panel: judul h2 + aksi opsional, isi di bawahnya (tanpa kartu). */
export function Section({
  title,
  actions,
  children,
  className,
}: {
  title: string;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={cn("flex flex-col gap-4", className)}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className={sectionTitleClass}>{title}</h2>
        {actions ? <div className="flex flex-wrap gap-2">{actions}</div> : null}
      </div>
      {children}
    </section>
  );
}

/** Kartu panel dengan judul di dalam (h2 bawaan), meta redup atau aksi di kanan judul. */
export function Card({
  title,
  as: Heading = "h2",
  meta,
  actions,
  children,
  className,
}: {
  title?: string;
  as?: "h2" | "h3";
  meta?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={cn(cardClass, className)}>
      {title ? (
        <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
          <Heading className={cardTitleClass}>{title}</Heading>
          {meta ? (
            <span className="text-[13px] leading-5 font-semibold text-muted-foreground">
              {meta}
            </span>
          ) : null}
          {actions ? <div className="flex flex-wrap gap-2">{actions}</div> : null}
        </div>
      ) : null}
      {children}
    </section>
  );
}

/** Galat form di atas field: role alert, latar rust muda, ikon + teks (bukan warna saja). */
export function FormError({ children }: { children: ReactNode }) {
  return (
    <p
      role="alert"
      className="flex items-start gap-2 rounded-2xl bg-destructive-subtle px-4 py-3 text-sm font-bold text-destructive"
    >
      <WarningCircleIcon aria-hidden="true" weight="bold" className="mt-0.5 size-4 shrink-0" />
      <span>{children}</span>
    </p>
  );
}

/** details/summary dengan caret; summary 44px, marker bawaan disembunyikan. */
export function Disclosure({
  summary,
  children,
  className,
}: {
  summary: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <details className={cn("group", className)}>
      <summary className="inline-flex min-h-11 cursor-pointer list-none items-center gap-1.5 text-sm font-bold text-primary hover:text-primary-hover [&::-webkit-details-marker]:hidden">
        <CaretRightIcon
          aria-hidden="true"
          weight="bold"
          className="size-4 shrink-0 transition-transform duration-150 group-open:rotate-90"
        />
        {summary}
      </summary>
      {children}
    </details>
  );
}

/** Batang progres dekoratif (aria-hidden): angkanya selalu tertulis di dekat batang. */
export function Meter({
  ratio,
  min = 0,
  className,
  trackClassName = "bg-muted",
  fillClassName = "bg-primary",
}: {
  ratio: number;
  /** lebar minimum 0..1 agar nilai kecil tetap terlihat */
  min?: number;
  className?: string;
  trackClassName?: string;
  fillClassName?: string;
}) {
  const pct = Math.min(100, Math.max(min, ratio) * 100);
  return (
    <div
      aria-hidden="true"
      className={cn("h-2 w-full overflow-hidden rounded-full", trackClassName, className)}
    >
      <div className={cn("h-full rounded-full", fillClassName)} style={{ width: `${pct}%` }} />
    </div>
  );
}
