import {
  CalendarIcon,
  CheckCircleIcon,
  SealCheckIcon,
  UserCheckIcon,
  UsersThreeIcon,
  WalletIcon,
  WarningCircleIcon,
} from "@phosphor-icons/react";
import { useState } from "react";
import { Link } from "react-router";
import { KpiCard } from "@/components/KpiCard";
import { PageHeading } from "@/components/PageHeading";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { DemoChip } from "@/components/StatusBadge";
import { pt } from "@/copy/panel";
import { useDashboard, usePanelMe } from "@/features/panel/api";
import { EventStatusBadge, Funnel, LiveAttendance } from "@/features/panel/components";
import type { UpcomingEvent } from "@/features/panel/types";
import { Card, fieldLabelClass, Meter, PageHeader, selectClass } from "@/features/panel/ui";
import { dateBlock, formatDateTime, formatNumber, formatPercent, formatRupiah } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { panelPath, useOrgId } from "@/pages/panel/guard";

/** EmptyState di dalam kartu: tanpa kartu kedua (latar, bayangan, padding dilepas). */
const emptyInCard = "rounded-none bg-transparent p-0 shadow-none md:p-0";

/** Satu baris event terdekat: blok tanggal, judul (seluruh baris bisa diklik), kursi, status. */
function UpcomingRow({ orgId, event }: { orgId: string; event: UpcomingEvent }) {
  const date = dateBlock(event.starts_at);
  return (
    <li className="relative -mx-2 flex items-center gap-4 rounded-2xl px-2 py-3 transition-colors duration-150 hover:bg-background">
      {/* Blok tanggal dekoratif disembunyikan di HP agar judul punya ruang; tanggal tetap tertulis. */}
      <span
        aria-hidden="true"
        className="hidden size-14 shrink-0 flex-col items-center justify-center rounded-md bg-muted text-primary-strong sm:flex"
      >
        <span className="font-display text-[22px] leading-none font-extrabold">{date.day}</span>
        <span className="mt-0.5 text-xs font-bold">{date.month}</span>
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <Link
          to={panelPath(orgId, `events/${event.id}`)}
          className="font-bold text-primary underline-offset-[3px] after:absolute after:inset-0 after:rounded-2xl hover:underline"
        >
          {event.title}
        </Link>
        <span className="text-sm text-muted-foreground">
          {formatDateTime(event.starts_at)}, {formatNumber(event.seats_taken)}{" "}
          {pt("kpi.ofCapacity", { n: formatNumber(event.capacity) })}
        </span>
        <Meter
          ratio={event.capacity > 0 ? event.seats_taken / event.capacity : 0}
          className="mt-1 h-1.5 max-w-60"
        />
      </div>
      <EventStatusBadge status={event.status} />
    </li>
  );
}

/** Ringkasan org: 4 KPI, funnel kumulatif, penghitung hadir langsung, perhatian, event terdekat. */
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
  // Persentase terhadap seluruh pendaftar, sama dengan basis funnel (0% bila belum ada pendaftar,
  // agar baris konteks tetap ada dan angka KPI sebaris).
  const share = (n: number) =>
    pt("kpi.ofRegistrants", {
      persen: formatPercent(d.registrations_total > 0 ? n / d.registrations_total : 0),
    });

  return (
    <div className="flex flex-col gap-8">
      <PageHeader title={d.org.name} chip={demo ? <DemoChip /> : null} />

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-[1fr_1fr_1fr_1.5fr]">
        <KpiCard
          label={pt("kpi.registrants")}
          value={d.registrations_total}
          icon={UsersThreeIcon}
          context={pt("kpi.registrantsContext")}
        />
        <KpiCard
          label={pt("kpi.paid")}
          value={d.confirmed_total}
          icon={CheckCircleIcon}
          context={share(d.confirmed_total)}
        />
        <KpiCard
          label={pt("kpi.attending")}
          value={d.checked_in_total}
          icon={UserCheckIcon}
          context={share(d.checked_in_total)}
          variant="teal"
          className="max-sm:col-span-2"
        />
        <KpiCard
          label={pt("kpi.income")}
          value={d.revenue_net_idr}
          icon={WalletIcon}
          context={pt("kpi.netContext")}
          format={(n) => formatRupiah(n, { zeroAsFree: false })}
          variant="ink"
          className="max-sm:col-span-2"
        />
      </div>

      {/* items-start: kartu Hadir sekarang setinggi isinya, tidak ditarik setinggi kartu funnel
          (dulu menyisakan ruang kosong besar di tengah kartu pada layar lebar). */}
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-[1.1fr_1fr]">
        <Funnel steps={d.funnel} />
        <Card title={pt("kpi.attendingNow")}>
          {upcoming.length === 0 ? (
            <EmptyState icon={CalendarIcon} body={pt("live.noEvent")} className={emptyInCard} />
          ) : (
            <div className="flex flex-1 flex-col gap-4">
              {upcoming.length > 1 ? (
                <label className={fieldLabelClass}>
                  {pt("live.pickEvent")}
                  <select
                    value={liveEventId}
                    onChange={(e) => setPicked(e.target.value)}
                    className={selectClass}
                  >
                    {upcoming.map((e) => (
                      <option key={e.id} value={e.id}>
                        {e.title}
                      </option>
                    ))}
                  </select>
                </label>
              ) : (
                <p className="font-bold">{upcoming[0].title}</p>
              )}
              {liveEventId ? (
                <LiveAttendance key={liveEventId} orgId={orgId} eventId={liveEventId} />
              ) : null}
            </div>
          )}
        </Card>
      </div>

      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-[1fr_1.4fr]">
        <Card title={pt("panel.attention")}>
          {stuck.length === 0 ? (
            <p className="flex items-start gap-3 text-base text-muted-foreground">
              <span
                aria-hidden="true"
                className="inline-flex size-10 shrink-0 items-center justify-center rounded-md bg-muted text-primary"
              >
                <SealCheckIcon weight="bold" className="size-5" />
              </span>
              <span className="pt-2">{pt("panel.attention.none")}</span>
            </p>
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
        </Card>

        <Card
          title={pt("upcoming.title")}
          meta={pt("upcoming.active", { n: formatNumber(d.events_active) })}
        >
          {upcoming.length === 0 ? (
            <EmptyState icon={CalendarIcon} body={pt("live.noEvent")} className={emptyInCard} />
          ) : (
            <ul className="-my-1 flex flex-col gap-1">
              {upcoming.map((e) => (
                <UpcomingRow key={e.id} orgId={orgId} event={e} />
              ))}
            </ul>
          )}
        </Card>
      </div>
    </div>
  );
}
