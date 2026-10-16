import { type Icon, MagnifyingGlassIcon, WarningCircleIcon } from "@phosphor-icons/react";
import type { ReactNode } from "react";
import { errorMessage, errorRef } from "@/api/client";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { cn } from "@/lib/utils";

/** Empty state (MASTER §9.12): ikon 32px, judul 18/700, isi, satu aksi. */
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
        "flex flex-col items-start gap-3 rounded-lg border border-border bg-card p-6",
        className,
      )}
    >
      <IconCmp aria-hidden="true" className="size-8 text-muted-foreground" />
      {title ? <p className="text-lg font-bold">{title}</p> : null}
      <p className="max-w-[68ch] text-base text-muted-foreground">{body}</p>
      {action}
    </div>
  );
}

/** Skeleton statis warna muted (tanpa shimmer). */
export function Skeleton({ className }: { className?: string }) {
  return <div aria-hidden="true" className={cn("rounded-md bg-muted", className)} />;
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
        "flex flex-col items-start gap-3 rounded-lg bg-destructive-subtle p-4 text-destructive",
        className,
      )}
    >
      <p className="flex items-start gap-2 font-bold">
        <WarningCircleIcon aria-hidden="true" weight="bold" className="mt-0.5 size-5 shrink-0" />
        <span>{errorMessage(error)}</span>
      </p>
      {ref ? <p className="text-sm">{ref}</p> : null}
      {onRetry ? (
        <Button variant="outline" onClick={onRetry}>
          {t("btn.retry")}
        </Button>
      ) : null}
    </div>
  );
}

/** Banner inline (MASTER §9.10): tone dibawa latar + ikon + judul, tanpa garis kiri. */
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
    warning: "bg-warning-subtle text-warning-strong",
    danger: "bg-destructive-subtle text-destructive",
  }[tone];
  return (
    <div className={cn("flex items-start gap-3 rounded-lg px-4 py-3", toneCls, className)}>
      <IconCmp aria-hidden="true" weight="bold" className="mt-0.5 size-5 shrink-0" />
      <div className="flex flex-col gap-1">
        {title ? <p className="text-base font-bold">{title}</p> : null}
        {children ? <div className="text-sm leading-5 text-foreground">{children}</div> : null}
      </div>
    </div>
  );
}
