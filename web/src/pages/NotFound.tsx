import { ArrowRightIcon } from "@phosphor-icons/react";
import { Link, useLocation } from "react-router";
import { PageHeading } from "@/components/PageHeading";
import { Perforation } from "@/components/Perforation";
import { buttonVariants } from "@/components/ui/button";
import { t } from "@/copy/id";
import { usePageTitle } from "@/lib/usePageTitle";
import { RingPattern } from "@/pages/Beranda";

/**
 * 404 arah B: pita teal dengan judul, penjelasan, CTA lime ke beranda dan tautan ke daftar event.
 * Di layar lebar ada potongan tiket "404" miring berisi alamat yang dicari (hiasan, aria-hidden).
 */
export default function NotFound() {
  usePageTitle(t("err.404.title"));
  const { pathname } = useLocation();
  return (
    <section className="surface-inverse relative overflow-hidden bg-primary text-primary-foreground">
      <RingPattern corner className="md:hidden" />
      {/* min-h md memberi ruang agar cincin di belakang tiket tidak keluar dari pita. */}
      <div className="relative mx-auto grid w-full max-w-[72rem] items-center gap-12 px-4 pt-12 pb-16 sm:px-6 md:min-h-[30rem] md:grid-cols-[minmax(0,1fr)_16rem] md:pt-16 md:pb-24 lg:grid-cols-[minmax(0,1fr)_18rem] lg:px-8">
        <div className="flex max-w-[36rem] flex-col items-start">
          <PageHeading className="text-white">{t("err.404.title")}</PageHeading>
          <p className="mt-4 text-lg leading-relaxed text-ink-muted">{t("err.404.body")}</p>
          <div className="mt-8 flex w-full flex-col gap-3 sm:w-auto sm:flex-row sm:flex-wrap">
            <Link
              to="/"
              className={buttonVariants({ variant: "primary", size: "lg", block: "mobile" })}
            >
              {t("btn.home")}
            </Link>
            <Link
              to="/events"
              className={buttonVariants({
                variant: "inverse-outline",
                size: "lg",
                block: "mobile",
              })}
            >
              {t("btn.seeAll")}
              <ArrowRightIcon aria-hidden="true" weight="bold" />
            </Link>
          </div>
        </div>
        <div aria-hidden="true" className="relative hidden md:block">
          <RingPattern className="absolute top-1/2 left-1/2 size-[20rem] -translate-x-1/2 -translate-y-1/2 lg:size-[24rem]" />
          <div className="relative rotate-6 overflow-hidden rounded-3xl bg-card text-card-foreground shadow-overlay">
            <p className="px-6 pt-6 pb-4 font-display text-[88px] leading-none font-extrabold tracking-[-0.04em] text-primary-strong tabular-nums">
              404
            </p>
            <Perforation notchClassName="bg-primary" />
            <p className="truncate px-6 pt-3 pb-6 font-mono text-sm font-bold tracking-[0.06em] text-primary">
              {pathname}
            </p>
          </div>
        </div>
      </div>
    </section>
  );
}
