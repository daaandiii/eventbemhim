import { CheckCircleIcon, MagnifyingGlassIcon } from "@phosphor-icons/react";
import { useDeferredValue, useMemo } from "react";
import { useSearchParams } from "react-router";
import { useEvents } from "@/api/queries";
import { EventCard } from "@/components/EventCard";
import { PageHeading } from "@/components/PageHeading";
import { EmptyState, ErrorState, Skeleton } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { t } from "@/copy/id";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { RingPattern } from "@/pages/Beranda";

/** Salinan tambahan halaman daftar event arah B. */
const eventsCopy = {
  lead: "Seminar, workshop, lomba, dan kegiatan lain dari BEM dan HIMA UNIPI.",
} as const;

type PriceFilter = "all" | "free" | "paid";

/**
 * /events arah B: pita judul teal, kartu pencarian putih yang menumpang tepi pita (cari, filter
 * Semua, Gratis, Berbayar, Penyelenggara), lalu grid kartu event.
 */
export default function Events() {
  usePageTitle(t("events.title"));
  const [params, setParams] = useSearchParams();
  const q = params.get("q") ?? "";
  const price = (params.get("harga") as PriceFilter | null) ?? "all";
  const org = params.get("org") ?? "";
  const deferredQ = useDeferredValue(q);
  const { data, isPending, isError, error, refetch } = useEvents(deferredQ, "");

  const update = (key: string, value: string) => {
    const next = new URLSearchParams(params);
    if (value) next.set(key, value);
    else next.delete(key);
    setParams(next, { replace: true });
  };

  const orgs = useMemo(() => {
    const map = new Map<string, string>();
    for (const e of data?.items ?? []) map.set(e.org.slug, e.org.name);
    return [...map.entries()].sort((a, b) => a[1].localeCompare(b[1]));
  }, [data]);

  const items = (data?.items ?? [])
    .filter((e) => e.status === "published")
    .filter((e) => (price === "free" ? e.is_free : price === "paid" ? !e.is_free : true))
    .filter((e) => !org || e.org.slug === org)
    .sort((a, b) => a.starts_at.localeCompare(b.starts_at));
  const filtered = Boolean(q || org || price !== "all");

  // Chip filter: keadaan terpilih dibedakan isi teal padat + ikon centang, bukan warna saja.
  const chip = (value: PriceFilter, label: string) => {
    const pressed = price === value;
    return (
      <button
        type="button"
        aria-pressed={pressed}
        onClick={() => update("harga", value === "all" ? "" : value)}
        className={cn(
          "inline-flex min-h-11 items-center gap-1.5 rounded-full border-2 px-4 text-sm font-bold transition-colors",
          pressed
            ? "border-primary bg-primary text-primary-foreground hover:bg-primary-hover"
            : "border-border bg-card text-foreground hover:border-input hover:bg-background",
        )}
      >
        {pressed ? (
          <CheckCircleIcon aria-hidden="true" weight="bold" className="size-4 shrink-0" />
        ) : null}
        {label}
      </button>
    );
  };

  return (
    <div className="pb-16 md:pb-20">
      <section className="surface-inverse relative overflow-hidden bg-primary text-primary-foreground">
        <RingPattern corner className="lg:size-56 xl:size-64" />
        <div className="relative mx-auto w-full max-w-[72rem] px-4 pt-8 pb-20 sm:px-6 md:pt-12 md:pb-24 lg:px-8">
          <PageHeading className="text-white">{t("events.title")}</PageHeading>
          <p className="mt-3 max-w-[38rem] text-lg leading-relaxed text-ink-muted">
            {eventsCopy.lead}
          </p>
        </div>
      </section>

      <div className="relative z-10 mx-auto -mt-14 flex w-full max-w-[72rem] flex-col gap-6 px-4 sm:px-6 lg:px-8">
        <search className="flex flex-col gap-4 rounded-3xl bg-card p-5 text-card-foreground shadow-raised md:p-6">
          <div className="flex flex-col gap-4 md:flex-row md:items-end">
            <div className="flex flex-1 flex-col gap-1.5">
              <label htmlFor="cari-event" className="text-sm font-bold">
                {t("events.search")}
              </label>
              <div className="relative">
                <MagnifyingGlassIcon
                  aria-hidden="true"
                  weight="bold"
                  className="pointer-events-none absolute top-1/2 left-4 size-5 -translate-y-1/2 text-muted-foreground"
                />
                <Input
                  id="cari-event"
                  type="search"
                  value={q}
                  onChange={(e) => update("q", e.target.value)}
                  placeholder={t("events.searchPlaceholder")}
                  className="pl-11"
                />
              </div>
            </div>
            <div className="flex flex-col gap-1.5 md:w-64">
              <label htmlFor="filter-org" className="text-sm font-bold">
                {t("events.filter.org")}
              </label>
              <select
                id="filter-org"
                value={org}
                onChange={(e) => update("org", e.target.value)}
                className="h-12 w-full rounded-md border border-input bg-card px-4 text-base text-foreground focus-visible:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              >
                <option value="">{t("events.filter.orgAll")}</option>
                {orgs.map(([slug, name]) => (
                  <option key={slug} value={slug}>
                    {name}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <fieldset className="flex flex-wrap gap-2">
            <legend className="sr-only">{t("events.filter.label")}</legend>
            {chip("all", t("events.filter.all"))}
            {chip("free", t("events.filter.free"))}
            {chip("paid", t("events.filter.paid"))}
          </fieldset>
        </search>

        {isPending ? (
          <>
            <p role="status" className="sr-only">
              {t("loading.generic")}
            </p>
            <div
              aria-hidden="true"
              className="grid grid-cols-1 gap-6 md:grid-cols-2 xl:grid-cols-3"
            >
              <Skeleton className="h-[25rem] rounded-3xl" />
              <Skeleton className="hidden h-[25rem] rounded-3xl md:block" />
              <Skeleton className="hidden h-[25rem] rounded-3xl xl:block" />
            </div>
          </>
        ) : isError ? (
          <ErrorState error={error} onRetry={() => void refetch()} />
        ) : items.length === 0 ? (
          <EmptyState
            body={filtered ? t("events.emptyFiltered") : t("home.empty")}
            action={
              filtered ? (
                <Button
                  variant="secondary"
                  onClick={() => setParams(new URLSearchParams(), { replace: true })}
                >
                  {t("btn.clearFilter")}
                </Button>
              ) : undefined
            }
          />
        ) : (
          <>
            <p className="text-sm font-bold text-meta" aria-live="polite">
              {t("events.count", { n: items.length })}
            </p>
            <ul className="grid grid-cols-1 gap-6 md:grid-cols-2 xl:grid-cols-3">
              {items.map((event) => (
                <li key={event.id} className="grid">
                  <EventCard event={event} headingLevel="h2" />
                </li>
              ))}
            </ul>
          </>
        )}
      </div>
    </div>
  );
}
