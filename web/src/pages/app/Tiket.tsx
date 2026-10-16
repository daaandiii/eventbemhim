import { CheckCircleIcon, TicketIcon } from "@phosphor-icons/react";
import { Link, useSearchParams } from "react-router";
import { useRegistrations, useTicketQr } from "@/api/queries";
import type { Registration } from "@/api/types";
import { useAuth } from "@/auth/store";
import { PageHeading } from "@/components/PageHeading";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { TicketCard } from "@/components/TicketCard";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { journeyView } from "@/features/journey/journey";
import { formatClock } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";

/** Tiket yang masih bisa dipakai tampil lebih dulu. */
const TICKET_ORDER: string[] = [
  "ticket_issued",
  "ticket_pending",
  "checked_in",
  "certificate_issued",
];
const WITH_TICKET = new Set(TICKET_ORDER);

/** Tiket: kartu tiket QR sebagai objek utama layar (MASTER §10). */
export default function Tiket() {
  usePageTitle(t("ticket.title"));
  const [params] = useSearchParams();
  const focus = params.get("pendaftaran");
  const { data, isPending, isError, error, refetch } = useRegistrations();
  const regs = (data?.items ?? [])
    .filter((r) => WITH_TICKET.has(r.journey.code))
    .filter((r) => !focus || r.id === focus)
    .sort(
      (a, b) =>
        TICKET_ORDER.indexOf(a.journey.code) - TICKET_ORDER.indexOf(b.journey.code) ||
        a.event.starts_at.localeCompare(b.event.starts_at),
    );

  return (
    <div className="flex flex-col gap-6">
      <PageHeading>{t("ticket.title")}</PageHeading>
      {isPending ? (
        <LoadingBlock rows={2} />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : regs.length === 0 ? (
        <EmptyState
          icon={TicketIcon}
          body={t("ticket.empty")}
          action={
            <Button asChild variant="outline">
              <Link to="/app">{t("nav.app.registrations")}</Link>
            </Button>
          }
        />
      ) : (
        <ul className="flex flex-col gap-8">
          {regs.map((reg) => (
            <li key={reg.id}>
              <TicketForRegistration reg={reg} />
            </li>
          ))}
        </ul>
      )}
      {focus && regs.length > 0 ? (
        <Link
          to="/app/tiket"
          className="inline-flex min-h-11 items-center font-bold text-primary underline underline-offset-[3px]"
        >
          {t("btn.seeAll")}
        </Link>
      ) : null}
    </div>
  );
}

function TicketForRegistration({ reg }: { reg: Registration }) {
  const { user } = useAuth();
  const issued = reg.journey.code === "ticket_issued";
  const qr = useTicketQr(reg.ticket?.id, issued);
  const view = journeyView(reg.journey, { registration: reg, eventStartsAt: reg.event.starts_at });
  const statusSlot =
    reg.journey.code === "checked_in" || reg.journey.code === "certificate_issued" ? (
      <p className="flex items-center gap-2 text-base font-bold text-success">
        <CheckCircleIcon aria-hidden="true" weight="bold" className="size-6" />
        {reg.ticket?.used_at
          ? t("ticket.used", { jam: formatClock(reg.ticket.used_at) })
          : view.title}
      </p>
    ) : issued && qr.isError ? (
      <ErrorState error={qr.error} onRetry={() => void qr.refetch()} />
    ) : issued && qr.isPending ? (
      <LoadingBlock rows={1} className="w-full" />
    ) : (
      <div className="text-center">
        <p className="font-bold">{view.title}</p>
        <p className="text-sm text-muted-foreground">{view.help}</p>
      </div>
    );
  return (
    <TicketCard
      eventTitle={reg.event.title}
      startsAt={reg.event.starts_at}
      holderName={reg.certificate_name ?? user?.full_name ?? ""}
      journey={reg.journey}
      code={qr.data?.code}
      shortCode={qr.data?.short_code}
      statusSlot={statusSlot}
    />
  );
}
