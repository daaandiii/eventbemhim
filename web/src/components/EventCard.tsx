import {
  ArrowRightIcon,
  CheckCircleIcon,
  ClockIcon,
  FlagIcon,
  HourglassHighIcon,
  MapPinIcon,
  ProhibitIcon,
  UsersThreeIcon,
  WarningIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { Link } from "react-router";
import type { EventSummary, Journey } from "@/api/types";
import { ct } from "@/components/copy";
import { Perforation } from "@/components/Perforation";
import { DemoChip, JourneyBadge, StatusBadge } from "@/components/StatusBadge";
import { buttonVariants } from "@/components/ui/button";
import { t } from "@/copy/id";
import { dateBlock, formatDateLong, formatRupiah, formatTime, wibParts } from "@/lib/idfmt";
import { cn } from "@/lib/utils";

/** Event seed ditandai lewat org slug/judul berawalan "demo" atau flag is_demo dari API. */
export function isDemoEvent(event: Pick<EventSummary, "slug"> & { is_demo?: boolean }): boolean {
  return Boolean(event.is_demo) || event.slug.startsWith("demo-");
}

export type EventPhase = "upcoming" | "live" | "ended";

/** Fase waktu event: live bila now di antara mulai dan selesai. */
export function eventPhase(
  event: Pick<EventSummary, "starts_at" | "ends_at">,
  now: Date = new Date(),
): EventPhase {
  const n = now.getTime();
  const end = Date.parse(event.ends_at);
  if (Number.isFinite(end) && n >= end) return "ended";
  const start = Date.parse(event.starts_at);
  if (Number.isFinite(start) && n >= start) return "live";
  return "upcoming";
}

export type DateTileTone = "primary" | "spark" | "neutral" | "card";

const tileTone: Record<DateTileTone, { box: string; sub: string }> = {
  // teks redup ink-muted di teal 5,30:1
  primary: { box: "bg-primary text-primary-foreground", sub: "text-ink-muted" },
  // lime hanya sebagai latar; teks selalu ink
  spark: { box: "bg-spark text-spark-foreground", sub: "text-spark-foreground" },
  neutral: {
    box: "border-[1.5px] border-dashed border-neutral-border bg-neutral text-neutral-foreground",
    sub: "text-neutral-foreground",
  },
  card: { box: "bg-card text-primary-strong", sub: "text-muted-foreground" },
};

/**
 * Ubin tanggal arah B: hari, tanggal besar Bricolage 800, bulan + tahun. Dekoratif (aria-hidden);
 * tanggal lengkap wajib ditulis juga sebagai teks di dekatnya.
 * tone: primary (teal, bawaan), spark (Sedang berlangsung), neutral (selesai/batal), card (putih,
 * untuk di atas teal).
 */
export function DateTile({
  startsAt,
  tone = "primary",
  large = false,
  className,
}: {
  startsAt: string;
  tone?: DateTileTone;
  large?: boolean;
  className?: string;
}) {
  const block = dateBlock(startsAt);
  const weekday = formatDateLong(startsAt).split(",")[0];
  const year = wibParts(startsAt).year;
  const style = tileTone[tone];
  return (
    <div
      aria-hidden="true"
      className={cn(
        "flex w-[86px] shrink-0 flex-col items-center rounded-lg px-1.5 pt-2.5 pb-3 text-center",
        large && "md:w-[104px] md:px-2 md:pt-3 md:pb-3.5",
        style.box,
        className,
      )}
    >
      <span className={cn("text-[12.5px] leading-tight font-bold", style.sub)}>{weekday}</span>
      <span
        className={cn(
          "mt-0.5 font-display text-[40px] leading-none font-extrabold tracking-[-0.03em] tabular-nums",
          large && "md:text-5xl",
        )}
      >
        {block.day}
      </span>
      <span className={cn("mt-1 text-[12.5px] leading-tight font-bold", style.sub)}>
        {block.month} {year}
      </span>
    </div>
  );
}

/** Path poster relatif same-origin saja; URL luar atau protocol-relative diabaikan. */
function posterThumbSrc(poster: EventSummary["poster"]): string | null {
  const url = poster?.og_url || poster?.url;
  if (!url?.startsWith("/") || url.startsWith("//")) return null;
  return url;
}

/**
 * Thumbnail poster rasio tetap 16:9 (object-cover) agar grid kartu rata; dekoratif (alt kosong)
 * karena judul event sudah menjadi heading kartu. Memakai og_url (maks 1200 px) dan lazy.
 */
function PosterThumb({ poster, featured }: { poster: EventSummary["poster"]; featured: boolean }) {
  const src = posterThumbSrc(poster);
  if (!poster || !src) return null;
  return (
    <div
      className={cn(
        "-mx-5 -mt-5 mb-4 aspect-[16/9] overflow-hidden bg-muted",
        featured && "md:-mx-7 md:-mt-7 md:mb-5",
      )}
    >
      <img
        src={src}
        alt=""
        width={poster.width}
        height={poster.height}
        loading="lazy"
        decoding="async"
        className="block size-full object-cover"
      />
    </div>
  );
}

type EventCardProps = {
  event: EventSummary;
  journey?: Journey | null;
  featured?: boolean;
  /** Level heading judul; h2 bila kartu langsung di bawah h1 halaman (mis. /events). */
  headingLevel?: "h2" | "h3";
  /** Waktu acuan fase (bawaan sekarang); diisi di tes agar deterministik. */
  now?: Date;
};

function registrationState(event: EventSummary, now: Date): "open" | "not_open" | "closed" {
  const n = now.getTime();
  if (event.registration_opens_at && Date.parse(event.registration_opens_at) > n) return "not_open";
  if (event.registration_closes_at && Date.parse(event.registration_closes_at) <= n) {
    return "closed";
  }
  return "open";
}

/**
 * Kartu event arah B: ubin tanggal teal (lime saat Sedang berlangsung), chip status, judul,
 * meta, perforasi bertakik, harga, dan satu tautan CTA berbentuk tombol. Tautan CTA
 * direntangkan menutup kartu (stretched link) sehingga kartu hanya punya satu titik fokus;
 * aria-label menyebut nama event ("Daftar {judul}").
 */
export function EventCard({
  event,
  journey,
  featured = false,
  headingLevel = "h3",
  now = new Date(),
}: EventCardProps) {
  const Heading = headingLevel;
  const phase = eventPhase(event, now);
  const cancelled = event.status === "cancelled";
  const ended = !cancelled && (event.status === "closed" || phase === "ended");
  const live = !cancelled && !ended && phase === "live";
  const seats = event.seats_available;
  const fewSeats = seats > 0 && seats <= 10;
  const registration = registrationState(event, now);
  const canRegister = !journey && !cancelled && !ended && seats > 0 && registration === "open";
  const tone: DateTileTone = cancelled || ended ? "neutral" : live ? "spark" : "primary";

  const chips = (
    <div className="flex flex-wrap gap-2">
      {live ? <StatusBadge tone="live" label={ct("card.live")} size="sm" /> : null}
      {cancelled ? (
        <StatusBadge tone="neutral" icon={XCircleIcon} label={t("cta.eventCancelled")} size="sm" />
      ) : ended ? (
        <StatusBadge tone="neutral" icon={CheckCircleIcon} label={ct("card.ended")} size="sm" />
      ) : journey ? (
        <JourneyBadge journey={journey} size="sm" />
      ) : registration === "not_open" ? (
        <StatusBadge tone="info" icon={HourglassHighIcon} label={t("cta.notOpen")} size="sm" />
      ) : registration === "closed" ? (
        <StatusBadge tone="neutral" icon={ProhibitIcon} label={t("cta.closed")} size="sm" />
      ) : seats <= 0 ? (
        <StatusBadge tone="neutral" icon={ProhibitIcon} label={t("cta.full")} size="sm" />
      ) : (
        <StatusBadge
          tone={fewSeats ? "warning" : "info"}
          icon={fewSeats ? WarningIcon : UsersThreeIcon}
          label={t("event.seatsLeft", { n: seats })}
          size="sm"
        />
      )}
    </div>
  );

  const price = (
    <div className="min-w-0">
      <p className="text-xs font-semibold text-muted-foreground">{ct("card.price")}</p>
      <p
        className={cn(
          "font-display leading-tight font-extrabold tracking-[-0.02em] tabular-nums",
          featured ? "text-[28px] md:text-[32px]" : "text-[26px]",
        )}
      >
        {event.is_free ? t("event.free") : formatRupiah(event.price_idr)}
      </p>
    </div>
  );

  const cta = (
    <Link
      to={`/events/${event.slug}`}
      aria-label={
        canRegister
          ? ct("card.registerLabel", { judul: event.title })
          : ct("card.viewLabel", { judul: event.title })
      }
      className={cn(
        buttonVariants({ variant: canRegister ? "primary" : "secondary" }),
        "shrink-0 after:absolute after:inset-0 after:rounded-3xl",
      )}
    >
      {canRegister ? ct("card.register") : ct("card.view")}
      <ArrowRightIcon aria-hidden="true" weight="bold" />
    </Link>
  );

  return (
    <article
      className={cn(
        "group relative flex overflow-hidden rounded-3xl bg-card text-card-foreground shadow-card transition-shadow duration-200 hover:shadow-raised",
        featured ? "flex-col md:flex-row" : "flex-col",
      )}
    >
      <div className={cn("flex flex-1 flex-col p-5", featured && "md:p-7")}>
        <PosterThumb poster={event.poster} featured={featured} />
        <div className="flex items-start justify-between gap-3">
          <DateTile startsAt={event.starts_at} tone={tone} large={featured} />
          {isDemoEvent(event) ? <DemoChip /> : null}
        </div>
        <div className="mt-3.5">{chips}</div>
        <Heading
          className={cn(
            "mt-3 line-clamp-2 font-display font-bold tracking-[-0.015em] text-foreground group-hover:underline group-hover:decoration-2 group-hover:underline-offset-4",
            featured
              ? "text-2xl leading-[30px] md:text-[34px] md:leading-[38px]"
              : "text-[22px] leading-7",
          )}
        >
          {event.title}
        </Heading>
        <ul className="mt-3 flex flex-col gap-1.5 text-sm leading-5 text-meta">
          <li className="flex items-center gap-2.5">
            <FlagIcon
              aria-hidden="true"
              weight="bold"
              className="size-[18px] shrink-0 text-primary"
            />
            <span className="min-w-0 truncate">{event.org.name}</span>
          </li>
          <li className="flex items-center gap-2.5">
            <ClockIcon
              aria-hidden="true"
              weight="bold"
              className="size-[18px] shrink-0 text-primary"
            />
            <span className="min-w-0 truncate">
              <span className="sr-only">{formatDateLong(event.starts_at)}, </span>
              {formatTime(event.starts_at)}
            </span>
          </li>
          {event.venue ? (
            <li className="flex items-center gap-2.5">
              <MapPinIcon
                aria-hidden="true"
                weight="bold"
                className="size-[18px] shrink-0 text-primary"
              />
              <span className="min-w-0 truncate">{event.venue}</span>
            </li>
          ) : null}
        </ul>
      </div>
      {featured ? (
        <>
          <Perforation className="md:hidden" />
          <Perforation orientation="vertical" className="hidden md:block" />
        </>
      ) : (
        <Perforation />
      )}
      <div
        className={cn(
          // flex-wrap: di kartu sempit (320 px, grid 3 kolom) tombol turun ke baris baru alih-alih
          // menimpa harga.
          "flex flex-wrap items-center justify-between gap-3 px-5 pt-3 pb-5",
          featured && "md:w-64 md:flex-col md:items-start md:justify-center md:gap-5 md:p-7",
        )}
      >
        {price}
        {cta}
      </div>
    </article>
  );
}
