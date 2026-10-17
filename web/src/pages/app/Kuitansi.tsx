import {
  ArrowLeftIcon,
  ArrowUUpLeftIcon,
  CheckCircleIcon,
  ClockCountdownIcon,
  type Icon,
  InfoIcon,
  MinusCircleIcon,
  PrinterIcon,
  WarningIcon,
} from "@phosphor-icons/react";
import type { ReactNode } from "react";
import { Link, useParams } from "react-router";
import { ApiError } from "@/api/client";
import { useReceipt } from "@/api/queries";
import type { components } from "@/api/schema";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { type BadgeTone, StatusBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { formatDateTime, formatRupiah, formatTimeRange } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { AppPage } from "@/pages/app/AppPage";
import { at } from "@/pages/app/copy";

type Receipt = components["schemas"]["PaymentReceipt"];

/**
 * CSS cetak halaman kuitansi: hanya kartu kuitansi yang tercetak. Header, footer, navigasi,
 * banner, dan pita teal disembunyikan; tombol di dalam kartu memakai print:hidden.
 */
const PRINT_CSS = `
@media print {
  @page { margin: 14mm; }
  html, body { background: #fff !important; }
  header, footer, nav, [role="note"] { display: none !important; }
  body * { visibility: hidden; }
  [data-receipt], [data-receipt] * { visibility: visible; }
  main .relative:has([data-receipt]) { position: static !important; }
  [data-receipt] { position: absolute; top: 0; left: 0; right: 0; box-shadow: none !important; border: 1px solid #c9d3d6; }
}
`;

const STATUS: Record<string, { tone: BadgeTone; icon: Icon }> = {
  paid: { tone: "info", icon: CheckCircleIcon },
  refund_pending: { tone: "warning", icon: ClockCountdownIcon },
  refunded: { tone: "info", icon: ArrowUUpLeftIcon },
  refund_declined: { tone: "neutral", icon: MinusCircleIcon },
};

const REFUND_STATUS: Record<string, { tone: BadgeTone; icon: Icon }> = {
  pending: { tone: "warning", icon: ClockCountdownIcon },
  completed: { tone: "info", icon: ArrowUUpLeftIcon },
  declined: { tone: "neutral", icon: MinusCircleIcon },
};

/** Status tak dikenal dirender netral (ikon info + label server). */
function statusStyle(map: Record<string, { tone: BadgeTone; icon: Icon }>, status: string) {
  return map[status] ?? { tone: "neutral" as const, icon: InfoIcon };
}

function BackLink({ to, label }: { to: string; label: string }) {
  return (
    <Link
      to={to}
      className="-ml-2 inline-flex min-h-11 w-fit items-center gap-2 rounded-full px-2 text-sm font-bold text-ink-muted transition-colors hover:bg-white/12 hover:text-primary-foreground"
    >
      <ArrowLeftIcon aria-hidden="true" weight="bold" className="size-4" />
      {label}
    </Link>
  );
}

function Row({
  label,
  children,
  strong,
}: {
  label: string;
  children: ReactNode;
  strong?: boolean;
}) {
  return (
    <div className="flex flex-col gap-0.5 py-2.5 sm:flex-row sm:items-baseline sm:justify-between sm:gap-6">
      <dt className="text-sm text-meta">{label}</dt>
      <dd
        className={
          strong
            ? "font-display text-xl font-extrabold tabular-nums sm:text-right"
            : "min-w-0 font-semibold break-words sm:text-right"
        }
      >
        {children}
      </dd>
    </div>
  );
}

const rp = (n: number) => formatRupiah(n, { zeroAsFree: false });

function ReceiptView({ receipt }: { receipt: Receipt }) {
  const status = statusStyle(STATUS, receipt.status);
  const refund = receipt.refund;
  return (
    <article
      data-receipt
      aria-labelledby="kuitansi-nomor"
      className="surface-default flex flex-col gap-5 rounded-3xl bg-card p-5 text-card-foreground shadow-card md:p-8"
    >
      <div className="flex flex-col gap-3 border-b border-border pb-5">
        <p className="hidden text-2xl font-extrabold print:block">{at("receipt.title")}</p>
        <p className="text-sm font-bold text-meta">
          {at("kuitansi.issuedBy")}: <span className="text-foreground">{receipt.org.name}</span>
        </p>
        <div className="flex flex-col gap-1">
          <h2 id="kuitansi-nomor" className="text-sm font-bold text-muted-foreground">
            {at("kuitansi.number")}
          </h2>
          <p className="font-mono text-base font-bold break-all">{receipt.receipt_number}</p>
        </div>
        <StatusBadge
          tone={status.tone}
          icon={status.icon}
          label={receipt.status_label || receipt.status}
        />
      </div>

      {receipt.valid_as_proof === false ? (
        <Alert tone="warning" icon={WarningIcon} title={at("kuitansi.notProof")}>
          {receipt.notice ? <p>{receipt.notice}</p> : null}
        </Alert>
      ) : receipt.notice ? (
        <Alert tone="info" icon={InfoIcon}>
          <p>{receipt.notice}</p>
        </Alert>
      ) : null}

      <dl className="flex flex-col divide-y divide-border">
        <Row label={at("kuitansi.event")}>{receipt.event.title}</Row>
        <Row label={at("kuitansi.schedule")}>
          {formatDateTime(receipt.event.starts_at)}
          {receipt.event.ends_at ? (
            <span className="block text-sm font-normal text-muted-foreground">
              {formatTimeRange(receipt.event.starts_at, receipt.event.ends_at)}
            </span>
          ) : null}
        </Row>
        {receipt.event.venue ? <Row label={at("kuitansi.venue")}>{receipt.event.venue}</Row> : null}
        <Row label={at("kuitansi.participant")}>{receipt.participant_name}</Row>
        <Row label={at("kuitansi.price")}>{rp(receipt.price_idr)}</Row>
        <Row label={at("kuitansi.fee")}>{rp(receipt.fee_customer_idr)}</Row>
        <Row label={at("kuitansi.total")} strong>
          {rp(receipt.total_idr)}
        </Row>
        <Row label={at("kuitansi.method")}>{receipt.method_label || receipt.method}</Row>
        <Row label={at("kuitansi.source")}>{receipt.source_label || receipt.source}</Row>
        <Row label={at("kuitansi.paidAt")}>
          {receipt.paid_at ? formatDateTime(receipt.paid_at) : at("kuitansi.notRecorded")}
        </Row>
        <Row label={at("kuitansi.reference")}>
          <span className="font-mono text-sm break-all">{receipt.merchant_ref}</span>
        </Row>
        {receipt.provider_ref ? (
          <Row label={at("kuitansi.providerRef")}>
            <span className="font-mono text-sm break-all">{receipt.provider_ref}</span>
          </Row>
        ) : null}
      </dl>

      {refund ? (
        <section aria-labelledby="kuitansi-refund" className="flex flex-col gap-2">
          <h3 id="kuitansi-refund" className="font-display text-lg font-bold">
            {at("kuitansi.refund.title")}
          </h3>
          <StatusBadge
            {...statusStyle(REFUND_STATUS, refund.status)}
            label={refund.status_label || refund.status}
          />
          <dl className="flex flex-col divide-y divide-border">
            <Row label={at("kuitansi.refund.reason")}>{refund.reason_label || refund.reason}</Row>
            <Row label={at("kuitansi.refund.amount")}>{rp(refund.amount_idr)}</Row>
            {refund.decided_at ? (
              <Row label={at("kuitansi.refund.decidedAt")}>{formatDateTime(refund.decided_at)}</Row>
            ) : null}
          </dl>
        </section>
      ) : null}

      <p className="text-sm text-muted-foreground">
        {at("kuitansi.issuedAt", { waktu: formatDateTime(receipt.issued_at) })}
      </p>

      <div className="flex flex-col gap-2 border-t border-border pt-5 print:hidden">
        <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap">
          <Button size="lg" block="mobile" onClick={() => window.print()}>
            <PrinterIcon aria-hidden="true" weight="bold" />
            {at("kuitansi.print")}
          </Button>
          <Button asChild variant="ghost" size="lg" block="mobile">
            <Link to={`/app/pendaftaran/${receipt.registration_id}`}>{at("kuitansi.back")}</Link>
          </Button>
        </div>
        <p className="text-sm text-muted-foreground">{at("kuitansi.printHelp")}</p>
      </div>
    </article>
  );
}

/** /app/pembayaran/:paymentId/kuitansi: kuitansi siap cetak dari GET /payments/{id}/receipt. */
export default function Kuitansi() {
  const { paymentId = "" } = useParams();
  const { data, isPending, isError, error, refetch } = useReceipt(paymentId);
  usePageTitle(at("receipt.title"));

  const back = data ? (
    <BackLink to={`/app/pendaftaran/${data.registration_id}`} label={at("kuitansi.back")} />
  ) : (
    <BackLink to="/app" label={at("kuitansi.toApp")} />
  );

  let body: ReactNode;
  if (isPending) {
    body = <LoadingBlock rows={4} />;
  } else if (isError || !data) {
    const status = error instanceof ApiError ? error.status : 0;
    const code = error instanceof ApiError ? error.code : undefined;
    if (status === 409 || code === "RECEIPT_NOT_AVAILABLE") {
      body = (
        <EmptyState
          title={at("kuitansi.notAvailable.title")}
          body={at("kuitansi.notAvailable.body")}
          action={
            <Button asChild variant="outline">
              <Link to="/app">{at("kuitansi.toApp")}</Link>
            </Button>
          }
        />
      );
    } else if (status === 404) {
      body = (
        <EmptyState
          body={at("kuitansi.notFound")}
          action={
            <Button asChild variant="outline">
              <Link to="/app">{at("kuitansi.toApp")}</Link>
            </Button>
          }
        />
      );
    } else {
      body = <ErrorState error={error} onRetry={() => void refetch()} />;
    }
  } else {
    body = <ReceiptView receipt={data} />;
  }

  return (
    <AppPage title={at("receipt.title")} eyebrow={back}>
      <style>{PRINT_CSS}</style>
      {body}
    </AppPage>
  );
}
