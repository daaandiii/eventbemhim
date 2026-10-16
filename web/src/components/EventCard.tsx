import { CalendarBlankIcon, MapPinIcon, UsersThreeIcon } from "@phosphor-icons/react";
import { Link } from "react-router";
import type { EventSummary, Journey } from "@/api/types";
import { DemoChip, JourneyBadge, StatusBadge } from "@/components/StatusBadge";
import { t } from "@/copy/id";
import { dateBlock, formatDateTime, formatRupiah } from "@/lib/idfmt";
import { cn } from "@/lib/utils";

/** Event seed ditandai lewat org slug/judul berawalan "demo" atau flag is_demo dari API. */
export function isDemoEvent(event: Pick<EventSummary, "slug"> & { is_demo?: boolean }): boolean {
  return Boolean(event.is_demo) || event.slug.startsWith("demo-");
}

/** Sampul tipografis (MASTER §1, §9.3): judul Bricolage 800 di atas accent + blok tanggal. */
export function TypographicCover({
  title,
  startsAt,
  className,
  large = false,
}: {
  title: string;
  startsAt: string;
  className?: string;
  large?: boolean;
}) {
  const block = dateBlock(startsAt);
  return (
    <div
      aria-hidden="true"
      className={cn(
        "relative flex aspect-[3/2] w-full flex-col justify-end overflow-hidden bg-accent p-4 md:p-6",
        className,
      )}
    >
      <div className="absolute top-4 left-4 flex flex-col items-start rounded-md bg-card px-3 py-2 leading-none md:top-6 md:left-6">
        <span className="font-display text-[32px] leading-8 font-extrabold text-primary-strong tabular-nums">
          {block.day}
        </span>
        <span className="text-sm font-bold text-primary-strong">{block.month}</span>
      </div>
      <p
        className={cn(
          "line-clamp-3 font-display font-extrabold tracking-[-0.015em] text-primary-strong",
          large ? "text-3xl leading-9 md:text-5xl md:leading-[52px]" : "text-2xl leading-8",
        )}
      >
        {title}
      </p>
    </div>
  );
}

type EventCardProps = {
  event: EventSummary;
  journey?: Journey | null;
  featured?: boolean;
  headingLevel?: "h2" | "h3";
};

/**
 * Kartu event (MASTER §9.3): seluruh kartu satu tautan (stretched link), tanpa elemen
 * interaktif bersarang.
 */
export function EventCard({
  event,
  journey,
  featured = false,
  headingLevel = "h3",
}: EventCardProps) {
  const Heading = headingLevel;
  const fewSeats = event.seats_available > 0 && event.seats_available <= 10;
  return (
    <article
      className={cn(
        "group relative flex overflow-hidden rounded-lg border border-border bg-card transition-colors hover:border-input focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-ring",
        featured ? "flex-col md:flex-row" : "flex-col",
      )}
    >
      <div className={cn("relative", featured && "md:w-1/2")}>
        <TypographicCover title={event.title} startsAt={event.starts_at} large={featured} />
        {isDemoEvent(event) ? <DemoChip className="absolute top-3 right-3" /> : null}
      </div>
      <div className={cn("flex flex-1 flex-col gap-3 p-4 md:p-6", featured && "md:justify-center")}>
        <Heading
          className={cn(
            "line-clamp-2 font-display font-bold group-hover:underline group-hover:underline-offset-4",
            featured
              ? "text-2xl leading-[30px] md:text-[28px] md:leading-[34px]"
              : "text-xl leading-[26px] md:text-[22px] md:leading-7",
          )}
        >
          <Link to={`/events/${event.slug}`} className="outline-none after:absolute after:inset-0">
            {event.title}
          </Link>
        </Heading>
        <ul className="flex flex-col gap-1.5 text-sm text-muted-foreground">
          <li className="flex items-center gap-2">
            <CalendarBlankIcon aria-hidden="true" className="size-5 shrink-0" />
            <span className="truncate">{formatDateTime(event.starts_at)}</span>
          </li>
          {event.venue ? (
            <li className="flex items-center gap-2">
              <MapPinIcon aria-hidden="true" className="size-5 shrink-0" />
              <span className="truncate">{event.venue}</span>
            </li>
          ) : null}
          <li className="flex items-center gap-2">
            <UsersThreeIcon aria-hidden="true" className="size-5 shrink-0" />
            <span className="truncate">{event.org.name}</span>
          </li>
        </ul>
        <div className="mt-auto flex items-center justify-between gap-3 pt-1">
          <span className="text-base font-bold tabular-nums">
            {event.is_free ? t("event.free") : formatRupiah(event.price_idr)}
          </span>
          {journey ? (
            <JourneyBadge journey={journey} size="sm" />
          ) : event.seats_available <= 0 ? (
            <StatusBadge tone="neutral" label={t("cta.full")} size="sm" />
          ) : (
            <span
              className={cn(
                "text-sm tabular-nums",
                fewSeats ? "font-bold text-warning" : "text-muted-foreground",
              )}
            >
              {t("event.seatsLeft", { n: event.seats_available })}
            </span>
          )}
        </div>
      </div>
    </article>
  );
}
