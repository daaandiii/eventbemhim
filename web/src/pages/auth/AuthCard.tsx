import { type Icon, TicketIcon } from "@phosphor-icons/react";
import type { ReactNode } from "react";
import { PageHeading } from "@/components/PageHeading";
import { Perforation } from "@/components/Perforation";
import { usePageTitle } from "@/lib/usePageTitle";
import { RingPattern } from "@/pages/Beranda";

/**
 * Kerangka halaman auth arah B: satu kartu putih rounded-3xl (maks 28rem) di latar #F2F6F5,
 * berbentuk tiket. Kepala teal berisi ubin ikon lime (bawaan ikon tiket, motif merek) dan judul
 * putih; takik di batas kepala dan isi; potongan bawah (footer) opsional dipisah perforasi untuk
 * tautan sekunder.
 */
export function AuthCard({
  title,
  icon: IconCmp = TicketIcon,
  footer,
  children,
}: {
  title: string;
  icon?: Icon;
  footer?: ReactNode;
  children: ReactNode;
}) {
  usePageTitle(title);
  return (
    <div className="mx-auto w-full max-w-[28rem] px-4 py-10 sm:py-14">
      <div className="overflow-hidden rounded-3xl bg-card text-card-foreground shadow-raised">
        <div className="surface-inverse relative overflow-hidden bg-primary px-6 pt-6 pb-8 text-primary-foreground sm:px-8 sm:pt-7">
          <RingPattern corner />
          <span
            aria-hidden="true"
            className="relative inline-flex size-12 items-center justify-center rounded-2xl bg-spark text-spark-foreground"
          >
            <IconCmp weight="bold" className="size-6" />
          </span>
          <PageHeading className="relative mt-4 text-[30px] leading-9 text-white sm:text-[34px] sm:leading-10">
            {title}
          </PageHeading>
        </div>
        {/* Takik tiket tepat di batas kepala teal dan isi putih (tanpa garis putus). */}
        <div className="relative">
          <Perforation className="absolute inset-x-0 -top-3" lineClassName="border-transparent" />
        </div>
        <div className="flex flex-col gap-6 px-6 pt-7 pb-7 sm:px-8">{children}</div>
        {footer ? (
          <>
            <Perforation />
            <div className="px-6 pt-2 pb-5 sm:px-8">{footer}</div>
          </>
        ) : null}
      </div>
    </div>
  );
}

/** Kelas tautan teks auth: teal bergaris bawah, target sentuh 44px. */
export const authLinkClass =
  "inline-flex min-h-11 items-center font-bold text-primary underline decoration-2 underline-offset-4 hover:text-primary-hover";

/** Tujuan kembali yang aman setelah masuk: hanya jalur internal /app, /panel, /events, /admin. */
export function safeNext(next: string | null, fallback = "/app"): string {
  if (!next) return fallback;
  return /^\/(app|panel|events|admin)(\/|$|\?)/.test(next) ? next : fallback;
}

export function isEmail(value: string): boolean {
  return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value.trim());
}
