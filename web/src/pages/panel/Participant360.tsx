import { ArrowLeftIcon, ClockCounterClockwiseIcon } from "@phosphor-icons/react";
import { useNavigate, useParams } from "react-router";
import { PageHeading } from "@/components/PageHeading";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { JourneyBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import { useParticipant360 } from "@/features/panel/api";
import { Section, SourceBadge } from "@/features/panel/components";
import {
  entryMethodLabel,
  paymentStatusLabel,
  regStatusLabel,
  ticketStatusLabel,
} from "@/features/panel/format";
import type { P360Registration, TimelineItem } from "@/features/panel/types";
import { formatDateTime, formatRupiah } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { useOrgId } from "@/pages/panel/guard";

function StatusCard({ item }: { item: P360Registration }) {
  const reg = item.registration;
  const pay = item.payments[0];
  return (
    <article className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4 md:p-6">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <h3 className="font-bold">{reg.event.title}</h3>
        <JourneyBadge journey={reg.journey} size="sm" />
      </div>
      <dl className="grid gap-3 text-sm sm:grid-cols-2">
        <div>
          <dt className="font-bold text-muted-foreground">{pt("p360.registration")}</dt>
          <dd>
            {regStatusLabel(reg.status)}, {formatDateTime(reg.created_at)}
          </dd>
        </div>
        <div>
          <dt className="font-bold text-muted-foreground">{pt("p360.payment")}</dt>
          <dd>
            {pay
              ? `${paymentStatusLabel(pay.status)} ${pay.method}, ${formatRupiah(pay.total_idr)}${
                  pay.simulated ? ` (${t("status.payment.simulated")})` : ""
                }`
              : reg.amount_idr === 0
                ? pt("common.free")
                : pt("p360.none")}
          </dd>
        </div>
        <div>
          <dt className="font-bold text-muted-foreground">{pt("p360.ticket")}</dt>
          <dd>
            {reg.ticket
              ? pt("p360.ticketLine", {
                  status: ticketStatusLabel(reg.ticket.status),
                  versi: reg.ticket.version,
                })
              : pt("p360.none")}
          </dd>
        </div>
        <div>
          <dt className="font-bold text-muted-foreground">{pt("p360.attendance")}</dt>
          <dd>
            {item.attendance
              ? pt("p360.attendanceVia", {
                  waktu: formatDateTime(item.attendance.scanned_at),
                  metode: entryMethodLabel(item.attendance.entry_method),
                })
              : pt("p360.none")}
          </dd>
        </div>
        <div className="sm:col-span-2">
          <dt className="font-bold text-muted-foreground">{pt("p360.certificate")}</dt>
          <dd>
            {reg.certificate
              ? `${reg.certificate.serial || reg.certificate.id}, ${
                  reg.certificate.revoked_at
                    ? t("status.certificate.revoked")
                    : t("status.certificate.issued")
                } ${formatDateTime(reg.certificate.issued_at)}`
              : pt("p360.none")}
            {reg.certificate_name ? ` (${reg.certificate_name})` : ""}
          </dd>
        </div>
      </dl>
    </article>
  );
}

/** Timeline audit dengan badge source_system dan request_id/correlation_id. */
export function Timeline({ items }: { items: TimelineItem[] }) {
  if (items.length === 0)
    return <EmptyState icon={ClockCounterClockwiseIcon} body={pt("p360.timelineEmpty")} />;
  return (
    <ol className="flex flex-col gap-0 border-l-2 border-border pl-4">
      {items.map((it, i) => (
        <li key={`${it.audit_seq ?? i}-${it.action}`} className="relative flex flex-col gap-1 pb-5">
          <span
            aria-hidden="true"
            className="absolute top-1.5 -left-[23px] size-3 rounded-full border-2 border-card bg-primary"
          />
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-bold">{it.title}</span>
            <SourceBadge source={it.source_system} />
          </div>
          <span className="text-sm text-muted-foreground">
            {formatDateTime(it.at)}, <code className="font-mono">{it.action}</code>
          </span>
          {it.request_id || it.correlation_id ? (
            <span className="flex flex-col text-xs text-muted-foreground sm:flex-row sm:gap-4">
              {it.request_id ? (
                <span>
                  {pt("p360.requestId")}:{" "}
                  <code className="font-mono break-all">{it.request_id}</code>
                </span>
              ) : null}
              {it.correlation_id ? (
                <span>
                  {pt("p360.correlationId")}:{" "}
                  <code className="font-mono break-all">{it.correlation_id}</code>
                </span>
              ) : null}
            </span>
          ) : null}
        </li>
      ))}
    </ol>
  );
}

/** View 360 peserta: kartu status dari tabel sumber + timeline audit (read model core). */
export default function Participant360() {
  const orgId = useOrgId();
  const userId = useParams().userId ?? "";
  const navigate = useNavigate();
  const data = useParticipant360(orgId, userId);
  usePageTitle(pt("p360.title"));
  return (
    <div className="flex flex-col gap-6">
      <Button variant="link" className="w-fit" onClick={() => navigate(-1)}>
        <ArrowLeftIcon aria-hidden="true" />
        {pt("common.back")}
      </Button>
      {data.isPending ? (
        <>
          <PageHeading>{pt("p360.title")}</PageHeading>
          <LoadingBlock rows={3} />
        </>
      ) : data.isError ? (
        <>
          <PageHeading>{pt("p360.title")}</PageHeading>
          <ErrorState error={data.error} onRetry={() => void data.refetch()} />
        </>
      ) : (
        <>
          <div className="flex flex-col gap-1">
            <PageHeading>{data.data.user.full_name}</PageHeading>
            <p className="font-mono text-sm text-muted-foreground">
              {data.data.user.email_masked}
              {data.data.user.npm_masked ? `, ${pt("p360.npm")} ${data.data.user.npm_masked}` : ""}
            </p>
            <p className="text-sm text-muted-foreground">
              {pt("p360.generated", { waktu: formatDateTime(data.data.generated_at) })}{" "}
              {pt("p360.auditNote")}
            </p>
          </div>
          <Section title={pt("p360.status")}>
            <div className="grid gap-4 lg:grid-cols-2">
              {data.data.registrations.map((r) => (
                <StatusCard key={r.registration.id} item={r} />
              ))}
            </div>
          </Section>
          <Section title={pt("p360.timeline")}>
            <Timeline items={data.data.timeline} />
          </Section>
        </>
      )}
    </div>
  );
}
