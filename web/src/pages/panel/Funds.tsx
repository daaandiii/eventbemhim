import {
  ArrowCounterClockwiseIcon,
  BankIcon,
  CheckCircleIcon,
  DownloadSimpleIcon,
  FlaskIcon,
  HandCoinsIcon,
  LockSimpleIcon,
  PlusIcon,
  ReceiptIcon,
  WalletIcon,
  WarningCircleIcon,
} from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { KpiCard } from "@/components/KpiCard";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { DemoChip } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogFooter } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import {
  exportLedger,
  useAddLedgerEntry,
  useLedger,
  useOrgEvents,
  usePanelMe,
} from "@/features/panel/api";
import { ToneBadge } from "@/features/panel/components";
import { useReconciliation, useRecordPayout, useReverseEntry } from "@/features/panel/finance/api";
import { KeyValues, NoteField } from "@/features/panel/finance/components";
import {
  canReverse,
  countChars,
  financeError,
  financeKindLabel,
  fundsSourceLabel,
  NOTE_MAX,
} from "@/features/panel/finance/format";
import type { FinanceLedgerEntry, FundsSource } from "@/features/panel/finance/types";
import { RoleNotice } from "@/features/panel/RoleNotice";
import type { OrgEvent } from "@/features/panel/types";
import {
  Card,
  FormError,
  fieldLabelClass,
  PageHeader,
  selectClass,
  tableButtonClass,
} from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { datetimeLocalToIso, formatDateTime, formatNumber, formatRupiah } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { useOrgId } from "@/pages/panel/guard";

/** Batas nominal per entri sesuai server (422 INVALID_AMOUNT di atasnya). */
const AMOUNT_MAX = 1_000_000_000;

type Kind = "sponsor" | "expense" | "payout";

/** Rupiah untuk buku kas: nol tetap "Rp0", bukan "Gratis". */
const rupiah = (n: number) => formatRupiah(n, { zeroAsFree: false });

function submitLabel(kind: Kind): string {
  if (kind === "payout") return pt("fin.payout.submit");
  return kind === "sponsor" ? pt("funds.addSponsor") : pt("funds.addExpense");
}

function EntryForm({
  orgId,
  kind,
  events,
  onDone,
}: {
  orgId: string;
  kind: Kind;
  events: OrgEvent[];
  onDone: () => void;
}) {
  const addSponsor = useAddLedgerEntry(orgId, "sponsor");
  const addExpense = useAddLedgerEntry(orgId, "expense");
  const payout = useRecordPayout(orgId);
  const pending =
    kind === "payout"
      ? payout.isPending
      : kind === "sponsor"
        ? addSponsor.isPending
        : addExpense.isPending;
  const [amount, setAmount] = useState("");
  const [desc, setDesc] = useState("");
  const [eventId, setEventId] = useState("");
  const [date, setDate] = useState("");
  const [source, setSource] = useState<FundsSource>("merchant");
  const [errors, setErrors] = useState<{ amount?: string; desc?: string }>({});
  const [formError, setFormError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const n = Number(amount);
    const errs: typeof errors = {};
    if (!Number.isInteger(n) || n <= 0) errs.amount = pt("funds.amountInvalid");
    else if (n > AMOUNT_MAX) errs.amount = pt("fin.funds.amountMax");
    if (!desc.trim() || countChars(desc.trim()) > 300) errs.desc = pt("funds.descHelp");
    setErrors(errs);
    setFormError("");
    if (Object.keys(errs).length > 0) return;
    const base = {
      amount: n,
      description: desc.trim(),
      event_id: eventId || undefined,
      occurred_at: date ? datetimeLocalToIso(date) : undefined,
    };
    try {
      if (kind === "payout") {
        await payout.mutateAsync({ ...base, funds_source: source });
        toast(pt("fin.payout.saved"));
      } else {
        await (kind === "sponsor" ? addSponsor : addExpense).mutateAsync(base);
        toast(pt("funds.saved"));
      }
      onDone();
    } catch (err) {
      setFormError(financeError(err));
    }
  };
  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-4">
      {formError ? <FormError>{formError}</FormError> : null}
      {kind === "payout" ? (
        <p className="text-sm text-muted-foreground">{pt("fin.payout.lead")}</p>
      ) : null}
      <Field label={pt("funds.amount")} error={errors.amount}>
        {(p) => (
          <Input
            {...p}
            type="number"
            min={1}
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
          />
        )}
      </Field>
      <Field
        label={pt("funds.desc")}
        help={kind === "payout" ? pt("fin.payout.descHelp") : pt("funds.descHelp")}
        error={errors.desc}
      >
        {(p) => (
          <Input {...p} value={desc} maxLength={300} onChange={(e) => setDesc(e.target.value)} />
        )}
      </Field>
      {kind === "payout" ? (
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1.5 text-sm font-bold">{pt("fin.payout.source")}</legend>
          {(
            [
              ["merchant", pt("fin.source.merchant"), pt("fin.payout.sourceMerchantHelp")],
              ["manual", pt("fin.source.manual"), pt("fin.payout.sourceManualHelp")],
            ] as const
          ).map(([value, label, help]) => (
            <label
              key={value}
              className="flex min-h-11 cursor-pointer items-start gap-3 rounded-2xl border border-border p-3 has-checked:border-primary has-checked:bg-accent"
            >
              <input
                type="radio"
                name="funds-source"
                value={value}
                checked={source === value}
                onChange={() => setSource(value)}
                className="mt-1 size-5 shrink-0 accent-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              />
              <span className="flex flex-col">
                <span className="font-bold">{label}</span>
                <span className="text-sm text-muted-foreground">{help}</span>
              </span>
            </label>
          ))}
        </fieldset>
      ) : null}
      <Field label={pt("funds.event")} optional>
        {(p) => (
          <select
            {...p}
            value={eventId}
            onChange={(e) => setEventId(e.target.value)}
            className={selectClass}
          >
            <option value="">{pt("funds.eventNone")}</option>
            {events.map((ev) => (
              <option key={ev.id} value={ev.id}>
                {ev.title}
              </option>
            ))}
          </select>
        )}
      </Field>
      <Field label={pt("funds.date")} optional help={pt("event.form.tzHelp")}>
        {(p) => (
          <Input
            {...p}
            type="datetime-local"
            value={date}
            onChange={(e) => setDate(e.target.value)}
          />
        )}
      </Field>
      <div className="flex flex-col-reverse gap-3 pt-2 sm:flex-row sm:justify-end">
        <Button type="button" variant="secondary" onClick={onDone}>
          {pt("common.back")}
        </Button>
        <Button type="submit" loading={pending}>
          {submitLabel(kind)}
        </Button>
      </div>
    </form>
  );
}

