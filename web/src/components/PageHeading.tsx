import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

/**
 * h1 halaman, satu per halaman. tabIndex -1 agar fokus bisa dipindah ke sini saat ganti rute.
 * Bricolage 800 rapat. Varian display untuk judul beranda/hero (38 sampai 56px). Di atas teal,
 * tambahkan className="text-white".
 */
export function PageHeading({
  children,
  display = false,
  className,
}: {
  children: ReactNode;
  display?: boolean;
  className?: string;
}) {
  return (
    <h1
      tabIndex={-1}
      className={cn(
        "font-display font-extrabold text-foreground",
        display
          ? "text-[clamp(2.375rem,1.5rem+3.4vw,3.5rem)] leading-[1.04] tracking-[-0.03em]"
          : "text-[32px] leading-[38px] tracking-[-0.025em] md:text-[40px] md:leading-[46px]",
        className,
      )}
    >
      {children}
    </h1>
  );
}
