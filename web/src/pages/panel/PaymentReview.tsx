import {
  ArrowsClockwiseIcon,
  ArrowUUpLeftIcon,
  CheckCircleIcon,
  CheckIcon,
  FlaskIcon,
  ListChecksIcon,
  ReceiptIcon,
  XIcon,
} from "@phosphor-icons/react";
import { useState } from "react";
import { Link } from "react-router";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Dialog, DialogFooter } from "@/components/ui/dialog";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import { useOrgEvents } from "@/features/panel/api";
import { ToneBadge } from "@/features/panel/components";
import { usePaymentReviews, useReviewAction } from "@/features/panel/finance/api";
import { KeyValues, NoteField, RefLine, SegmentTabs } from "@/features/panel/finance/components";
import {
  countChars,
  financeError,
  isStaleConflict,
  NOTE_MAX,
  paymentMethodLabel,
  reviewActionLabel,
  rupiah,
} from "@/features/panel/finance/format";
import type { PaymentReviewItem, ReviewAction } from "@/features/panel/finance/types";
import { paymentStatusLabel } from "@/features/panel/format";
import {
  FormError,
  fieldLabelClass,
  PageHeader,
  selectClass,
  tableButtonClass,
  tableLinkClass,
} from "@/features/panel/ui";
import { formatDateTime } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { panelPath, useOrgId } from "@/pages/panel/guard";

const ACTION_ORDER: ReviewAction[] = ["recheck", "accept", "refund", "dismiss"];
const actionIcon = {
  recheck: ArrowsClockwiseIcon,
  accept: CheckIcon,
  refund: ArrowUUpLeftIcon,
  dismiss: XIcon,
} as const;

type NoteAction = Exclude<ReviewAction, "recheck">;

function ActionDialog({
  orgId,
  item,
  action,
  onClose,
  onRefundCreated,
}: {
  orgId: string;
  item: PaymentReviewItem;
  action: NoteAction;
  onClose: () => void;
  onRefundCreated: (name: string) => void;
}) {
  const mutate = useReviewAction(orgId);
  const [note, setNote] = useState("");
  const [error, setError] = useState("");
  const [formError, setFormError] = useState("");
  const submit = async () => {
    const trimmed = note.trim();
    if (!trimmed) {
      setError(pt("fin.review.noteRequired"));
      return;
    }
    if (countChars(trimmed) > NOTE_MAX) {
      setError(pt("fin.note.tooLong"));
      return;
    }
    setError("");
    setFormError("");
    try {
      const res = await mutate.mutateAsync({ paymentId: item.payment_id, action, note: trimmed });
      toast(pt(`fin.review.done.${action}`));
      if (action === "refund" && res.refund_id) onRefundCreated(item.participant_name);
      onClose();
    } catch (err) {
      setFormError(
        isStaleConflict(err) ? `${financeError(err)} ${pt("fin.staleHint")}` : financeError(err),
      );
    }
  };
  return (
    <Dialog
      open
      onOpenChange={(o) => (!o ? onClose() : undefined)}
      title={pt(`fin.review.confirm.${action}.title`)}
      description={pt(`fin.review.confirm.${action}.body`, {
        nama: item.participant_name,
        nominal: rupiah(item.total_amount_idr ?? item.amount_idr),
      })}
      size="form"
    >
      <div className="flex flex-col gap-4">
        {formError ? <FormError>{formError}</FormError> : null}
        <NoteField
          label={pt("fin.review.note")}
          help={pt("fin.review.noteHelp")}
          value={note}
          onChange={setNote}
          error={error || undefined}
        />
        <DialogFooter>
          <Button variant="secondary" onClick={onClose}>
            {pt("fin.cancel")}
          </Button>
          <Button variant="teal" onClick={() => void submit()} loading={mutate.isPending}>
            {reviewActionLabel(action)}
          </Button>
        </DialogFooter>
      </div>
    </Dialog>
  );
}

