import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

/**
 * h1 halaman, satu per halaman. tabIndex -1 agar fokus bisa dipindah ke sini saat ganti rute.
 * Varian display untuk judul beranda (MASTER §3).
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
          ? "text-[clamp(2.5rem,1.6rem+3.2vw,3.5rem)] leading-[1.08] tracking-[-0.02em]"
          : "text-[32px] leading-[38px] tracking-[-0.015em] md:text-[40px] md:leading-[46px]",
        className,
      )}
    >
      {children}
    </h1>
  );
}
