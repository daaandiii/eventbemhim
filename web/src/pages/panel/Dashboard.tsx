import { CalendarIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { useState } from "react";
import { Link } from "react-router";
import { KpiCard } from "@/components/KpiCard";
import { PageHeading } from "@/components/PageHeading";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { DemoChip } from "@/components/StatusBadge";
import { pt } from "@/copy/panel";
import { useDashboard, usePanelMe } from "@/features/panel/api";
import { EventStatusBadge, Funnel, LiveAttendance, Section } from "@/features/panel/components";
import { formatDateTime, formatNumber, formatRupiah } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { panelPath, useOrgId } from "@/pages/panel/guard";

/** Ringkasan org: KPI, funnel kumulatif, penghitung hadir langsung, event terdekat. */
export default function Dashboard() {
  usePageTitle(pt("dash.title"));
  const orgId = useOrgId();
  const me = usePanelMe();
  const demo = Boolean(me.data?.is_demo);
  const dash = useDashboard(orgId);
  const [picked, setPicked] = useState("");

  if (dash.isPending) {
    return (
      <div className="flex flex-col gap-6">
        <PageHeading>{pt("dash.title")}</PageHeading>
        <LoadingBlock rows={3} />
      </div>
    );
  }
  if (dash.isError) {
    return (
      <div className="flex flex-col gap-6">
        <PageHeading>{pt("dash.title")}</PageHeading>
        <ErrorState error={dash.error} onRetry={() => void dash.refetch()} />
      </div>
    );
  }
  const d = dash.data;
  const upcoming = d.upcoming_events;
  const liveEventId = picked || upcoming[0]?.id || "";
  const stuck = d.stuck.filter((s) => s.count > 0);
  const stuckLabel = (stage: string, n: number) => {
    if (stage === "payment_hold_lapsed") return pt("panel.attention.review", { n });
    if (stage === "pass_unsynced") return pt("panel.attention.unsynced", { n });
    if (stage === "ticket_pending") return pt("panel.attention.ticketPending", { n });
    return `${stage}: ${n}`;
  };

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-wrap items-center gap-3">
        <PageHeading>{d.org.name}</PageHeading>
        {demo ? <DemoChip /> : null}
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <KpiCard label={pt("kpi.eventsActive")} value={d.events_active} />
        <KpiCard label={pt("kpi.registrants")} value={d.registrations_total} />
        <KpiCard
          label={pt("kpi.paid")}
          value={d.confirmed_total}
          progress={d.registrations_total > 0 ? d.confirmed_total / d.registrations_total : 0}
        />
        <KpiCard label={pt("kpi.attending")} value={d.checked_in_total} />
        <KpiCard label={pt("kpi.certificates")} value={d.certificates_total} />
        <KpiCard
          label={pt("kpi.income")}
          value={d.revenue_net_idr}
          format={(n) => formatRupiah(n)}
        />
      </div>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-[3fr_2fr]">
        <Funnel steps={d.funnel} />
        <Section title={pt("kpi.attendingNow")}>
          {upcoming.length === 0 ? (
            <EmptyState icon={CalendarIcon} body={pt("live.noEvent")} />
          ) : (
            <div className="flex flex-col gap-3">
              {upcoming.length > 1 ? (
                <label className="flex flex-col gap-1.5 text-sm font-bold">
                  {pt("live.pickEvent")}
                  <select
                    value={liveEventId}
                    onChange={(e) => setPicked(e.target.value)}
                    className="h-11 rounded-md border border-input bg-card px-3 text-base font-normal"
                  >
                    {upcoming.map((e) => (
                      <option key={e.id} value={e.id}>
                        {e.title}
                      </option>
                    ))}
                  </select>
                </label>
              ) : (
                <p className="text-sm font-bold">{upcoming[0].title}</p>
              )}
              {liveEventId ? (
                <LiveAttendance key={liveEventId} orgId={orgId} eventId={liveEventId} />
              ) : null}
            </div>
          )}
        </Section>
      </div>

      <Section title={pt("panel.attention")}>
        {stuck.length === 0 ? (
          <p className="text-base text-muted-foreground">{pt("panel.attention.none")}</p>
        ) : (
          <div className="flex flex-col gap-2">
            {stuck.map((s) => (
              <Alert
                key={s.stage}
                tone="warning"
                icon={WarningCircleIcon}
                title={stuckLabel(s.stage, s.count)}
              />
            ))}
          </div>
        )}
      </Section>

      <Section title={pt("upcoming.title")}>
        {upcoming.length === 0 ? (
          <EmptyState icon={CalendarIcon} body={pt("live.noEvent")} />
        ) : (
          <ul className="flex flex-col divide-y divide-border rounded-lg border border-border bg-card">
            {upcoming.map((e) => (
              <li
                key={e.id}
                className="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
              >
                <div className="flex min-w-0 flex-col">
                  <Link
                    to={panelPath(orgId, `events/${e.id}`)}
                    className="font-bold text-primary underline-offset-[3px] hover:underline"
                  >
                    {e.title}
                  </Link>
                  <span className="text-sm text-muted-foreground">
                    {formatDateTime(e.starts_at)}, {formatNumber(e.seats_taken)}{" "}
                    {pt("kpi.ofCapacity", { n: formatNumber(e.capacity) })}
                  </span>
                </div>
                <EventStatusBadge status={e.status} />
              </li>
            ))}
          </ul>
        )}
      </Section>
    </div>
  );
}
