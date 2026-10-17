import {
  DownloadSimpleIcon,
  HandCoinsIcon,
  LockSimpleIcon,
  PlusIcon,
  ReceiptIcon,
  WalletIcon,
} from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { errorMessage } from "@/api/client";
import { KpiCard } from "@/components/KpiCard";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { DemoChip } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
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
import { ledgerKindLabel } from "@/features/panel/format";
import type { LedgerEntry, OrgEvent } from "@/features/panel/types";
import { FormError, fieldLabelClass, PageHeader, selectClass } from "@/features/panel/ui";
import { datetimeLocalToIso, formatDateTime, formatRupiah } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { useOrgId } from "@/pages/panel/guard";

type Kind = "sponsor" | "expense";

/** Rupiah untuk buku kas: nol tetap "Rp0", bukan "Gratis". */
const rupiah = (n: number) => formatRupiah(n, { zeroAsFree: false });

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
  const add = useAddLedgerEntry(orgId, kind);
  const [amount, setAmount] = useState("");
  const [desc, setDesc] = useState("");
  const [eventId, setEventId] = useState("");
  const [date, setDate] = useState("");
  const [errors, setErrors] = useState<{ amount?: string; desc?: string }>({});
  const [formError, setFormError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const n = Number(amount);
    const errs: typeof errors = {};
    if (!Number.isInteger(n) || n <= 0) errs.amount = pt("funds.amountInvalid");
    if (!desc.trim() || desc.trim().length > 300) errs.desc = pt("funds.descHelp");
    setErrors(errs);
    setFormError("");
    if (Object.keys(errs).length > 0) return;
    try {
      await add.mutateAsync({
        amount: n,
        description: desc.trim(),
        event_id: eventId || undefined,
        occurred_at: date ? datetimeLocalToIso(date) : undefined,
      });
      toast(pt("funds.saved"));
      onDone();
    } catch (err) {
      setFormError(errorMessage(err));
    }
  };
  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-4">
      {formError ? <FormError>{formError}</FormError> : null}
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
      <Field label={pt("funds.desc")} help={pt("funds.descHelp")} error={errors.desc}>
        {(p) => (
          <Input {...p} value={desc} maxLength={300} onChange={(e) => setDesc(e.target.value)} />
        )}
      </Field>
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
        <Button type="submit" loading={add.isPending}>
          {kind === "sponsor" ? pt("funds.addSponsor") : pt("funds.addExpense")}
        </Button>
      </div>
    </form>
  );
}

/** Dana & sponsor: ringkasan buku kas, entri manual sponsor/pengeluaran, ekspor CSV. */
export default function Funds() {
  usePageTitle(pt("funds.title"));
  const orgId = useOrgId();
  const me = usePanelMe();
  const demo = Boolean(me.data?.is_demo);
  const events = useOrgEvents(orgId);
  const [eventId, setEventId] = useState("");
  const ledger = useLedger(orgId, eventId);
  const [kind, setKind] = useState<Kind | null>(null);
  const [exporting, setExporting] = useState(false);
  const rows = ledger.data?.pages.flatMap((p) => p.items) ?? [];
  const summary = ledger.data?.pages[0]?.summary;

  const columns: Column<LedgerEntry>[] = [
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
        <span>
          {ledgerKindLabel(r.kind, Boolean(r.reverses_entry_id))}
          {r.reversed_by ? ` (${pt("funds.reversed")})` : ""}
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
  ];

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={pt("funds.title")}
        chip={demo ? <DemoChip /> : null}
        actions={
          <>
            <Button variant="secondary" onClick={() => setKind("sponsor")}>
              <PlusIcon aria-hidden="true" weight="bold" />
              {pt("funds.addSponsor")}
            </Button>
            <Button variant="secondary" onClick={() => setKind("expense")}>
              <PlusIcon aria-hidden="true" weight="bold" />
              {pt("funds.addExpense")}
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
                  toast(errorMessage(err), "danger");
                } finally {
                  setExporting(false);
                }
              }}
            >
              <DownloadSimpleIcon aria-hidden="true" weight="bold" />
              {pt("funds.export")}
            </Button>
          </>
        }
      />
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
            label={pt("funds.out")}
            value={summary.total_out}
            icon={ReceiptIcon}
            format={rupiah}
          />
          <KpiCard
            label={pt("funds.net")}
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
      <Dialog
        open={kind !== null}
        onOpenChange={(open) => (!open ? setKind(null) : undefined)}
        title={kind === "expense" ? pt("funds.addExpense") : pt("funds.addSponsor")}
        size="form"
      >
        {kind ? (
          <EntryForm
            orgId={orgId}
            kind={kind}
            events={events.data?.items ?? []}
            onDone={() => setKind(null)}
          />
        ) : null}
      </Dialog>
    </div>
  );
}
