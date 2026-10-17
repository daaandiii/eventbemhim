import { ArrowLeftIcon, PrinterIcon, ReceiptIcon, WarningIcon } from "@phosphor-icons/react";
import { useLocation, useNavigate, useParams } from "react-router";
import { ApiError } from "@/api/client";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { pt } from "@/copy/panel";
import { useOrgReceipt } from "@/features/panel/finance/api";
import { KeyValues, StatusPill } from "@/features/panel/finance/components";
import {
  financeError,
  receiptStatusView,
  refundReasonLabel,
  refundStatusView,
  rupiah,
} from "@/features/panel/finance/format";
import { PageHeader } from "@/features/panel/ui";
import { formatDateLong, formatDateTime, formatTimeRange } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { panelPath, useOrgId } from "@/pages/panel/guard";

/*
 * Cetak hanya lembar kuitansi: kerangka panel (navigasi, tombol) disembunyikan lewat visibility
 * agar tidak perlu mengubah PanelLayout. Lembar dipindah ke pojok kiri atas halaman cetak.
 */
const PRINT_CSS = `@media print {
  body * { visibility: hidden !important; }
  #kuitansi-cetak, #kuitansi-cetak * { visibility: visible !important; }
  #kuitansi-cetak { position: absolute; inset: 0 auto auto 0; width: 100%; box-shadow: none !important; }
}`;