function ReverseDialog({
  orgId,
  entry,
  onClose,
}: {
  orgId: string;
  entry: FinanceLedgerEntry;
  onClose: () => void;
}) {
  const reverse = useReverseEntry(orgId);
  const [note, setNote] = useState("");
  const [error, setError] = useState("");
  const [formError, setFormError] = useState("");
  const submit = async () => {
    const trimmed = note.trim();
    if (!trimmed) return setError(pt("fin.reverse.noteRequired"));
    if (countChars(trimmed) > NOTE_MAX) return setError(pt("fin.note.tooLong"));
    setError("");
    setFormError("");
    try {
      await reverse.mutateAsync({ id: entry.id, note: trimmed });
      toast(pt("fin.reverse.done"));
      onClose();
    } catch (err) {
      setFormError(financeError(err));
    }
  };
  return (
    <Dialog
      open
      onOpenChange={(o) => (!o ? onClose() : undefined)}
      title={pt("fin.reverse.title")}
      description={pt("fin.reverse.body", {
        keterangan: entry.description,
        nominal: rupiah(entry.amount),
      })}
      size="form"
    >
      <div className="flex flex-col gap-4">
        {formError ? <FormError>{formError}</FormError> : null}
        <NoteField
          label={pt("fin.reverse.note")}
          help={pt("fin.reverse.noteHelp")}
          value={note}
          onChange={setNote}
          error={error || undefined}
        />
        <DialogFooter>
          <Button variant="secondary" onClick={onClose}>
            {pt("fin.cancel")}
          </Button>
          <Button
            variant="destructive-solid"
            onClick={() => void submit()}
            loading={reverse.isPending}
          >
            {pt("fin.reverse.submit")}
          </Button>
        </DialogFooter>
      </div>
    </Dialog>
  );
}

