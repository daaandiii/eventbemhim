import { ArrowLeftIcon } from "@phosphor-icons/react";
import { Link, NavLink, Outlet, useOutletContext, useParams } from "react-router";
import { PageHeading } from "@/components/PageHeading";
import { ErrorState, LoadingBlock } from "@/components/States";
import { pt } from "@/copy/panel";
import { useOrgEvent } from "@/features/panel/api";
import { EventStatusBadge } from "@/features/panel/components";
import type { OrgEvent } from "@/features/panel/types";
import { formatDateTime } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { panelPath, useOrgId } from "@/pages/panel/guard";

export type EventOutlet = { event: OrgEvent; orgId: string };

export function useEventOutlet(): EventOutlet {
  return useOutletContext<EventOutlet>();
}

/** Kerangka satu event: judul, status, tab Ringkasan/Peserta/Gerbang/Kehadiran. */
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
  ];
  return (
    <div className="flex flex-col gap-6">
      <Link
        to={panelPath(orgId, "events")}
        className="inline-flex w-fit items-center gap-1 text-sm font-bold text-primary hover:underline"
      >
        <ArrowLeftIcon aria-hidden="true" className="size-4" />
        {pt("events.title")}
      </Link>
      {event.isPending ? (
        <LoadingBlock rows={2} />
      ) : event.isError ? (
        <ErrorState error={event.error} onRetry={() => void event.refetch()} />
      ) : (
        <>
          <div className="flex flex-col gap-2">
            <div className="flex flex-wrap items-center gap-3">
              <PageHeading>{event.data.title}</PageHeading>
              <EventStatusBadge status={event.data.status} />
            </div>
            <p className="text-base text-muted-foreground">
              {formatDateTime(event.data.starts_at)}
              {event.data.venue ? `, ${event.data.venue}` : ""}
            </p>
          </div>
          <nav
            aria-label={pt("event.tab.overview")}
            className="overflow-x-auto border-b border-border"
          >
            <ul className="flex gap-1">
              {tabs.map((tab) => (
                <li key={tab.to} className="shrink-0">
                  <NavLink
                    to={tab.to}
                    end={tab.end}
                    className={({ isActive }) =>
                      cn(
                        "inline-flex min-h-11 items-center border-b-2 px-3 text-sm font-bold",
                        isActive
                          ? "border-primary text-primary"
                          : "border-transparent hover:bg-accent",
                      )
                    }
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
