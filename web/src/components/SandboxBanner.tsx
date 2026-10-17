import { FlaskIcon } from "@phosphor-icons/react";
import { t } from "@/copy/id";

export const SANDBOX_BANNER_TEXT = t("banner.sandbox");

/**
 * Banner sandbox. Global: bilah ink tipis paling atas, tidak bisa ditutup, ikon + label,
 * teks ink-muted di atas ink (11,7:1). Checkout: kotak warning (7,18:1) dengan teks lain.
 */
export function SandboxBanner({ variant = "global" }: { variant?: "global" | "checkout" }) {
  const text = variant === "checkout" ? t("banner.sandboxCheckout") : SANDBOX_BANNER_TEXT;
  if (variant === "checkout") {
    return (
      <div
        role="note"
        aria-label={t("banner.sandboxLabel")}
        className="flex items-start gap-2.5 rounded-2xl bg-warning-subtle px-4 py-3 text-sm leading-5 font-medium text-warning"
      >
        <FlaskIcon aria-hidden="true" weight="bold" className="mt-px size-5 shrink-0" />
        <span>{text}</span>
      </div>
    );
  }
  return (
    <div
      role="note"
      aria-label={t("banner.sandboxLabel")}
      className="flex min-h-8 items-center justify-center gap-2 bg-ink px-3 py-1.5 text-center text-xs leading-snug font-medium text-ink-muted sm:px-4 sm:text-[13px]"
    >
      <FlaskIcon aria-hidden="true" weight="bold" className="size-4 shrink-0 text-spark" />
      <span>{text}</span>
    </div>
  );
}
