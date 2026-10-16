import { MagnifyingGlassIcon } from "@phosphor-icons/react";
import { useDeferredValue, useMemo } from "react";
import { useSearchParams } from "react-router";
import { useEvents } from "@/api/queries";
import { EventCard } from "@/components/EventCard";
import { PageHeading } from "@/components/PageHeading";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { t } from "@/copy/id";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";

type PriceFilter = "all" | "free" | "paid";

/** /events: cari + filter (Semua, Gratis, Berbayar, Penyelenggara), daftar kartu event. */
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

  const chip = (value: PriceFilter, label: string) => (
    <button
      type="button"
      aria-pressed={price === value}
      onClick={() => update("harga", value === "all" ? "" : value)}
      className={cn(
        "inline-flex min-h-11 items-center rounded-md border px-4 text-sm font-bold transition-colors",
        price === value
          ? "border-primary bg-accent text-accent-foreground"
          : "border-input bg-card text-foreground hover:bg-muted",
      )}
    >
      {label}
    </button>
  );

  return (
    <div className="mx-auto flex w-full max-w-[72rem] flex-col gap-6 px-4 py-10 sm:px-6 lg:px-8">
      <PageHeading>{t("events.title")}</PageHeading>
      <search className="flex flex-col gap-4 md:flex-row md:items-end">
        <div className="flex flex-1 flex-col gap-1.5">
          <label htmlFor="cari-event" className="text-sm font-bold">
            {t("events.search")}
          </label>
          <div className="relative">
            <MagnifyingGlassIcon
              aria-hidden="true"
              className="pointer-events-none absolute top-1/2 left-3 size-5 -translate-y-1/2 text-muted-foreground"
            />
            <Input
              id="cari-event"
              type="search"
              value={q}
              onChange={(e) => update("q", e.target.value)}
              placeholder={t("events.searchPlaceholder")}
              className="pl-10"
            />
          </div>
        </div>
        <div className="flex flex-col gap-1.5">
          <label htmlFor="filter-org" className="text-sm font-bold">
            {t("events.filter.org")}
          </label>
          <select
            id="filter-org"
            value={org}
            onChange={(e) => update("org", e.target.value)}
            className="h-11 rounded-md border border-input bg-card px-3 text-base focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            <option value="">{t("events.filter.orgAll")}</option>
            {orgs.map(([slug, name]) => (
              <option key={slug} value={slug}>
                {name}
              </option>
            ))}
          </select>
        </div>
      </search>
      <fieldset className="flex flex-wrap gap-2">
        <legend className="sr-only">{t("events.filter.label")}</legend>
        {chip("all", t("events.filter.all"))}
        {chip("free", t("events.filter.free"))}
        {chip("paid", t("events.filter.paid"))}
      </fieldset>

      {isPending ? (
        <LoadingBlock rows={3} />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : items.length === 0 ? (
        <EmptyState
          body={filtered ? t("events.emptyFiltered") : t("home.empty")}
          action={
            filtered ? (
              <Button
                variant="outline"
                onClick={() => setParams(new URLSearchParams(), { replace: true })}
              >
                {t("btn.clearFilter")}
              </Button>
            ) : undefined
          }
        />
      ) : (
        <>
          <p className="text-sm text-muted-foreground" aria-live="polite">
            {t("events.count", { n: items.length })}
          </p>
          <ul className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
            {items.map((event) => (
              <li key={event.id} className="flex">
                <EventCard event={event} />
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  );
}
