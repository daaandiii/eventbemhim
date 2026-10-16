import type { ReactNode } from "react";

/** h1 halaman. tabIndex -1 agar fokus bisa dipindah ke sini saat ganti rute. */
export function PageHeading({ children }: { children: ReactNode }) {
  return (
    <h1
      tabIndex={-1}
      className="font-display text-3xl font-extrabold tracking-tight text-foreground sm:text-4xl"
    >
      {children}
    </h1>
  );
}
