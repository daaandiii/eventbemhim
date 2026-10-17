import { XIcon } from "@phosphor-icons/react";
import { AlertDialog as AlertPrimitive, Dialog as DialogPrimitive } from "radix-ui";
import type * as React from "react";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { cn } from "@/lib/utils";

/**
 * Dialog Radix arah B: kartu putih radius 3xl, latar ink transparan, maks 28rem konfirmasi /
 * 40rem form, fokus terkunci, Esc menutup. surface-default menjaga cincin fokus teal.
 */

const overlayClass =
  "fixed inset-0 z-50 bg-ink/55 data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0";
const contentClass =
  "surface-default fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-32px)] w-[calc(100vw-32px)] -translate-x-1/2 -translate-y-1/2 flex-col gap-4 overflow-y-auto rounded-3xl bg-card p-6 text-card-foreground shadow-overlay duration-[240ms] data-open:animate-in data-open:fade-in-0 data-open:zoom-in-[0.98] data-closed:animate-out data-closed:fade-out-0 md:p-7";

type BaseProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: React.ReactNode;
  children?: React.ReactNode;
  footer?: React.ReactNode;
  size?: "confirm" | "form";
};

export function Dialog({
  open,
  onOpenChange,
  title,
  description,
  children,
  footer,
  size = "confirm",
}: BaseProps) {
  return (
    <DialogPrimitive.Root open={open} onOpenChange={onOpenChange}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className={overlayClass} />
        <DialogPrimitive.Content
          className={cn(contentClass, size === "form" ? "max-w-[40rem]" : "max-w-[28rem]")}
        >
          <div className="flex items-start justify-between gap-4">
            <DialogPrimitive.Title className="pt-2 font-display text-xl leading-7 font-extrabold tracking-[-0.015em] md:text-[22px]">
              {title}
            </DialogPrimitive.Title>
            <DialogPrimitive.Close asChild>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t("btn.close")}
                className="-mt-1 -mr-2"
              >
                <XIcon aria-hidden="true" />
              </Button>
            </DialogPrimitive.Close>
          </div>
          {description ? (
            <DialogPrimitive.Description className="text-base text-muted-foreground">
              {description}
            </DialogPrimitive.Description>
          ) : (
            <DialogPrimitive.Description className="sr-only">{title}</DialogPrimitive.Description>
          )}
          {children}
          {footer ? <DialogFooter>{footer}</DialogFooter> : null}
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  );
}

/** Desktop rata kanan [Batal] [Aksi]; mobile bertumpuk, aksi utama di atas. */
export function DialogFooter({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end [&>*]:w-full sm:[&>*]:w-auto">
      {children}
    </div>
  );
}

type ConfirmProps = Omit<BaseProps, "footer" | "children"> & {
  confirmLabel: string;
  cancelLabel?: string;
  onConfirm: () => void;
  destructive?: boolean;
  loading?: boolean;
  children?: React.ReactNode;
  confirmDisabled?: boolean;
};

/** Konfirmasi; varian merusak memakai AlertDialog dengan fokus awal ke "Batal". */
export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  cancelLabel = t("btn.cancel"),
  onConfirm,
  destructive = false,
  loading = false,
  confirmDisabled = false,
  children,
}: ConfirmProps) {
  if (!destructive) {
    return (
      <Dialog
        open={open}
        onOpenChange={onOpenChange}
        title={title}
        description={description}
        footer={
          <>
            <Button variant="secondary" onClick={() => onOpenChange(false)}>
              {cancelLabel}
            </Button>
            <Button
              onClick={onConfirm}
              loading={loading}
              loadingText={t("loading.processing")}
              disabled={confirmDisabled}
            >
              {confirmLabel}
            </Button>
          </>
        }
      >
        {children}
      </Dialog>
    );
  }
  return (
    <AlertPrimitive.Root open={open} onOpenChange={onOpenChange}>
      <AlertPrimitive.Portal>
        <AlertPrimitive.Overlay className={overlayClass} />
        <AlertPrimitive.Content className={cn(contentClass, "max-w-[28rem]")}>
          <AlertPrimitive.Title className="font-display text-xl leading-7 font-extrabold tracking-[-0.015em] md:text-[22px]">
            {title}
          </AlertPrimitive.Title>
          <AlertPrimitive.Description className="text-base text-muted-foreground">
            {description}
          </AlertPrimitive.Description>
          {children}
          <DialogFooter>
            <AlertPrimitive.Cancel asChild>
              <Button variant="secondary">{cancelLabel}</Button>
            </AlertPrimitive.Cancel>
            <Button
              variant="destructive-solid"
              onClick={onConfirm}
              loading={loading}
              loadingText={t("loading.processing")}
              disabled={confirmDisabled}
            >
              {confirmLabel}
            </Button>
          </DialogFooter>
        </AlertPrimitive.Content>
      </AlertPrimitive.Portal>
    </AlertPrimitive.Root>
  );
}