/** Tinjauan pembayaran org: pembayaran yang ditandai sistem perlu keputusan panitia. */
export default function PaymentReview() {
  usePageTitle(pt("paymentReview.title"));
  const orgId = useOrgId();
  const [state, setState] = useState<"open" | "resolved">("open");
  const [eventId, setEventId] = useState("");
  const events = useOrgEvents(orgId);
  const reviews = usePaymentReviews(orgId, state, eventId);
  const recheck = useReviewAction(orgId);
  const [checking, setChecking] = useState("");
  const [dialog, setDialog] = useState<{ item: PaymentReviewItem; action: NoteAction } | null>(
    null,
  );
  const [refundFor, setRefundFor] = useState("");
  const rows = reviews.data?.pages.flatMap((p) => p.items) ?? [];
  const total = reviews.data?.pages[0]?.pagination?.total;

  const runRecheck = async (item: PaymentReviewItem) => {
    setChecking(item.payment_id);
    try {
      const res = await recheck.mutateAsync({ paymentId: item.payment_id, action: "recheck" });
      const providerStatus = res.provider_status ? paymentStatusLabel(res.provider_status) : "-";
      toast(
        res.review_open
          ? pt("fin.review.recheck.stillOpen", { status: providerStatus })
          : pt("fin.review.recheck.closed", { status: providerStatus }),
        res.review_open ? "info" : "success",
      );
    } catch (err) {
      toast(financeError(err), "danger");
    } finally {
      setChecking("");
    }
  };

  const columns: Column<PaymentReviewItem>[] = [
    {
      key: "participant",
      header: pt("fin.col.participant"),
      primary: true,
      cell: (r) => (
        <div className="flex flex-col">
          <span className="font-bold">{r.participant_name}</span>
          {r.participant_email_masked ? (
            <span className="text-sm font-normal text-muted-foreground">
              {r.participant_email_masked}
            </span>
          ) : null}
          <span className="text-sm font-normal">{r.event_title}</span>
        </div>
      ),
    },
    {
      key: "reason",
      header: pt("fin.review.col.reason"),
      cell: (r) => (
        <div className="flex flex-col gap-1 text-sm">
          <span className="font-bold">{r.review_reason_label || r.review_reason}</span>
          {r.flagged_at ? (
            <span className="text-muted-foreground">
              {pt("fin.review.flaggedAt", { waktu: formatDateTime(r.flagged_at) })}
            </span>
          ) : null}
          <span className="text-muted-foreground">
            {pt("fin.review.recheckCount", { n: r.recheck_count })}
          </span>
          {r.next_recheck_at ? (
            <span className="text-muted-foreground">
              {pt("fin.review.nextRecheck", { waktu: formatDateTime(r.next_recheck_at) })}
            </span>
          ) : null}
        </div>
      ),
    },
    {
      key: "amount",
      header: pt("fin.col.amount"),
      cell: (r) => (
        <KeyValues
          className="md:min-w-44"
          rows={[
            { label: pt("fin.review.price"), value: rupiah(r.amount_idr) },
            ...(typeof r.total_amount_idr === "number"
              ? [
                  {
                    label: pt("fin.review.tripayTotal"),
                    value: rupiah(r.total_amount_idr),
                    strong: true,
                  },
                ]
              : []),
            ...(typeof r.amount_received_idr === "number"
              ? [{ label: pt("fin.review.received"), value: rupiah(r.amount_received_idr) }]
              : []),
          ]}
        />
      ),
    },
    {
      key: "payment",
      header: pt("fin.col.payment"),
      cell: (r) => (
        <div className="flex flex-col gap-1 text-sm">
          <span>
            {paymentMethodLabel(r.method)}
            {": "}
            {paymentStatusLabel(r.status)}
          </span>
          {r.sandbox ? (
            <span className="inline-flex items-center gap-1 text-muted-foreground">
              <FlaskIcon aria-hidden="true" weight="bold" className="size-4" />
              {pt("fin.sandboxPayment")}
            </span>
          ) : null}
          {r.paid_at ? (
            <span className="text-muted-foreground">
              {pt("fin.paidAt", { waktu: formatDateTime(r.paid_at) })}
            </span>
          ) : null}
          <RefLine label={pt("fin.ref.merchant")} value={r.merchant_ref} />
          <RefLine label={pt("fin.ref.provider")} value={r.provider_ref} />
        </div>
      ),
    },
    {
      key: "actions",
      header: state === "open" ? pt("fin.col.actions") : pt("fin.review.col.decision"),
      cell: (r) =>
        r.review_open ? (
          <div className="flex flex-col items-start gap-1">
            {ACTION_ORDER.filter((a) => r.allowed_actions.includes(a)).map((a) => {
              const IconCmp = actionIcon[a];
              return (
                <Button
                  key={a}
                  size="sm"
                  variant={a === "recheck" ? "secondary" : "outline"}
                  className={tableButtonClass}
                  loading={a === "recheck" && checking === r.payment_id}
                  onClick={() =>
                    a === "recheck" ? void runRecheck(r) : setDialog({ item: r, action: a })
                  }
                >
                  <IconCmp aria-hidden="true" />
                  {reviewActionLabel(a)}
                </Button>
              );
            })}
            {r.allowed_actions.length === 0 ? (
              <span className="text-sm text-muted-foreground">{pt("fin.review.noActions")}</span>
            ) : null}
            <ReceiptLink orgId={orgId} item={r} />
          </div>
        ) : (
          <div className="flex flex-col items-start gap-1 text-sm">
            <ToneBadge
              tone="neutral"
              icon={CheckCircleIcon}
              size="sm"
              label={r.resolution_label || r.resolution || pt("fin.review.resolved")}
            />
            {r.resolved_at ? (
              <span className="text-muted-foreground">
                {pt("fin.refunds.decidedAt", { waktu: formatDateTime(r.resolved_at) })}
              </span>
            ) : null}
            {r.review_note ? (
              <span className="text-muted-foreground">
                {pt("fin.refunds.note", { catatan: r.review_note })}
              </span>
            ) : null}
            <ReceiptLink orgId={orgId} item={r} />
          </div>
        ),
    },
  ];

  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={pt("paymentReview.title")} lead={pt("fin.review.lead")} />
      {refundFor ? (
        <Alert tone="success" icon={CheckCircleIcon} title={pt("fin.review.refundCreated.title")}>
          <p>{pt("fin.review.refundCreated.body", { nama: refundFor })}</p>
          <Link
            to={panelPath(orgId, "refund")}
            className="inline-flex min-h-11 items-center font-bold text-primary underline underline-offset-[3px] hover:text-primary-hover"
          >
            {pt("fin.review.refundCreated.link")}
          </Link>
        </Alert>
      ) : null}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <SegmentTabs
          label={pt("paymentReview.title")}
          value={state}
          onChange={setState}
          options={[
            {
              value: "open",
              label: pt("fin.review.tab.open"),
              count: state === "open" && typeof total === "number" ? total : null,
            },
            { value: "resolved", label: pt("fin.review.tab.resolved") },
          ]}
        />
        <label className={cn(fieldLabelClass, "w-full sm:max-w-xs")}>
          {pt("fin.filter.event")}
          <select
            value={eventId}
            onChange={(e) => setEventId(e.target.value)}
            className={selectClass}
          >
            <option value="">{pt("events.filter.all")}</option>
            {(events.data?.items ?? []).map((ev) => (
              <option key={ev.id} value={ev.id}>
                {ev.title}
              </option>
            ))}
          </select>
        </label>
      </div>
      {reviews.isPending ? (
        <LoadingBlock rows={2} />
      ) : reviews.isError ? (
        <ErrorState error={reviews.error} onRetry={() => void reviews.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={ListChecksIcon}
          body={state === "open" ? pt("fin.review.empty.open") : pt("fin.review.empty.resolved")}
        />
      ) : (
        <>
          <DataTable
            caption={pt("paymentReview.title")}
            columns={columns}
            rows={rows}
            rowKey={(r) => r.payment_id}
          />
          {reviews.hasNextPage ? (
            <Button
              variant="secondary"
              className="w-fit"
              loading={reviews.isFetchingNextPage}
              onClick={() => void reviews.fetchNextPage()}
            >
              {pt("common.loadMore")}
            </Button>
          ) : null}
        </>
      )}
      {dialog ? (
        <ActionDialog
          key={dialog.item.payment_id + dialog.action}
          orgId={orgId}
          item={dialog.item}
          action={dialog.action}
          onClose={() => setDialog(null)}
          onRefundCreated={setRefundFor}
        />
      ) : null}
    </div>
  );
}

/** Kuitansi hanya untuk pembayaran PAID/REFUND (server menjawab 409 untuk status lain). */
function ReceiptLink({ orgId, item }: { orgId: string; item: PaymentReviewItem }) {
  if (item.status !== "PAID" && item.status !== "REFUND") return null;
  return (
    <Link
      to={panelPath(orgId, `pembayaran/${item.payment_id}/kuitansi`)}
      className={tableLinkClass}
      aria-label={pt("fin.receipt.linkFor", { nama: item.participant_name })}
    >
      <ReceiptIcon aria-hidden="true" weight="bold" className="size-4" />
      {pt("fin.receipt.link")}
    </Link>
  );
}
