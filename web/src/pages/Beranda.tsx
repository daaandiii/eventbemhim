import { CalendarBlankIcon } from "@phosphor-icons/react";
import { Link } from "react-router";
import { useEvents } from "@/api/queries";
import { EventCard } from "@/components/EventCard";
import { PageHeading } from "@/components/PageHeading";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { t } from "@/copy/id";
import { usePageTitle } from "@/lib/usePageTitle";

/** Beranda (MASTER §10): bukan hero SaaS. Judul, event terdekat, event berikutnya, cara ikut. */
export default function Beranda() {
  usePageTitle();
  const { data, isPending, isError, error, refetch } = useEvents();
  const now = Date.now();
  const upcoming = (data?.items ?? [])
    .filter((e) => e.status === "published" && new Date(e.ends_at).getTime() > now)
    .sort((a, b) => a.starts_at.localeCompare(b.starts_at));
  const [nearest, ...rest] = upcoming;

  return (
    <div className="mx-auto flex w-full max-w-[72rem] flex-col gap-12 px-4 py-12 sm:px-6 md:gap-20 md:py-16 lg:px-8">
      <section className="flex max-w-[40rem] flex-col gap-4">
        <PageHeading display>{t("home.title")}</PageHeading>
        <p className="text-lg text-muted-foreground">{t("home.lead")}</p>
        <Link
          to="/events"
          className="inline-flex min-h-11 w-fit items-center font-bold text-primary underline underline-offset-[3px] hover:decoration-2"
        >
          {t("btn.seeAll")}
        </Link>
      </section>

      {isPending ? (
        <LoadingBlock rows={2} />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : !nearest ? (
        <EmptyState icon={CalendarBlankIcon} body={t("home.empty")} />
      ) : (
        <>
          <section aria-labelledby="terdekat" className="flex flex-col gap-4">
            <h2 id="terdekat" className="font-display text-2xl font-bold md:text-[28px]">
              {t("home.nearest")}
            </h2>
            <EventCard event={nearest} featured />
          </section>
          {rest.length > 0 ? (
            <section aria-labelledby="berikutnya" className="flex flex-col gap-4">
              <h2 id="berikutnya" className="font-display text-2xl font-bold md:text-[28px]">
                {t("home.upcoming")}
              </h2>
              <ul className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
                {rest.slice(0, 6).map((event) => (
                  <li key={event.id} className="flex">
                    <EventCard event={event} />
                  </li>
                ))}
              </ul>
            </section>
          ) : null}
        </>
      )}

      <section aria-labelledby="cara-ikut" className="flex max-w-[40rem] flex-col gap-4">
        <h2 id="cara-ikut" className="font-display text-2xl font-bold md:text-[28px]">
          {t("home.how.title")}
        </h2>
        <ol className="flex flex-col gap-3">
          {(["home.how.1", "home.how.2", "home.how.3", "home.how.4"] as const).map((key, i) => (
            <li key={key} className="flex gap-4">
              <span className="font-display text-2xl leading-7 font-extrabold text-primary-strong tabular-nums">
                {i + 1}.
              </span>
              <span className="pt-0.5 text-base">{t(key)}</span>
            </li>
          ))}
        </ol>
      </section>
    </div>
  );
}