/** Rekonsiliasi org: dana yang semestinya belum disetor + pemeriksaan konsistensi buku kas. */
function ReconciliationCard({ orgId }: { orgId: string }) {
  const rec = useReconciliation(orgId);
  return (
    <Card
      title={pt("fin.rec.title")}
      meta={
        rec.data
          ? pt("fin.generatedAt", { waktu: formatDateTime(rec.data.generated_at) })
          : undefined
      }
    >
      {rec.isPending ? (
        <LoadingBlock rows={1} />
      ) : rec.isError ? (
        <ErrorState error={rec.error} onRetry={() => void rec.refetch()} />
      ) : (
        <div className="flex flex-col gap-4">
          {rec.data.payment_mode === "sandbox" ? (
            <Alert tone="warning" icon={FlaskIcon} title={pt("fin.mode.sandbox.title")}>
              {pt("fin.mode.sandbox.body")}
            </Alert>
          ) : null}
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <KpiCard
              label={pt("fin.rec.heldMerchant")}
              value={rec.data.held.merchant_idr}
              icon={BankIcon}
              format={rupiah}
              context={pt("fin.rec.heldMerchantHelp")}
            />
            <KpiCard
              label={pt("fin.rec.heldManual")}
              value={rec.data.held.manual_idr}
              icon={HandCoinsIcon}
              format={rupiah}
              context={pt("fin.rec.heldManualHelp")}
            />
          </div>
          <div className="grid gap-4 md:grid-cols-2">
            <KeyValues
              rows={[
                {
                  label: pt("fin.rec.online", { n: formatNumber(rec.data.online.count) }),
                  value: rupiah(rec.data.online.received_idr),
                },
                {
                  label: pt("fin.rec.manualCash", { n: formatNumber(rec.data.manual.count) }),
                  value: rupiah(rec.data.manual.cash_idr),
                },
                {
                  label: pt("fin.rec.manualTransfer"),
                  value: rupiah(rec.data.manual.transfer_idr),
                },
                {
                  label: pt("fin.rec.sandbox", { n: formatNumber(rec.data.sandbox.count) }),
                  value: rupiah(rec.data.sandbox.price_idr),
                },
              ]}
            />
            <KeyValues
              rows={[
                {
                  label: pt("fin.rec.payoutMerchant"),
                  value: rupiah(rec.data.payouts.merchant_idr),
                },
                { label: pt("fin.rec.payoutManual"), value: rupiah(rec.data.payouts.manual_idr) },
                {
                  label: pt("fin.rec.refundsDone"),
                  value: rupiah(
                    rec.data.refunds.completed_online_idr + rec.data.refunds.completed_manual_idr,
                  ),
                },
                {
                  label: pt("fin.rec.refundsPending", {
                    n: formatNumber(rec.data.refunds.pending_count),
                  }),
                  value: rupiah(rec.data.refunds.pending_idr),
                },
              ]}
            />
          </div>
          <div className="flex flex-col gap-2">
            <h3 className="text-sm font-bold">{pt("fin.rec.checks")}</h3>
            <ul className="flex flex-col gap-2">
              {rec.data.checks.map((c) => (
                <li key={c.code} className="flex flex-col items-start gap-1 sm:flex-row sm:gap-3">
                  <ToneBadge
                    tone={c.ok ? "success" : "warning"}
                    icon={c.ok ? CheckCircleIcon : WarningCircleIcon}
                    label={c.ok ? pt("fin.rec.ok") : pt("fin.rec.notOk")}
                    size="sm"
                    className="shrink-0"
                  />
                  <span className="text-sm">{c.detail}</span>
                </li>
              ))}
            </ul>
          </div>
        </div>
      )}
    </Card>
  );
}

