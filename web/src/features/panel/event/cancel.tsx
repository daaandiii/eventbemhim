import {
  CheckCircleIcon,
  ClockIcon,
  CreditCardIcon,
  type Icon,
  ProhibitIcon,
  TicketIcon,
  UserCheckIcon,
  UsersThreeIcon,
} from "@phosphor-icons/react";
import { useEffect, useId, useState } from "react";
import { Link } from "react-router";
import { Alert, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Checkbox, Field } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import { useOrgEvent } from "@/features/panel/api";
import { useCancelEvent, useCancelInfo } from "@/features/panel/event/api";
import { problemCode, problemText } from "@/features/panel/event/errors";
import type { EventCancelInfo, EventCancelResult } from "@/features/panel/event/types";
import type { OrgEvent } from "@/features/panel/types";
import { FormError, textLinkClass } from "@/features/panel/ui";
import { formatNumber, formatRupiah } from "@/lib/idfmt";
import { cn } from "@/lib/utils";
import { panelPath } from "@/pages/panel/guard";

export const CANCEL_REASON_MIN = 5;
export const CANCEL_REASON_MAX = 500;

/**
 * Panjang alasan seperti normalizeCancelReason (events/cancel.go): CRLF menjadi LF, spasi di tepi
 * dibuang, lalu rune dihitung tanpa merapatkan spasi di tengah.
 */
export function cancelReasonLength(s: string): number {
  return Array.from(s.replace(/\r\n/g, "\n").trim()).length;
}

type ImpactRow = { key: string; icon: Icon; text: string; warn?: boolean };

function impactRows(info: EventCancelInfo): ImpactRow[] {
  const rows: ImpactRow[] = [
    {
      key: "confirmed",
      icon: UsersThreeIcon,
      text: pt("event.cancel2.confirmed", { n: formatNumber(info.confirmed) }),
    },
    {
      key: "pending",
      icon: ClockIcon,
      text: pt("event.cancel2.pending", { n: formatNumber(info.pending_payment) }),
    },
    {
      key: "tickets",
      icon: TicketIcon,
      text: pt("event.cancel2.tickets", { n: formatNumber(info.tickets_active) }),
    },
    {
      key: "attempts",
      icon: CreditCardIcon,
      text: pt("event.cancel2.attempts", { n: formatNumber(info.attempts_active) }),
      warn: info.attempts_active > 0,
    },
    {
      key: "paid",
      icon: CreditCardIcon,
      text: pt("event.cancel2.paid", {
        n: formatNumber(info.paid_payments),
        jumlah: formatRupiah(info.paid_total_idr),
      }),
      warn: info.paid_payments > 0,
    },
    {
      key: "attended",
      icon: UserCheckIcon,
      text: pt("event.cancel2.attended", { n: formatNumber(info.attended) }),
      warn: info.attended > 0,
    },
  ];
  return rows;
}

function CancelResultView({ orgId, result }: { orgId: string; result: EventCancelResult }) {
  const refunds = result.refunds_created ?? 0;
  return (
    <div className="flex flex-col gap-3" role="status">
      <Alert tone="success" icon={CheckCircleIcon} title={pt("event.cancel2.done.title")}>
        <p>
          {pt("event.cancel2.done.regs", {
            n: formatNumber(result.registrations_cancelled ?? 0),
            c: formatNumber(result.confirmed_cancelled ?? 0),
            p: formatNumber(result.pending_cancelled ?? 0),
          })}
        </p>
        <p>{pt("event.cancel2.done.tickets", { n: formatNumber(result.tickets_voided ?? 0) })}</p>
      </Alert>
      {refunds > 0 ? (
        <Alert tone="warning" title={pt("event.cancel2.done.refundsTitle")}>
          <p>
            {pt("event.cancel2.done.refunds", {
              n: formatNumber(refunds),
              jumlah: formatRupiah(result.refund_total_idr ?? 0),
            })}
          </p>
          <Link to={panelPath(orgId, "refund")} className={cn(textLinkClass, "text-sm")}>
            {pt("event.cancel2.done.link", { halaman: pt("nav.refunds") })}
          </Link>
        </Alert>
      ) : (
        <p className="text-sm text-muted-foreground">{pt("event.cancel2.done.noRefunds")}</p>
      )}
    </div>
  );
}

/**
 * Dialog batalkan event beralasan (BL-50): GET cancel untuk dampak, alasan 5 sampai 500
 * karakter, konfirmasi peserta hadir bila diminta, lalu POST cancel. Tiket berbayar tidak bisa
 * di-refund; pembayaran lunas dicatat sebagai pengecualian yang diputuskan panitia.
 */
