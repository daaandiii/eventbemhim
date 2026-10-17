import { ArrowLeftIcon, CalendarIcon, MapPinIcon } from "@phosphor-icons/react";
import { Link, NavLink, Outlet, useOutletContext, useParams } from "react-router";
import { PageHeading } from "@/components/PageHeading";
import { Perforation } from "@/components/Perforation";
import { ErrorState, LoadingBlock } from "@/components/States";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import { useOrgEvent } from "@/features/panel/api";
import { EventStatusBadge } from "@/features/panel/components";
import type { OrgEvent } from "@/features/panel/types";
import { segmentClass, segmentTrackClass, textLinkClass } from "@/features/panel/ui";
import { dateBlock, formatDateTime } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { panelPath, useOrgId } from "@/pages/panel/guard";

export type EventOutlet = { event: OrgEvent; orgId: string };

export function useEventOutlet(): EventOutlet {
  return useOutletContext<EventOutlet>();
}

/**
 * Kepala event bermotif tiket: judul, status, jadwal, tempat di kiri; sobekan tanggal di kanan
 * dipisah perforasi bertakik (dekoratif, tanggal lengkap tetap tertulis di kiri).
 */
function EventHeader({ event }: { event: OrgEvent }) {
  const date = dateBlock(event.starts_at);
  return (
    <div className="flex overflow-hidden rounded-3xl bg-card shadow-card">
      <div className="flex min-w-0 flex-1 flex-col items-start gap-3 p-5 md:p-7">
        <EventStatusBadge status={event.status} />
        <PageHeading className="md:text-[36px] md:leading-[42px]">{event.title}</PageHeading>
        <div className="flex flex-wrap gap-x-5 gap-y-1.5 text-base font-semibold text-meta">
          <span className="inline-flex items-center gap-2">
            <CalendarIcon aria-hidden="true" weight="bold" className="size-5 shrink-0" />
            {formatDateTime(event.starts_at)}
          </span>
          {event.venue ? (
            <span className="inline-flex items-center gap-2">
              <MapPinIcon aria-hidden="true" weight="bold" className="size-5 shrink-0" />
              {event.venue}
            </span>
          ) : null}
        </div>
      </div>
      <Perforation orientation="vertical" className="hidden sm:block" />
      <div
        aria-hidden="true"
        className="hidden w-32 shrink-0 flex-col items-center justify-center gap-1 sm:flex md:w-36"
      >
        <span className="font-display text-[52px] leading-none font-extrabold tracking-[-0.04em] text-primary">
          {date.day}
        </span>
        <span className="text-sm font-bold text-meta">{date.month}</span>
      </div>
    </div>
  );
}

/** Kerangka satu event: kepala tiket dan tab (Ringkasan sampai Pengumuman). */
export default function EventLayout() {
  const orgId = useOrgId();
  const eventId = useParams().eventId ?? "";
  const event = useOrgEvent(orgId, eventId);
  usePageTitle(event.data?.title ?? pt("events.title"));
  const base = panelPath(orgId, `events/${eventId}`);
  const tabs = [
    { to: base, label: pt("event.tab.overview"), end: true },
    { to: `${base}/peserta`, label: pt("event.tab.participants") },
    { to: `${base}/gerbang`, label: pt("event.tab.gates") },
    { to: `${base}/kehadiran`, label: pt("event.tab.attendance") },
    { to: `${base}/sertifikat`, label: pt("event.tab.certificates") },
    { to: `${base}/keuangan`, label: pt("event.tab.finance") },
    { to: `${base}/pengumuman`, label: pt("event.tab.announcements") },
  ];
  return (
    <div className="flex flex-col gap-6">
      <Link to={panelPath(orgId, "events")} className={cn(textLinkClass, "-my-2 w-fit text-sm")}>
        <ArrowLeftIcon aria-hidden="true" weight="bold" className="size-4" />
        {pt("events.title")}
      </Link>
      {event.isPending ? (
        <LoadingBlock rows={2} />
      ) : event.isError ? (
        <ErrorState error={event.error} onRetry={() => void event.refetch()} />
      ) : (
        <>
          <EventHeader event={event.data} />
          {/* Padding vertikal memberi ruang cincin fokus di dalam wadah scroll horizontal.
              Label nav sengaja beda dari nama tab pertama ("Ringkasan") agar tidak rancu. */}
          <nav
            aria-label={t("nav.panel.eventSections")}
            className="-mx-4 -my-1 overflow-x-auto px-4 py-1 sm:-mx-1 sm:px-1"
          >
            <ul className={segmentTrackClass}>
              {tabs.map((tab) => (
                <li key={tab.to} className="shrink-0">
                  <NavLink
                    to={tab.to}
                    end={tab.end}
                    className={({ isActive }) => segmentClass(isActive)}
                  >
                    {tab.label}
                  </NavLink>
                </li>
              ))}
            </ul>
          </nav>
          <Outlet context={{ event: event.data, orgId } satisfies EventOutlet} />
        </>
      )}
    </div>
  );
}
