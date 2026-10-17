import { CalendarBlankIcon, CaretRightIcon, FlagIcon } from "@phosphor-icons/react";
import { Link } from "react-router";
import { useRegistrations } from "@/api/queries";
import type { Registration } from "@/api/types";
import { DateTile, type DateTileTone, eventPhase } from "@/components/EventCard";
import { JourneyStatusCard } from "@/components/JourneyStepper";
import { Perforation } from "@/components/Perforation";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { JourneyBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { journeyView, nextStepPriority } from "@/features/journey/journey";
import { formatDateTime, formatTime } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { AppPage } from "@/pages/app/AppPage";
import { JourneyPanel } from "@/pages/app/JourneyCard";

/** Tautan CTA next_action untuk satu pendaftaran. */
export function ctaHref(reg: Registration, kind: string): string {
  switch (kind) {
    case "show_ticket":
      return `/app/tiket?pendaftaran=${reg.id}`;
    case "download_certificate":
      return "/app/sertifikat";
    case "register_again":
      return `/events/${reg.event.slug}`;
    case "see_events":
      return "/events";
    default:
      return `/app/pendaftaran/${reg.id}`;
  }
}

/** /app: kartu "Langkah berikutnya" untuk pendaftaran paling mendesak, lalu daftar. */
export default function Ringkasan() {
  usePageTitle(t("app.title"));
  const { data, isPending, isError, error, refetch } = useRegistrations();
  const regs = data?.items ?? [];
  const urgent = [...regs]
    .filter((r) => nextStepPriority(r.journey.code) < 99)
    .sort((a, b) => nextStepPriority(a.journey.code) - nextStepPriority(b.journey.code))[0];
  // Tanpa kartu "Langkah berikutnya", bagian pertama dibuka judul polos: jangan naik ke pita.
  const listFirst = !isPending && !isError && regs.length > 0 && !urgent;

  return (
    <AppPage title={t("app.title")} overlap={listFirst ? "none" : "md"} className="gap-10">
      {isPending ? (
        <LoadingBlock rows={3} />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : regs.length === 0 ? (
        <EmptyState
          icon={CalendarBlankIcon}
          body={t("app.empty")}
          action={
            <Button asChild>
              <Link to="/events">{t("app.emptyCta")}</Link>
            </Button>
          }
        />
      ) : (
        <>
          {urgent ? <NextStep reg={urgent} /> : null}
          <section aria-labelledby="semua" className="flex flex-col gap-4">
            <h2
              id="semua"
              className="font-display text-2xl leading-8 font-extrabold tracking-[-0.02em]"
            >
              {t("app.list")}
            </h2>
            <ul className="flex flex-col gap-3">
              {regs.map((reg) => (
                <li key={reg.id}>
                  <RegistrationStub reg={reg} />
                </li>
              ))}
            </ul>
          </section>
        </>
      )}
    </AppPage>
  );
}

/**
 * Kartu "Langkah berikutnya": naik menimpa pita teal (elevasi raised karena satu-satunya
 * kartu yang melayang di atas pita), judul event, perforasi bertakik, lalu perjalanan.
 * Kartu status + CTA lime tepat di bawahnya.
 */
function NextStep({ reg }: { reg: Registration }) {
  const view = journeyView(reg.journey, { registration: reg, eventStartsAt: reg.event.starts_at });
  const deadline = reg.journey.next_action.deadline_at;
  return (
    <section aria-labelledby="langkah" className="flex flex-col gap-3">
      <div className="surface-default overflow-hidden rounded-3xl bg-card text-card-foreground shadow-raised">
        <div className="flex flex-col gap-2 px-5 pt-5 pb-3 md:px-6 md:pt-6">
          <h2
            id="langkah"
            className="font-sans text-sm leading-5 font-bold tracking-normal text-primary"
          >
            {t("app.next")}
          </h2>
          <p className="font-display text-[22px] leading-7 font-extrabold tracking-[-0.015em] break-words md:text-2xl md:leading-8">
            {reg.event.title}
          </p>
          <ul className="flex flex-wrap gap-x-5 gap-y-1 text-sm leading-5 font-semibold text-meta">
            <li className="flex items-center gap-2">
              <CalendarBlankIcon
                aria-hidden="true"
                weight="bold"
                className="size-[18px] shrink-0 text-primary"
              />
              {formatDateTime(reg.event.starts_at)}
            </li>
            {reg.event.org_name ? (
              <li className="flex min-w-0 items-center gap-2">
                <FlagIcon
                  aria-hidden="true"
                  weight="bold"
                  className="size-[18px] shrink-0 text-primary"
                />
                <span className="min-w-0 break-words">{reg.event.org_name}</span>
              </li>
            ) : null}
          </ul>
        </div>
        <Perforation />
        <JourneyPanel reg={reg} className="px-5 pt-2 pb-5 md:px-6 md:pb-6" />
      </div>
      <JourneyStatusCard
        view={view}
        deadline={
          deadline && reg.journey.code === "awaiting_payment"
            ? t("cta.continuePayment.help", { jam: formatTime(deadline).replace(" WIB", "") })
            : undefined
        }
        action={
          view.cta ? (
            <Button asChild block="mobile">
              <Link to={ctaHref(reg, view.cta.kind)}>{view.cta.label}</Link>
            </Button>
          ) : undefined
        }
      />
    </section>
  );
}

const STOPPED = new Set<string>(["expired", "cancelled", "refunded", "absent"]);

/** Ubin tanggal: lime saat event berlangsung, abu putus bila selesai/berhenti, teal selainnya. */
function stubTone(reg: Registration): DateTileTone {
  if (STOPPED.has(reg.journey.code)) return "neutral";
  const phase = eventPhase(reg.event);
  if (phase === "ended") return "neutral";
  return phase === "live" ? "spark" : "primary";
}

/**
 * Satu pendaftaran sebagai potongan tiket: ubin tanggal, perforasi tegak bertakik, isi.
 * Seluruh kartu satu tautan (satu titik fokus); tanggal lengkap tetap tertulis sebagai teks
 * karena ubin tanggal dekoratif.
 */
function RegistrationStub({ reg }: { reg: Registration }) {
  const view = journeyView(reg.journey, { registration: reg, eventStartsAt: reg.event.starts_at });
  return (
    <Link
      to={`/app/pendaftaran/${reg.id}`}
      className="group relative flex overflow-hidden rounded-3xl bg-card text-card-foreground shadow-card transition-shadow duration-200 hover:shadow-raised"
    >
      <div className="flex shrink-0 items-start p-3.5 sm:p-4">
        <DateTile
          startsAt={reg.event.starts_at}
          tone={stubTone(reg)}
          className="max-[379px]:w-[76px]"
        />
      </div>
      <Perforation orientation="vertical" />
      <div className="flex min-w-0 flex-1 flex-col items-start gap-1.5 py-4 pr-4 pl-4 sm:pl-5">
        <p className="font-display text-lg leading-6 font-bold tracking-[-0.01em] break-words group-hover:underline group-hover:decoration-2 group-hover:underline-offset-4">
          {reg.event.title}
        </p>
        <p className="text-sm leading-5 text-meta">{formatDateTime(reg.event.starts_at)}</p>
        <JourneyBadge journey={reg.journey} size="sm" />
        <p className="text-sm leading-5 text-muted-foreground">{view.help}</p>
      </div>
      <CaretRightIcon
        aria-hidden="true"
        weight="bold"
        className="mr-4 hidden size-5 shrink-0 self-center text-primary sm:block"
      />
    </Link>
  );
}
