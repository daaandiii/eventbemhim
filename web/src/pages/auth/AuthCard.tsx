import type { ReactNode } from "react";
import { PageHeading } from "@/components/PageHeading";
import { usePageTitle } from "@/lib/usePageTitle";

/** Kerangka halaman auth (MASTER §10): satu kartu maks 26rem di tengah. */
export function AuthCard({ title, children }: { title: string; children: ReactNode }) {
  usePageTitle(title);
  return (
    <div className="mx-auto w-full max-w-[26rem] px-4 py-10 sm:py-16">
      <div className="flex flex-col gap-6 rounded-lg border border-border bg-card p-4 md:p-6">
        <PageHeading>{title}</PageHeading>
        {children}
      </div>
    </div>
  );
}

/** Tujuan kembali yang aman setelah masuk: hanya jalur internal /app, /panel, /events, /admin. */
export function safeNext(next: string | null, fallback = "/app"): string {
  if (!next) return fallback;
  return /^\/(app|panel|events|admin)(\/|$|\?)/.test(next) ? next : fallback;
}

export function isEmail(value: string): boolean {
  return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value.trim());
}
