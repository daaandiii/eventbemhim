import { FlaskIcon } from "@phosphor-icons/react";
import { usePaymentMode } from "@/api/queries";
import { t } from "@/copy/id";

export const SANDBOX_BANNER_TEXT = t("banner.sandbox");

type Variant = "global" | "checkout";

/**
 * Banner sandbox (BL-06, BL-11). Hanya tampil bila server melaporkan payment_mode=sandbox:
 * dari GET /payments/mode (cache lama), atau dari `mode` yang diteruskan pemanggil (mis.
 * payment_mode di daftar kanal checkout). Saat memuat, galat, atau mode lain: tidak tampil,
 * agar peserta di mode produksi tidak pernah membaca "tidak ada uang sungguhan yang ditarik".
 */
export function SandboxBanner({
  variant = "global",
  mode,
}: {
  variant?: Variant;
  /** payment_mode yang sudah diketahui pemanggil; undefined = pakai GET /payments/mode. */
  mode?: string | null;
}) {
  const { data } = usePaymentMode();
  const resolved = mode ?? data?.payment_mode;
  if (resolved !== "sandbox") return null;
  return <SandboxNotice variant={variant} />;
}

/**
 * Tampilan banner tanpa pengecekan mode. Global: bilah ink tipis paling atas, tidak bisa
 * ditutup, ikon + label, teks ink-muted di atas ink (11,7:1). Checkout: kotak warning (7,18:1).
 * Disembunyikan saat dicetak (kuitansi punya pemberitahuan sendiri).
 */
export function SandboxNotice({ variant = "global" }: { variant?: Variant }) {
  if (variant === "checkout") {
    return (
      <div
        role="note"
        aria-label={t("banner.sandboxLabel")}
        className="flex items-start gap-2.5 rounded-2xl bg-warning-subtle px-4 py-3 text-sm leading-5 font-medium text-warning print:hidden"
      >
        <FlaskIcon aria-hidden="true" weight="bold" className="mt-px size-5 shrink-0" />
        <span>{t("banner.sandboxCheckout")}</span>
      </div>
    );
  }
  return (
    <div
      role="note"
      aria-label={t("banner.sandboxLabel")}
      className="flex min-h-8 items-center justify-center gap-2 bg-ink px-3 py-1.5 text-center text-xs leading-snug font-medium text-ink-muted sm:px-4 sm:text-[13px] print:hidden"
    >
      <FlaskIcon aria-hidden="true" weight="bold" className="size-4 shrink-0 text-spark" />
      <span>{SANDBOX_BANNER_TEXT}</span>
    </div>
  );
}
