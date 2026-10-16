import { t } from "@/copy/id";

type LogoProps = {
  size?: number;
  className?: string;
};

/** Logo UNIPI (public/brand/unipi.png). */
export function Logo({ size = 40, className }: LogoProps) {
  return (
    <img
      src="/brand/unipi.png"
      alt={t("brand.logoAlt")}
      width={size}
      height={size}
      decoding="async"
      className={className}
    />
  );
}