export function CancelEventDialog({
  open,
  onOpenChange,
  orgId,
  event,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  orgId: string;
  event: OrgEvent;
}) {
  const info = useCancelInfo(orgId, event.id, open);
  const cancel = useCancelEvent(orgId, event.id);
  const eventQuery = useOrgEvent(orgId, event.id);
  const [reason, setReason] = useState("");
  const [reasonError, setReasonError] = useState("");
  const [ack, setAck] = useState(false);
  const [ackError, setAckError] = useState("");
  const [error, setError] = useState("");
  const [busyRetry, setBusyRetry] = useState(false);
  const [result, setResult] = useState<EventCancelResult | null>(null);
  const counterId = useId();

  useEffect(() => {
    if (open) {
      setResult(null);
      return;
    }
    setReason("");
    setReasonError("");
    setAck(false);
    setAckError("");
    setError("");
    setBusyRetry(false);
  }, [open]);

  const data = info.data;
  const needAck = data?.attended_confirmation_required === true;
  const len = cancelReasonLength(reason);

  const submit = async () => {
    setError("");
    let bad = false;
    if (len < CANCEL_REASON_MIN || len > CANCEL_REASON_MAX) {
      setReasonError(pt("event.cancel2.reasonInvalid"));
      bad = true;
    }
    if (needAck && !ack) {
      setAckError(pt("event.cancel2.attendedRequired"));
      bad = true;
    }
    if (bad || !data) return;
    try {
      const res = await cancel.mutateAsync({
        reason: reason.trim(),
        version: data.version ?? event.version,
        confirm_attended: needAck ? ack : undefined,
      });
      setResult(res);
      toast(pt("event.cancel2.toast", { n: formatNumber(res.registrations_cancelled ?? 0) }));
    } catch (err) {
      const code = problemCode(err);
      setBusyRetry(code === "CANCEL_BUSY");
      if (code === "INVALID_CANCEL_REASON") {
        setReasonError(problemText(err));
        return;
      }
      setError(problemText(err));
      if (
        code === "VERSION_CONFLICT" ||
        code === "ATTENDED_CONFIRMATION_REQUIRED" ||
        code === "EVENT_ALREADY_CANCELLED" ||
        code === "EVENT_ALREADY_CLOSED"
      ) {
        void info.refetch();
        void eventQuery.refetch();
      }
    }
  };

  const done = result !== null;
  const canCancel = data ? data.can_cancel !== false : false;

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="form"
      title={pt("event.cancel.title", { event: event.title })}
      description={done ? undefined : pt("event.cancel2.lead")}
      footer={
        done ? (
          <Button variant="secondary" onClick={() => onOpenChange(false)}>
            {t("btn.close")}
          </Button>
        ) : (
          <>
            <Button variant="secondary" onClick={() => onOpenChange(false)}>
              {t("btn.cancel")}
            </Button>
            <Button
              variant="destructive-solid"
              onClick={() => void submit()}
              loading={cancel.isPending}
              loadingText={t("loading.processing")}
              disabled={!data || !canCancel}
            >
              <ProhibitIcon aria-hidden="true" />
              {busyRetry ? t("btn.retry") : pt("event.cancel2.submit")}
            </Button>
          </>
        )
      }
    >
      {result ? (
        <CancelResultView orgId={orgId} result={result} />
      ) : info.isError ? (
        <ErrorState error={info.error} onRetry={() => void info.refetch()} />
      ) : !data ? (
        <LoadingBlock rows={2} />
      ) : (
        <div className="flex flex-col gap-4">
          {data.messages?.length ? (
            <Alert tone={canCancel ? "warning" : "danger"} title={data.messages[0]}>
              {data.messages.length > 1 ? (
                <ul className="list-disc pl-5">
                  {data.messages.slice(1).map((m) => (
                    <li key={m}>{m}</li>
                  ))}
                </ul>
              ) : null}
            </Alert>
          ) : !canCancel ? (
            <Alert tone="danger" title={pt("event.cancel2.cannot")} />
          ) : null}
          <section aria-labelledby={`${counterId}-impact`} className="flex flex-col gap-2">
            <h3 id={`${counterId}-impact`} className="text-base font-bold">
              {pt("event.cancel2.impact")}
            </h3>
            <ul className="grid gap-2 sm:grid-cols-2">
              {impactRows(data).map((row) => (
                <li
                  key={row.key}
                  className={cn(
                    "flex items-center gap-3 rounded-2xl px-3 py-2.5 text-sm",
                    row.warn ? "bg-warning-subtle font-bold text-warning" : "bg-muted",
                  )}
                >
                  <row.icon aria-hidden="true" weight="bold" className="size-5 shrink-0" />
                  <span>{row.text}</span>
                </li>
              ))}
            </ul>
          </section>
          {data.paid_payments > 0 ? (
            <Alert tone="info" title={pt("event.cancel2.refundTitle")}>
              {pt("event.cancel2.refundNote", { halaman: pt("nav.refunds") })}
            </Alert>
          ) : null}
          {canCancel ? (
            <>
              <Field
                label={pt("event.cancel2.reason")}
                error={reasonError}
                help={
                  <>
                    {pt("event.cancel2.reasonHelp")}{" "}
                    <span id={`${counterId}-count`} className="tabular-nums">
                      {pt("event.cancel2.reasonCount", { n: formatNumber(len) })}
                    </span>
                  </>
                }
              >
                {(p) => (
                  <textarea
                    {...p}
                    rows={3}
                    maxLength={CANCEL_REASON_MAX + 50}
                    value={reason}
                    onChange={(e) => {
                      setReason(e.target.value);
                      if (reasonError) setReasonError("");
                    }}
                    className="min-h-24 w-full rounded-md border border-input bg-card px-4 py-3 text-base text-foreground focus-visible:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring aria-invalid:border-2 aria-invalid:border-destructive"
                  />
                )}
              </Field>
              {needAck ? (
                <Checkbox
                  label={pt("event.cancel2.attendedConfirm", { n: formatNumber(data.attended) })}
                  checked={ack}
                  error={ackError}
                  onChange={(e) => {
                    setAck(e.target.checked);
                    if (e.target.checked) setAckError("");
                  }}
                />
              ) : null}
            </>
          ) : null}
          {error ? <FormError>{error}</FormError> : null}
        </div>
      )}
    </Dialog>
  );
}