/** Kuitansi pembayaran untuk panitia: data dari server (diaudit), siap cetak / simpan PDF. */
export default function Receipt() {
  usePageTitle(pt("receipt.title"));
  const orgId = useOrgId();
  const paymentId = useParams().paymentId ?? "";
  const navigate = useNavigate();
  const location = useLocation();
  const receipt = useOrgReceipt(orgId, paymentId);
  // Dibuka langsung (tab baru, markah, tautan tempel): tidak ada riwayat di aplikasi.
  const hasHistory = location.key !== "default";

  const back = (
    <Button
      variant="secondary"
      onClick={() => (hasHistory ? navigate(-1) : navigate(panelPath(orgId, "refund")))}
    >
      <ArrowLeftIcon aria-hidden="true" weight="bold" />
      {hasHistory ? pt("common.back") : pt("fin.receipt.backToRefunds")}
    </Button>
  );

  if (receipt.isPending) {
    return (
      <div className="flex flex-col gap-6">
        <PageHeader title={pt("receipt.title")} />
        <LoadingBlock rows={3} />
      </div>
    );
  }
  if (receipt.isError) {
    const unavailable =
      receipt.error instanceof ApiError && receipt.error.code === "RECEIPT_NOT_AVAILABLE";
    return (
      <div className="flex flex-col gap-6">
        <PageHeader title={pt("receipt.title")} actions={back} />
        {unavailable ? (
          <EmptyState icon={ReceiptIcon} body={financeError(receipt.error)} />
        ) : (
          <ErrorState error={receipt.error} onRetry={() => void receipt.refetch()} />
        )}
      </div>
    );
  }

  const r = receipt.data;
  const status = receiptStatusView(r.status, r.status_label);
  return (
    <div className="flex flex-col gap-6">
      <style>{PRINT_CSS}</style>
      <PageHeader
        title={pt("receipt.title")}
        lead={pt("fin.receipt.lead")}
        actions={
          <>
            {back}
            <Button variant="teal" onClick={() => window.print()}>
              <PrinterIcon aria-hidden="true" weight="bold" />
              {pt("fin.receipt.print")}
            </Button>
          </>
        }
      />
      {!r.valid_as_proof ? (
        <Alert tone="warning" icon={WarningIcon} title={pt("fin.receipt.invalid.title")}>
          {r.notice || pt("fin.receipt.invalid.body")}
        </Alert>
      ) : null}
      <article
        id="kuitansi-cetak"
        aria-labelledby="kuitansi-judul"
        className="relative isolate mx-auto flex w-full max-w-2xl flex-col gap-5 overflow-hidden rounded-3xl bg-card p-5 text-card-foreground shadow-card md:p-8"
      >
        {!r.valid_as_proof ? (
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-0 -z-10 flex items-center justify-center"
          >
            <span className="-rotate-[24deg] text-center font-display text-3xl leading-tight font-extrabold tracking-tight text-destructive/20 md:text-5xl">
              {pt("fin.receipt.watermark")}
            </span>
          </div>
        ) : null}
        <header className="flex flex-col gap-3 border-b border-border pb-4 sm:flex-row sm:items-start sm:justify-between">
          <div className="flex min-w-0 flex-col gap-1">
            <p className="text-sm font-bold text-muted-foreground">{r.org.name}</p>
            <h2
              id="kuitansi-judul"
              className="font-display text-2xl leading-8 font-extrabold tracking-[-0.015em]"
            >
              {pt("fin.receipt.heading")}
            </h2>
            <p className="text-sm">
              {pt("fin.receipt.number")}{" "}
              <span className="font-mono font-bold break-all">{r.receipt_number}</span>
            </p>
          </div>
          <StatusPill view={status} size="md" />
        </header>
        <section aria-label={pt("fin.receipt.eventSection")} className="flex flex-col gap-1">
          <p className="font-bold wrap-break-word">{r.event.title}</p>
          <p className="text-sm text-muted-foreground">
            {formatDateLong(r.event.starts_at)},{" "}
            {formatTimeRange(r.event.starts_at, r.event.ends_at)}
          </p>
          {r.event.venue ? <p className="text-sm text-muted-foreground">{r.event.venue}</p> : null}
        </section>
        <KeyValues
          rows={[
            { label: pt("fin.receipt.participant"), value: r.participant_name, strong: true },
            { label: pt("fin.receipt.price"), value: rupiah(r.price_idr) },
            { label: pt("fin.receipt.fee"), value: rupiah(r.fee_customer_idr) },
            { label: pt("fin.receipt.total"), value: rupiah(r.total_idr), strong: true },
            { label: pt("fin.receipt.method"), value: r.method_label || r.method },
            { label: pt("fin.receipt.source"), value: r.source_label || r.source },
            {
              label: pt("fin.ref.merchant"),
              value: <span className="font-mono">{r.merchant_ref}</span>,
            },
            ...(r.provider_ref
              ? [
                  {
                    label: pt("fin.ref.provider"),
                    value: <span className="font-mono">{r.provider_ref}</span>,
                  },
                ]
              : []),
            ...(r.paid_at
              ? [{ label: pt("fin.receipt.paidAt"), value: formatDateTime(r.paid_at) }]
              : []),
          ]}
        />
        {r.refund ? (
          <section
            aria-label={pt("fin.receipt.refundSection")}
            className="flex flex-col gap-2 rounded-2xl bg-muted p-4"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="font-bold">{pt("fin.receipt.refundSection")}</p>
              <StatusPill view={refundStatusView(r.refund.status, r.refund.status_label)} />
            </div>
            <KeyValues
              rows={[
                {
                  label: pt("fin.col.case"),
                  value: refundReasonLabel(r.refund.reason, r.refund.reason_label),
                },
                { label: pt("fin.refunds.caseAmount"), value: rupiah(r.refund.amount_idr) },
                ...(r.refund.decided_at
                  ? [
                      {
                        label: pt("fin.receipt.decidedAt"),
                        value: formatDateTime(r.refund.decided_at),
                      },
                    ]
                  : []),
              ]}
            />
          </section>
        ) : null}
        {r.notice && r.valid_as_proof ? (
          <p className="text-sm text-muted-foreground">{r.notice}</p>
        ) : null}
        <footer className="border-t border-border pt-3 text-xs text-muted-foreground">
          {pt("fin.receipt.issuedAt", { waktu: formatDateTime(r.issued_at) })}
        </footer>
      </article>
    </div>
  );
}
