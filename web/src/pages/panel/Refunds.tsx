import {
  ArrowUUpLeftIcon,
  CheckIcon,
  GavelIcon,
  InfoIcon,
  ReceiptIcon,
} from "@phosphor-icons/react";
import { useState } from "react";
import { Link } from "react-router";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Dialog, DialogFooter } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import {
  useDecideRefund,
  useMarkRefundCompleted,
  useRefundCases,
  useRefundCount,
} from "@/features/panel/finance/api";
import {
  KeyValues,
  NoteField,
  RefLine,
  SegmentTabs,
  StatusPill,
} from "@/features/panel/finance/components";
import {
  countChars,
  financeError,
  isStaleConflict,
  METHOD_MAX,
  NOTE_MAX,
  paymentMethodLabel,
  refundReasonLabel,
  refundStatusView,
  rupiah,
} from "@/features/panel/finance/format";
import type { RefundCase, RefundStatusFilter } from "@/features/panel/finance/types";
import { RoleNotice } from "@/features/panel/RoleNotice";
import { FormError, PageHeader, tableButtonClass, tableLinkClass } from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { formatDateTime } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { panelPath, useOrgId } from "@/pages/panel/guard";

type Mode = "decide" | "complete";
type Decision = "refunded" | "not_refunded";

/**
 * Dialog keputusan kasus refund. mode "decide" (kasus menunggu): pilih dikembalikan atau tidak.
 * mode "complete" (kasus yang sudah diputuskan tidak dikembalikan lalu ternyata dikembalikan):
 * langsung mark-completed. Catatan/alasan dikirim ke peserta lewat email.
 */
function DecisionDialog({
  orgId,
  target,
  mode,
  onClose,
}: {
  orgId: string;
  target: RefundCase;
  mode: Mode;
  onClose: () => void;
}) {
  const decide = useDecideRefund(orgId);
  const complete = useMarkRefundCompleted(orgId);
  const [decision, setDecision] = useState<Decision | "">(mode === "complete" ? "refunded" : "");
  const [method, setMethod] = useState("");
  const [note, setNote] = useState("");
  const [errors, setErrors] = useState<{ decision?: string; method?: string; note?: string }>({});
  const [formError, setFormError] = useState("");
  const pending = decide.isPending || complete.isPending;
  const refunded = decision === "refunded";

  const submit = async () => {
    const errs: typeof errors = {};
    if (!decision) errs.decision = pt("fin.decide.decisionRequired");
    if (refunded && !method.trim()) errs.method = pt("fin.decide.methodRequired");
    if (refunded && countChars(method.trim()) > METHOD_MAX)
      errs.method = pt("fin.decide.methodTooLong");
    if (!note.trim()) {
      errs.note =
        decision === "not_refunded"
          ? pt("fin.decide.reasonRequired")
          : pt("fin.decide.noteRequired");
    } else if (countChars(note.trim()) > NOTE_MAX) {
      errs.note = pt("fin.note.tooLong");
    }
    setErrors(errs);
    setFormError("");
    if (Object.keys(errs).length > 0 || !decision) return;
    try {
      if (mode === "complete") {
        await complete.mutateAsync({ id: target.id, note: note.trim(), method: method.trim() });
      } else {
        await decide.mutateAsync({
          id: target.id,
          decision,
          note: note.trim(),
          method: refunded ? method.trim() : undefined,
        });
      }
      toast(refunded ? pt("fin.decide.doneRefunded") : pt("fin.decide.doneDeclined"));
      onClose();
    } catch (err) {
      setFormError(
        isStaleConflict(err) ? `${financeError(err)} ${pt("fin.staleHint")}` : financeError(err),
      );
    }
  };

  const nominal = rupiah(target.amount);
  return (
    <Dialog
      open
      onOpenChange={(o) => (!o ? onClose() : undefined)}
      title={mode === "complete" ? pt("fin.complete.title") : pt("fin.decide.title")}
      description={pt("fin.decide.body", {
        nama: target.participant_name,
        nominal,
        alasan: refundReasonLabel(target.reason, target.reason_label),
      })}
      size="form"
    >
      <div className="flex flex-col gap-4">
        {formError ? <FormError>{formError}</FormError> : null}
        {mode === "decide" ? (
          <fieldset
            className="flex flex-col gap-2"
            aria-describedby={errors.decision ? "decision-error" : undefined}
          >
            <legend className="mb-1.5 text-sm font-bold">{pt("fin.decide.decision")}</legend>
            {(
              [
                ["refunded", pt("fin.decide.refunded"), pt("fin.decide.refundedHelp")],
                ["not_refunded", pt("fin.decide.notRefunded"), pt("fin.decide.notRefundedHelp")],
              ] as const
            ).map(([value, label, help]) => (
              <label
                key={value}
                className="flex min-h-11 cursor-pointer items-start gap-3 rounded-2xl border border-border p-3 has-checked:border-primary has-checked:bg-accent"
              >
                <input
                  type="radio"
                  name="refund-decision"
                  value={value}
                  checked={decision === value}
                  onChange={() => setDecision(value)}
                  className="mt-1 size-5 shrink-0 accent-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                />
                <span className="flex flex-col">
                  <span className="font-bold">{label}</span>
                  <span className="text-sm text-muted-foreground">{help}</span>
                </span>
              </label>
            ))}
            {errors.decision ? (
              <p id="decision-error" className="text-sm text-destructive">
                {errors.decision}
              </p>
            ) : null}
          </fieldset>
        ) : null}
        {refunded ? (
          <Field
            label={pt("fin.decide.method")}
            help={pt("fin.decide.methodHelp", { max: METHOD_MAX })}
            error={errors.method}
          >
            {(p) => (
              <Input
                {...p}
                value={method}
                maxLength={METHOD_MAX}
                onChange={(e) => setMethod(e.target.value)}
              />
            )}
          </Field>
        ) : null}
        {decision ? (
          <NoteField
            label={decision === "not_refunded" ? pt("fin.decide.reason") : pt("fin.decide.note")}
            help={
              decision === "not_refunded" ? pt("fin.decide.reasonHelp") : pt("fin.decide.noteHelp")
            }
            value={note}
            onChange={setNote}
            error={errors.note}
          />
        ) : null}
        <DialogFooter>
          <Button variant="secondary" onClick={onClose}>
            {pt("fin.cancel")}
          </Button>
          <Button variant="teal" onClick={() => void submit()} loading={pending}>
            {mode === "complete" ? pt("fin.complete.submit") : pt("fin.decide.submit")}
          </Button>
        </DialogFooter>
      </div>
    </Dialog>
  );
}

