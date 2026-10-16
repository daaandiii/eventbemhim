import { FlaskIcon } from "@phosphor-icons/react";
import { t } from "@/copy/id";

export const SANDBOX_BANNER_TEXT = t("banner.sandbox");

/**
 * Banner sandbox global (MASTER §9.10): paling atas, tidak bisa ditutup, ikon + label,
 * teks warning-strong di atas warning-subtle (9,21:1). Varian checkout memakai teks lain.
 */
export function SandboxBanner({ variant = "global" }: { variant?: "global" | "checkout" }) {
  const text = variant === "checkout" ? t("banner.sandboxCheckout") : SANDBOX_BANNER_TEXT;
  if (variant === "checkout") {
    return (
      <div
        role="note"
        aria-label={t("banner.sandboxLabel")}
        className="flex items-start gap-2 rounded-lg bg-warning-subtle px-4 py-3 text-sm text-warning-strong"
      >
        <FlaskIcon aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-warning" />
        <span>{text}</span>
      </div>
    );
  }
  return (
    <div
      role="note"
      aria-label={t("banner.sandboxLabel")}
      className="flex min-h-10 items-center justify-center gap-2 bg-warning-subtle px-4 py-2 text-center text-sm text-warning-strong"
    >
      <FlaskIcon aria-hidden="true" className="size-5 shrink-0 text-warning" />
      <span>{text}</span>
    </div>
  );
}
