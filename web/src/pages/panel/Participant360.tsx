import {
  ArrowLeftIcon,
  ClockCounterClockwiseIcon,
  HandCoinsIcon,
  ReceiptIcon,
  ShieldCheckIcon,
} from "@phosphor-icons/react";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { PageHeading } from "@/components/PageHeading";
import { Perforation } from "@/components/Perforation";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { JourneyBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import { useParticipant360 } from "@/features/panel/api";
import { SourceBadge } from "@/features/panel/components";
import {
  entryMethodLabel,
  paymentStatusLabel,
  regStatusLabel,
  ticketStatusLabel,
} from "@/features/panel/format";
import { RegistrationEmailStatus } from "@/features/panel/participants/EmailStatus";
import { paymentMethodLabel } from "@/features/panel/participants/format";
import { ManualPaymentDialog } from "@/features/panel/participants/ManualPaymentDialog";
import type { P360Registration, TimelineItem } from "@/features/panel/types";
import { Card, Section, textLinkClass } from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { formatDateTime, formatRupiah } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { panelPath, useOrgId } from "@/pages/panel/guard";

const dtClass = "text-[13px] leading-5 font-semibold text-muted-foreground";
const ddClass = "mt-0.5 font-semibold text-foreground";

/**
 * Kartu status satu pendaftaran, bermotif tiket: event + journey, perforasi, rincian sumber,
 * status email, kuitansi untuk pembayaran lunas, dan pembayaran manual bila menunggu bayar.
 */
function StatusCard({
  item,
  orgId,
  participantName,
}: {
  item: P360Registration;
  orgId: string;
  participantName: string;
}) {
  const reg = item.registration;
  const pay = item.payments[0];
  // Kuitansi tersedia untuk pembayaran yang pernah lunas (paid_at), termasuk yang kemudian
  // berganti status (mis. REFUNDED dari pengecualian); RECEIPT_NOT_AVAILABLE ditangani halaman kuitansi.
  const paidPayment = item.payments.find(
    (p) => Boolean((p as { paid_at?: string | null }).paid_at) || p.status.toUpperCase() === "PAID",
  );
  const role = useOrgRole(orgId);
  const canManual = role.can("finance") && reg.status === "pending_payment" && reg.amount_idr > 0;
  const canReceipt = role.can("receipt");
  const [manualOpen, setManualOpen] = useState(false);
  return (
    <article className="flex flex-col overflow-hidden rounded-3xl bg-card shadow-card">
      <div className="flex flex-wrap items-start justify-between gap-3 px-5 pt-5 pb-3 md:px-6">
        <h3 className="font-display text-lg leading-6 font-bold tracking-[-0.01em]">
          {reg.event.title}
        </h3>
        <JourneyBadge journey={reg.journey} size="sm" />
      </div>
      <Perforation />
      <dl className="grid gap-x-5 gap-y-3 px-5 pt-3 pb-5 text-sm sm:grid-cols-2 md:px-6 md:pb-6">
        <div>
          <dt className={dtClass}>{pt("p360.registration")}</dt>
          <dd className={ddClass}>
            {regStatusLabel(reg.status)}, {formatDateTime(reg.created_at)}
          </dd>
        </div>
        <div>
          <dt className={dtClass}>{pt("p360.payment")}</dt>
          <dd className={ddClass}>
            {pay
              ? `${paymentStatusLabel(pay.status)} ${paymentMethodLabel(pay.method)}, ${formatRupiah(pay.total_idr)}${
                  pay.simulated ? ` (${t("status.payment.simulated")})` : ""
                }`
              : reg.amount_idr === 0
                ? pt("common.free")
                : pt("p360.none")}
          </dd>
        </div>
        <div>
          <dt className={dtClass}>{pt("p360.ticket")}</dt>
          <dd className={ddClass}>
            {reg.ticket
              ? pt("p360.ticketLine", {
                  status: ticketStatusLabel(reg.ticket.status),
                  versi: reg.ticket.version,
                })
              : pt("p360.none")}
          </dd>
        </div>
        <div>
          <dt className={dtClass}>{pt("p360.attendance")}</dt>
          <dd className={ddClass}>
            {item.attendance
              ? pt("p360.attendanceVia", {
                  waktu: formatDateTime(item.attendance.scanned_at),
                  metode: entryMethodLabel(item.attendance.entry_method),
                })
              : pt("p360.none")}
          </dd>
        </div>
        <div className="sm:col-span-2">
          <dt className={dtClass}>{pt("p360.certificate")}</dt>
          <dd className={ddClass}>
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
      {(paidPayment && canReceipt) || canManual ? (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 pb-4 md:px-6">
          {paidPayment && canReceipt ? (
            <Link
              to={panelPath(orgId, `pembayaran/${paidPayment.id}/kuitansi`)}
              className={textLinkClass}
            >
              <ReceiptIcon aria-hidden="true" weight="bold" className="size-5" />
              {pt("pp.receipt.open")}
            </Link>
          ) : null}
          {canManual ? (
            <Button variant="outline" size="sm" onClick={() => setManualOpen(true)}>
              <HandCoinsIcon aria-hidden="true" />
              {pt("pp.manual.open")}
            </Button>
          ) : null}
        </div>
      ) : null}
      <div className="border-t border-border px-5 pt-4 pb-5 md:px-6 md:pb-6">
        <RegistrationEmailStatus orgId={orgId} registrationId={reg.id} />
      </div>
      {canManual ? (
        <ManualPaymentDialog
          open={manualOpen}
          onOpenChange={setManualOpen}
          orgId={orgId}
          eventId={reg.event.id}
          registrationId={reg.id}
          participantName={participantName}
        />
      ) : null}
    </article>
  );
}

/** Timeline audit dengan badge source_system dan request_id/correlation_id. */
export function Timeline({ items }: { items: TimelineItem[] }) {
  if (items.length === 0)
    return (
      <EmptyState
        icon={ClockCounterClockwiseIcon}
        body={pt("p360.timelineEmpty")}
        className="rounded-none bg-transparent p-0 shadow-none md:p-0"
      />
    );
  return (
    <ol className="flex flex-col">
      {items.map((it, i) => (
        <li key={`${it.audit_seq ?? i}-${it.action}`} className="flex gap-4">
          {/* Rel timeline: titik teal bercincin tint, garis sampai item berikutnya. */}
          <span aria-hidden="true" className="flex w-3 shrink-0 flex-col items-center">
            <span className="mt-1.5 size-3 shrink-0 rounded-full bg-primary ring-4 ring-accent" />
            {i < items.length - 1 ? <span className="mt-2 w-0.5 flex-1 bg-border" /> : null}
          </span>
          <div className={cn("flex min-w-0 flex-col gap-1", i < items.length - 1 && "pb-6")}>
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-bold">{it.title}</span>
              <SourceBadge source={it.source_system} />
            </div>
            <span className="text-sm text-muted-foreground">
              {formatDateTime(it.at)},{" "}
              <code className="font-mono text-[13px] text-meta">{it.action}</code>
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
          </div>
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
      <Button variant="link" className="-my-1 w-fit" onClick={() => navigate(-1)}>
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
          <div className="flex flex-col gap-2">
            <p className="text-[13px] leading-5 font-bold text-primary">{pt("p360.title")}</p>
            <PageHeading>{data.data.user.full_name}</PageHeading>
            <p className="font-mono text-sm text-meta">
              {data.data.user.email_masked}
              {data.data.user.npm_masked ? `, ${pt("p360.npm")} ${data.data.user.npm_masked}` : ""}
            </p>
            <p className="flex max-w-[68ch] items-start gap-2 text-sm text-muted-foreground">
              <ShieldCheckIcon
                aria-hidden="true"
                weight="bold"
                className="mt-0.5 size-4 shrink-0"
              />
              <span>
                {pt("p360.generated", { waktu: formatDateTime(data.data.generated_at) })}{" "}
                {pt("p360.auditNote")}
              </span>
            </p>
          </div>
          <Section title={pt("p360.status")}>
            <div className="grid gap-4 lg:grid-cols-2">
              {data.data.registrations.map((r) => (
                <StatusCard
                  key={r.registration.id}
                  item={r}
                  orgId={orgId}
                  participantName={data.data.user.full_name}
                />
              ))}
            </div>
          </Section>
          <Card title={pt("p360.timeline")}>
            <Timeline items={data.data.timeline} />
          </Card>
        </>
      )}
    </div>
  );
}
