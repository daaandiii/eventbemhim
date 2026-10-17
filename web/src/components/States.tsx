import { type Icon, MagnifyingGlassIcon, WarningCircleIcon } from "@phosphor-icons/react";
import type { ReactNode } from "react";
import { errorMessage, errorRef } from "@/api/client";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { cn } from "@/lib/utils";

/** Empty state arah B: ubin ikon tint teal, judul Bricolage, isi, satu aksi. */
export function EmptyState({
  icon: IconCmp = MagnifyingGlassIcon,
  title,
  body,
  action,
  className,
}: {
  icon?: Icon;
  title?: string;
  body: string;
  action?: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex flex-col items-start gap-3 rounded-3xl bg-card p-6 shadow-card md:p-7",
        className,
      )}
    >
      <span
        aria-hidden="true"
        className="inline-flex size-14 items-center justify-center rounded-lg bg-muted text-primary"
      >
        <IconCmp weight="bold" className="size-7" />
      </span>
      {title ? (
        <p className="font-display text-xl leading-7 font-bold tracking-[-0.015em]">{title}</p>
      ) : null}
      <p className="max-w-[68ch] text-base text-muted-foreground">{body}</p>
      {action}
    </div>
  );
}

/** Skeleton statis tint teal (tanpa shimmer, aman untuk reduced motion). */
export function Skeleton({ className }: { className?: string }) {
  return <div aria-hidden="true" className={cn("rounded-2xl bg-muted", className)} />;
}

/** Placeholder daftar yang sedang dimuat; mengumumkan "Memuat…" ke pembaca layar. */
export function LoadingBlock({ rows = 3, className }: { rows?: number; className?: string }) {
  return (
    <div className={cn("flex flex-col gap-3", className)}>
      <p role="status" className="sr-only">
        {t("loading.generic")}
      </p>
      {Array.from({ length: rows }, (_, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: baris skeleton statis tanpa identitas.
        <Skeleton key={i} className="h-24 w-full" />
      ))}
    </div>
  );
}

/** Error state: penyebab + satu tindakan (Coba lagi), kode referensi bila galat server. */
export function ErrorState({
  error,
  onRetry,
  className,
}: {
  error: unknown;
  onRetry?: () => void;
  className?: string;
}) {
  const ref = errorRef(error);
  return (
    <div
      role="alert"
      className={cn(
        "flex flex-col items-start gap-3 rounded-2xl bg-destructive-subtle p-4 text-destructive md:p-5",
        className,
      )}
    >
      <p className="flex items-start gap-2 font-bold">
        <WarningCircleIcon aria-hidden="true" weight="bold" className="mt-0.5 size-5 shrink-0" />
        <span>{errorMessage(error)}</span>
      </p>
      {ref ? <p className="text-sm">{ref}</p> : null}
      {onRetry ? (
        <Button variant="secondary" onClick={onRetry}>
          {t("btn.retry")}
        </Button>
      ) : null}
    </div>
  );
}

/**
 * Banner inline: tone dibawa latar + ikon + judul, tanpa garis kiri. Judul berwarna tone
 * (kontras minimal 5,82:1), isi berwarna ink.
 */
export function Alert({
  tone,
  icon: IconCmp = WarningCircleIcon,
  title,
  children,
  className,
}: {
  tone: "info" | "success" | "warning" | "danger";
  icon?: Icon;
  title?: string;
  children?: ReactNode;
  className?: string;
}) {
  const toneCls = {
    info: "bg-info-subtle text-info",
    success: "bg-success-subtle text-success",
    warning: "bg-warning-subtle text-warning",
    danger: "bg-destructive-subtle text-destructive",
  }[tone];
  return (
    <div className={cn("flex items-start gap-3 rounded-2xl px-4 py-3.5", toneCls, className)}>
      <IconCmp aria-hidden="true" weight="bold" className="mt-0.5 size-5 shrink-0" />
      <div className="flex flex-col gap-1">
        {title ? <p className="text-base font-bold">{title}</p> : null}
        {children ? <div className="text-sm leading-5 text-foreground">{children}</div> : null}
      </div>
    </div>
  );
}
