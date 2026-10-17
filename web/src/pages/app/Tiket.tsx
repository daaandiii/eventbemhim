import { CheckIcon, TicketIcon } from "@phosphor-icons/react";
import { Link, useSearchParams } from "react-router";
import { useEvent, useRegistrations, useTicketQr } from "@/api/queries";
import type { Registration } from "@/api/types";
import { useAuth } from "@/auth/store";
import { EmptyState, ErrorState, LoadingBlock, Skeleton } from "@/components/States";
import { journeyIcons } from "@/components/StatusBadge";
import { TicketCard } from "@/components/TicketCard";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { journeyView } from "@/features/journey/journey";
import { formatClock } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { AppPage } from "@/pages/app/AppPage";
import { at } from "@/pages/app/copy";
import { JourneyCard } from "@/pages/app/JourneyCard";

/** Tiket yang masih bisa dipakai tampil lebih dulu. */
const TICKET_ORDER: string[] = [
  "ticket_issued",
  "ticket_pending",
  "checked_in",
  "certificate_issued",
];
const WITH_TICKET = new Set(TICKET_ORDER);

/**
 * Tiket: kartu tiket QR sebagai objek utama layar (MASTER §10). Arah B mengikuti mockup HP:
 * kartu tiket naik jauh ke pita teal (overlap lg), kartu "Perjalanan Anda" di bawahnya,
 * kolom selebar tiket (24rem) di semua ukuran layar.
 */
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
    <AppPage title={t("ticket.title")} overlap="lg" className="gap-8">
      {isPending ? (
        <LoadingBlock rows={2} className="mx-auto w-full max-w-[24rem]" />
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
        <ul className="flex flex-col gap-12">
          {regs.map((reg) => (
            <li key={reg.id}>
              <TicketForRegistration reg={reg} />
            </li>
          ))}
        </ul>
      )}
      {focus && regs.length > 0 ? (
        <Button asChild variant="secondary" className="self-center">
          <Link to="/app/tiket">{at("ticket.seeAll")}</Link>
        </Button>
      ) : null}
    </AppPage>
  );
}

/** Pengganti QR selama kode dimuat: kotak seukuran QR agar kartu tidak melompat. */
function QrPlaceholder() {
  return (
    <div className="p-3">
      <p role="status" className="sr-only">
        {t("loading.generic")}
      </p>
      <Skeleton className="aspect-square w-[min(264px,72vw)] min-w-[240px] rounded-md" />
    </div>
  );
}

function TicketForRegistration({ reg }: { reg: Registration }) {
  const { user } = useAuth();
  const issued = reg.journey.code === "ticket_issued";
  const attended = reg.journey.code === "checked_in" || reg.journey.code === "certificate_issued";
  const qr = useTicketQr(reg.ticket?.id, issued);
  // Lokasi tidak ada di EventRef; diambil dari detail event publik (di-cache react-query) hanya
  // untuk tiket yang masih bisa dipakai, agar kartu dan gambar simpanan memuat lokasi.
  const slug = reg.event.slug;
  const detail = useEvent(slug, { enabled: issued && Boolean(slug), quiet: true });
  const view = journeyView(reg.journey, { registration: reg, eventStartsAt: reg.event.starts_at });
  const StatusIcon = journeyIcons[view.icon];
  const statusSlot = attended ? (
    <p className="flex w-full items-center gap-3 rounded-2xl bg-accent p-4 text-base leading-6 font-bold text-accent-foreground">
      <span
        aria-hidden="true"
        className="inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-primary text-primary-foreground"
      >
        <CheckIcon weight="bold" className="size-5" />
      </span>
      {reg.ticket?.used_at
        ? t("ticket.used", { jam: formatClock(reg.ticket.used_at) })
        : view.title}
    </p>
  ) : issued && qr.isError ? (
    <ErrorState className="w-full" error={qr.error} onRetry={() => void qr.refetch()} />
  ) : issued && qr.isPending ? (
    <QrPlaceholder />
  ) : (
    <div className="flex flex-col items-center gap-2 py-2 text-center">
      <span
        aria-hidden="true"
        className="inline-flex size-12 items-center justify-center rounded-lg bg-muted text-primary"
      >
        <StatusIcon weight="bold" className="size-6" />
      </span>
      <p className="font-display text-lg leading-6 font-bold">{view.title}</p>
      <p className="max-w-[32ch] text-sm text-muted-foreground">{view.help}</p>
    </div>
  );
  return (
    <div className="mx-auto flex w-full max-w-[24rem] flex-col gap-3">
      <TicketCard
        eventTitle={reg.event.title}
        startsAt={reg.event.starts_at}
        venue={detail.data?.venue}
        holderName={reg.certificate_name ?? user?.full_name ?? ""}
        journey={reg.journey}
        code={qr.data?.code}
        shortCode={qr.data?.short_code}
        orgName={reg.event.org_name}
        statusSlot={statusSlot}
        saveSlug={reg.event.slug}
      />
      <JourneyCard
        reg={reg}
        headingLevel="h3"
        srContext={reg.event.title}
        className="px-3.5 py-4 min-[400px]:px-4 md:p-5"
      />
    </div>
  );
}