/** Kasus refund: kebijakan tanpa refund + tiga pengecualian yang diputuskan panitia. */
export default function Refunds() {
  usePageTitle(pt("fin.refunds.title"));
  const orgId = useOrgId();
  const [status, setStatus] = useState<RefundStatusFilter>("pending");
  const cases = useRefundCases(orgId, status);
  const pendingCount = useRefundCount(orgId, "pending");
  const canFinance = useOrgRole(orgId).can("finance");
  const [target, setTarget] = useState<{ row: RefundCase; mode: Mode } | null>(null);
  const rows = cases.data?.pages.flatMap((p) => p.items) ?? [];
  const total = cases.data?.pages[0]?.pagination?.total;

  const columns: Column<RefundCase>[] = [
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
        </div>
      ),
    },
    {
      key: "case",
      header: pt("fin.col.case"),
      cell: (r) => (
        <div className="flex flex-col gap-1">
          <span className="font-bold">{refundReasonLabel(r.reason, r.reason_label)}</span>
          <span className="text-sm">{r.event_title}</span>
          {r.reason_note ? (
            <span className="text-sm text-muted-foreground">
              {pt("fin.refunds.reasonNote", { catatan: r.reason_note })}
            </span>
          ) : null}
          {r.registration_status === "confirmed" ? (
            <span className="flex items-start gap-1 text-sm text-muted-foreground">
              <InfoIcon aria-hidden="true" weight="bold" className="mt-0.5 size-4 shrink-0" />
              {pt("fin.refunds.stillHoldsTicket")}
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
            { label: pt("fin.refunds.caseAmount"), value: rupiah(r.amount), strong: true },
            ...(typeof r.payment_total_idr === "number"
              ? [{ label: pt("fin.refunds.paidTotal"), value: rupiah(r.payment_total_idr) }]
              : []),
            ...(typeof r.fee_customer_idr === "number"
              ? [{ label: pt("fin.refunds.feeCustomer"), value: rupiah(r.fee_customer_idr) }]
              : []),
            ...(typeof r.fee_merchant_idr === "number"
              ? [{ label: pt("fin.refunds.feeMerchant"), value: rupiah(r.fee_merchant_idr) }]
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
          <span>{paymentMethodLabel(r.payment_method)}</span>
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
      key: "status",
      header: pt("fin.col.status"),
      cell: (r) => {
        const decidedAt = r.decided_at ?? r.completed_at;
        return (
          <div className="flex flex-col items-start gap-1 text-sm">
            <StatusPill view={refundStatusView(r.status, r.status_label)} />
            {decidedAt && r.status !== "pending" ? (
              <span className="text-muted-foreground">
                {pt("fin.refunds.decidedAt", { waktu: formatDateTime(decidedAt) })}
              </span>
            ) : null}
            {r.status === "completed" && r.method ? (
              <span>{pt("fin.refunds.method", { metode: r.method })}</span>
            ) : null}
            {r.note ? (
              <span className="text-muted-foreground">
                {r.status === "declined"
                  ? pt("fin.refunds.declineReason", { alasan: r.note })
                  : pt("fin.refunds.note", { catatan: r.note })}
              </span>
            ) : null}
          </div>
        );
      },
    },
    {
      key: "actions",
      header: pt("fin.col.actions"),
      cell: (r) => (
        <div className="flex flex-col items-start gap-1">
          {canFinance && r.status === "pending" ? (
            <Button
              size="sm"
              variant="outline"
              className={tableButtonClass}
              onClick={() => setTarget({ row: r, mode: "decide" })}
            >
              <GavelIcon aria-hidden="true" />
              {pt("fin.decide.open")}
            </Button>
          ) : null}
          {canFinance && r.status === "declined" ? (
            <Button
              size="sm"
              variant="outline"
              className={tableButtonClass}
              onClick={() => setTarget({ row: r, mode: "complete" })}
            >
              <CheckIcon aria-hidden="true" />
              {pt("fin.complete.open")}
            </Button>
          ) : null}
          {canFinance ? (
            <Link
              to={panelPath(orgId, `pembayaran/${r.payment_id}/kuitansi`)}
              className={tableLinkClass}
              aria-label={pt("fin.receipt.linkFor", { nama: r.participant_name })}
            >
              <ReceiptIcon aria-hidden="true" weight="bold" className="size-4" />
              {pt("fin.receipt.link")}
            </Link>
          ) : (
            <span className="text-sm text-muted-foreground">-</span>
          )}
        </div>
      ),
    },
  ];

  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={pt("fin.refunds.title")} lead={pt("fin.refunds.lead")} />
      <RoleNotice orgId={orgId} action="finance" />
      <Alert tone="info" icon={InfoIcon} title={pt("fin.policy.title")}>
        <p>{pt("fin.policy.body")}</p>
        <p className="mt-1">{pt("fin.policy.tripay")}</p>
        <Link
          to="/kebijakan-refund"
          className="mt-1 inline-flex min-h-11 items-center font-bold text-primary underline underline-offset-[3px] hover:text-primary-hover"
        >
          {pt("fin.policy.link")}
        </Link>
      </Alert>
      <SegmentTabs
        label={pt("fin.refunds.title")}
        value={status}
        onChange={setStatus}
        options={[
          { value: "pending", label: pt("fin.tab.pending"), count: pendingCount.data ?? null },
          { value: "completed", label: pt("fin.tab.completed") },
          { value: "declined", label: pt("fin.tab.declined") },
        ]}
      />
      {cases.isPending ? (
        <LoadingBlock rows={2} />
      ) : cases.isError ? (
        <ErrorState error={cases.error} onRetry={() => void cases.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState icon={ArrowUUpLeftIcon} body={pt(`fin.refunds.empty.${status}`)} />
      ) : (
        <>
          {typeof total === "number" ? (
            <p className="text-sm text-muted-foreground" aria-live="polite">
              {pt("fin.refunds.total", { n: total })}
            </p>
          ) : null}
          <DataTable
            caption={pt("fin.refunds.title")}
            columns={columns}
            rows={rows}
            rowKey={(r) => r.id}
          />
          {cases.hasNextPage ? (
            <Button
              variant="secondary"
              className="w-fit"
              loading={cases.isFetchingNextPage}
              onClick={() => void cases.fetchNextPage()}
            >
              {pt("common.loadMore")}
            </Button>
          ) : null}
        </>
      )}
      {target ? (
        <DecisionDialog
          key={target.row.id + target.mode}
          orgId={orgId}
          target={target.row}
          mode={target.mode}
          onClose={() => setTarget(null)}
        />
      ) : null}
    </div>
  );
}
