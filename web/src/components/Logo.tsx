import { APP_NAME, t } from "@/copy/id";
import { cn } from "@/lib/utils";

type LogoProps = {
  size?: number;
  className?: string;
  /** Bungkus logo dalam ubin putih membulat; wajib di atas teal atau ink. */
  tile?: boolean;
};

/** Logo UNIPI (public/brand/unipi.png). */
export function Logo({ size = 40, className, tile = false }: LogoProps) {
  const img = (
    <img
      src="/brand/unipi.png"
      alt={t("brand.logoAlt")}
      width={size}
      height={size}
      decoding="async"
      className={cn("block object-contain", !tile && className)}
    />
  );
  if (!tile) return img;
  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center justify-center rounded-md bg-card p-[5px]",
        className,
      )}
    >
      {img}
    </span>
  );
}

const WORD_HEAD = APP_NAME.slice(0, 5);
const WORD_TAIL = APP_NAME.slice(5);

/**
 * Wordmark "EventBEMHIM" Bricolage 800. tone inverse (di atas teal/ink): "Event" putih,
 * "BEMHIM" lime. tone default (latar terang): "Event" ink, "BEMHIM" teal; lime tidak pernah
 * dipakai sebagai teks di latar terang.
 */
export function Wordmark({
  tone = "default",
  className,
}: {
  tone?: "default" | "inverse";
  className?: string;
}) {
  return (
    <span
      className={cn(
        "font-display leading-none font-extrabold tracking-[-0.02em]",
        tone === "inverse" ? "text-white" : "text-foreground",
        className,
      )}
    >
      {WORD_HEAD}
      <span className={tone === "inverse" ? "text-spark" : "text-primary"}>{WORD_TAIL}</span>
    </span>
  );
}
