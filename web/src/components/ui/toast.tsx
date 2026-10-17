import { CheckCircleIcon, InfoIcon, WarningCircleIcon, XIcon } from "@phosphor-icons/react";
import { useEffect, useRef, useSyncExternalStore } from "react";
import { t } from "@/copy/id";
import { cn } from "@/lib/utils";

/**
 * Toast ringan (MASTER §9.8): sukses/info 5 dtk, peringatan 8 dtk, galat bertahan sampai ditutup,
 * jeda saat hover/fokus, maks 3 bertumpuk. role=status untuk sukses/info, role=alert untuk galat.
 */

export type ToastTone = "success" | "info" | "warning" | "danger";
type ToastItem = { id: number; tone: ToastTone; message: string };

let items: ToastItem[] = [];
let seq = 0;
const listeners = new Set<() => void>();
const emit = () => {
  for (const l of listeners) l();
};

export function toast(message: string, tone: ToastTone = "success"): number {
  seq += 1;
  items = [...items, { id: seq, tone, message }].slice(-3);
  emit();
  return seq;
}

export function dismissToast(id: number): void {
  items = items.filter((i) => i.id !== id);
  emit();
}

const DURATION: Record<ToastTone, number | null> = {
  success: 5000,
  info: 5000,
  warning: 8000,
  danger: null,
};

const toneClass: Record<ToastTone, string> = {
  success: "text-success",
  info: "text-info",
  warning: "text-warning",
  danger: "text-destructive",
};

function ToastView({ item }: { item: ToastItem }) {
  const paused = useRef(false);
  const remaining = useRef(DURATION[item.tone]);
  useEffect(() => {
    if (remaining.current === null) return;
    const tick = 250;
    const handle = setInterval(() => {
      if (paused.current || remaining.current === null) return;
      remaining.current -= tick;
      if (remaining.current <= 0) dismissToast(item.id);
    }, tick);
    return () => clearInterval(handle);
  }, [item.id]);
  const Icon =
    item.tone === "success" ? CheckCircleIcon : item.tone === "info" ? InfoIcon : WarningCircleIcon;
  return (
    <li
      role={item.tone === "danger" ? "alert" : "status"}
      onMouseEnter={() => {
        paused.current = true;
      }}
      onMouseLeave={() => {
        paused.current = false;
      }}
      onFocus={() => {
        paused.current = true;
      }}
      onBlur={() => {
        paused.current = false;
      }}
      className="surface-default flex w-full items-center gap-3 rounded-2xl bg-card py-2 pr-2 pl-4 text-sm shadow-overlay animate-in fade-in-0 slide-in-from-bottom-2"
    >
      <Icon
        aria-hidden="true"
        weight="bold"
        className={cn("size-5 shrink-0", toneClass[item.tone])}
      />
      <p className="flex-1 py-1.5 leading-5 font-medium text-foreground">{item.message}</p>
      <button
        type="button"
        onClick={() => dismissToast(item.id)}
        aria-label={t("toast.close")}
        className="inline-flex size-11 shrink-0 items-center justify-center rounded-full text-muted-foreground hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring"
      >
        <XIcon aria-hidden="true" weight="bold" className="size-4" />
      </button>
    </li>
  );
}

export function Toaster() {
  const list = useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => items,
    () => items,
  );
  return (
    <ol
      aria-label={t("toast.region")}
      className="pointer-events-none fixed inset-x-4 bottom-[calc(72px+env(safe-area-inset-bottom))] z-[60] mx-auto flex max-w-[24rem] flex-col gap-2 md:inset-x-auto md:right-6 md:bottom-6 [&>li]:pointer-events-auto"
    >
      {list.map((item) => (
        <ToastView key={item.id} item={item} />
      ))}
    </ol>
  );
}
