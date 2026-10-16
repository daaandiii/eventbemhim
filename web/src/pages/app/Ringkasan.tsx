import { CalendarBlankIcon, CaretRightIcon } from "@phosphor-icons/react";
import { Link } from "react-router";
import { useRegistrations } from "@/api/queries";
import type { Registration } from "@/api/types";
import { JourneyStatusCard, JourneyStepper } from "@/components/JourneyStepper";
import { PageHeading } from "@/components/PageHeading";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { JourneyBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { journeyView, nextStepPriority } from "@/features/journey/journey";
import { formatDateTime, formatTime } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";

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

  return (
    <div className="flex flex-col gap-8">
      <PageHeading>{t("app.title")}</PageHeading>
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
          <section aria-labelledby="semua" className="flex flex-col gap-3">
            <h2 id="semua" className="font-display text-2xl font-bold">
              {t("app.list")}
            </h2>
            <ul className="flex flex-col gap-3">
              {regs.map((reg) => {
                const view = journeyView(reg.journey, {
                  registration: reg,
                  eventStartsAt: reg.event.starts_at,
                });
                return (
                  <li key={reg.id}>
                    <Link
                      to={`/app/pendaftaran/${reg.id}`}
                      className="flex items-center gap-3 rounded-lg border border-border bg-card p-4 transition-colors hover:border-input"
                    >
                      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
                        <p className="font-bold">{reg.event.title}</p>
                        <p className="text-sm text-muted-foreground">
                          {formatDateTime(reg.event.starts_at)}
                        </p>
                        <JourneyBadge journey={reg.journey} size="sm" />
                        <p className="text-sm text-muted-foreground">{view.help}</p>
                      </div>
                      <CaretRightIcon
                        aria-hidden="true"
                        className="size-5 shrink-0 text-muted-foreground"
                      />
                    </Link>
                  </li>
                );
              })}
            </ul>
          </section>
        </>
      )}
    </div>
  );
}

function NextStep({ reg }: { reg: Registration }) {
  const view = journeyView(reg.journey, { registration: reg, eventStartsAt: reg.event.starts_at });
  const deadline = reg.journey.next_action.deadline_at;
  return (
    <section aria-labelledby="langkah" className="flex flex-col gap-4">
      <h2 id="langkah" className="font-display text-2xl font-bold">
        {t("app.next")}
      </h2>
      <p className="text-base font-bold">{reg.event.title}</p>
      <JourneyStepper journey={reg.journey} isFree={reg.amount_idr === 0} />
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