/** Dana & sponsor: ringkasan buku kas, entri manual, setoran ke bendahara, rekonsiliasi, ekspor. */
export default function Funds() {
  usePageTitle(pt("funds.title"));
  const orgId = useOrgId();
  const me = usePanelMe();
  const demo = Boolean(me.data?.is_demo);
  const canFinance = useOrgRole(orgId).can("finance");
  const events = useOrgEvents(orgId);
  const [eventId, setEventId] = useState("");
  const ledger = useLedger(orgId, eventId);
  const [kind, setKind] = useState<Kind | null>(null);
  const [reverseTarget, setReverseTarget] = useState<FinanceLedgerEntry | null>(null);
  const [exporting, setExporting] = useState(false);
  const rows: FinanceLedgerEntry[] = ledger.data?.pages.flatMap((p) => p.items) ?? [];
  const summary = ledger.data?.pages[0]?.summary;

  const columns: Column<FinanceLedgerEntry>[] = [
    {
      key: "date",
      header: pt("funds.col.date"),
      cell: (r) => `${formatDateTime(r.occurred_at)}`,
    },
    {
      key: "desc",
      header: pt("funds.col.desc"),
      primary: true,
      cell: (r) => <span className="font-bold">{r.description}</span>,
    },
    {
      key: "kind",
      header: pt("funds.col.kind"),
      cell: (r) => (
        <span className="flex flex-col">
          <span>
            {financeKindLabel(r.kind, Boolean(r.reverses_entry_id))}
            {r.reversed_by ? ` (${pt("funds.reversed")})` : ""}
          </span>
          {r.funds_source ? (
            <span className="text-sm text-muted-foreground">
              {pt("fin.ledger.source", { sumber: fundsSourceLabel(r.funds_source) })}
            </span>
          ) : null}
        </span>
      ),
    },
    { key: "event", header: pt("funds.col.event"), cell: (r) => r.event_title ?? "-" },
    {
      key: "amount",
      header: pt("funds.col.amount"),
      numeric: true,
      // Arah dibawa tanda +/- dan warna; teks hijau tua 7,36:1 dan rust 8,64:1 di putih.
      cell: (r) => (
        <span
          className={cn(
            "font-bold whitespace-nowrap",
            r.direction === "in" ? "text-success" : "text-destructive",
          )}
        >
          {r.direction === "in" ? "+" : "-"}
          {rupiah(r.amount)}
        </span>
      ),
    },
    {
      key: "actions",
      header: pt("fin.col.actions"),
      cell: (r) =>
        canFinance && canReverse(r) ? (
          <Button
            size="sm"
            variant="ghost"
            className={tableButtonClass}
            onClick={() => setReverseTarget(r)}
            aria-label={pt("fin.reverse.openFor", { keterangan: r.description })}
          >
            <ArrowCounterClockwiseIcon aria-hidden="true" />
            {pt("fin.reverse.open")}
          </Button>
        ) : (
          <span className="text-sm text-muted-foreground">-</span>
        ),
    },
  ];

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={pt("funds.title")}
        chip={demo ? <DemoChip /> : null}
        actions={
          canFinance ? (
            <>
              <Button variant="secondary" onClick={() => setKind("sponsor")}>
                <PlusIcon aria-hidden="true" weight="bold" />
                {pt("funds.addSponsor")}
              </Button>
              <Button variant="secondary" onClick={() => setKind("expense")}>
                <PlusIcon aria-hidden="true" weight="bold" />
                {pt("funds.addExpense")}
              </Button>
              <Button variant="secondary" onClick={() => setKind("payout")}>
                <BankIcon aria-hidden="true" weight="bold" />
                {pt("fin.payout.open")}
              </Button>
              <Button
                variant="outline"
                loading={exporting}
                onClick={async () => {
                  setExporting(true);
                  try {
                    await exportLedger(orgId, eventId);
                    toast(pt("funds.exported"));
                  } catch (err) {
                    toast(financeError(err), "danger");
                  } finally {
                    setExporting(false);
                  }
                }}
              >
                <DownloadSimpleIcon aria-hidden="true" weight="bold" />
                {pt("funds.export")}
              </Button>
            </>
          ) : undefined
        }
      />
      <RoleNotice orgId={orgId} action="finance" />
      <label className={cn(fieldLabelClass, "max-w-sm")}>
        {pt("funds.event")}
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
      {summary ? (
        <div className="grid grid-cols-2 gap-4 lg:grid-cols-[1fr_1fr_1.4fr]">
          <KpiCard
            label={pt("funds.in")}
            value={summary.total_in}
            icon={HandCoinsIcon}
            format={rupiah}
          />
          <KpiCard
            label={pt("fin.funds.outWithPayout")}
            value={summary.total_out}
            icon={ReceiptIcon}
            format={rupiah}
          />
          <KpiCard
            label={pt("fin.funds.netUndeposited")}
            value={summary.net}
            icon={WalletIcon}
            format={rupiah}
            variant="ink"
            className="col-span-2 lg:col-span-1"
          />
        </div>
      ) : null}
      <p className="flex items-start gap-2 text-sm text-muted-foreground">
        <LockSimpleIcon aria-hidden="true" weight="bold" className="mt-0.5 size-4 shrink-0" />
        <span>{pt("funds.immutable")}</span>
      </p>
      {ledger.isPending ? (
        <LoadingBlock rows={3} />
      ) : ledger.isError ? (
        <ErrorState error={ledger.error} onRetry={() => void ledger.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState icon={WalletIcon} body={pt("funds.empty")} />
      ) : (
        <>
          <DataTable
            caption={pt("funds.title")}
            columns={columns}
            rows={rows}
            rowKey={(r) => r.id}
          />
          {ledger.hasNextPage ? (
            <Button
              variant="secondary"
              className="w-fit"
              loading={ledger.isFetchingNextPage}
              onClick={() => void ledger.fetchNextPage()}
            >
              {pt("common.loadMore")}
            </Button>
          ) : null}
        </>
      )}
      <ReconciliationCard orgId={orgId} />
      <Dialog
        open={kind !== null}
        onOpenChange={(open) => (!open ? setKind(null) : undefined)}
        title={
          kind === "payout"
            ? pt("fin.payout.title")
            : kind === "expense"
              ? pt("funds.addExpense")
              : pt("funds.addSponsor")
        }
        size="form"
      >
        {kind ? (
          <EntryForm
            key={kind}
            orgId={orgId}
            kind={kind}
            events={events.data?.items ?? []}
            onDone={() => setKind(null)}
          />
        ) : null}
      </Dialog>
      {reverseTarget ? (
        <ReverseDialog
          key={reverseTarget.id}
          orgId={orgId}
          entry={reverseTarget}
          onClose={() => setReverseTarget(null)}
        />
      ) : null}
    </div>
  );
}
