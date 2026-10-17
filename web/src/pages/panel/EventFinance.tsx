import {
  DownloadSimpleIcon,
  FlaskIcon,
  HandCoinsIcon,
  InfoIcon,
  ReceiptIcon,
  VaultIcon,
  WalletIcon,
} from "@phosphor-icons/react";
import { useState } from "react";
import { Link, useParams } from "react-router";
import { KpiCard } from "@/components/KpiCard";
import { Alert, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import { exportPayments, useFinanceSummary } from "@/features/panel/finance/api";
import { KeyValues } from "@/features/panel/finance/components";
import { financeError, fundsSourceLabel, rupiah } from "@/features/panel/finance/format";
import type { FinanceSummaryEntry } from "@/features/panel/finance/types";
import { entryMethodLabel } from "@/features/panel/format";
import { RoleNotice } from "@/features/panel/RoleNotice";
import { Card, Section, textLinkClass } from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { formatDateTime, formatNumber } from "@/lib/idfmt";
import { cn } from "@/lib/utils";
import { panelPath, useOrgId } from "@/pages/panel/guard";

function EntryList({ title, entries }: { title: string; entries: FinanceSummaryEntry[] }) {
  return (
    <Card title={title} as="h3">
      {entries.length === 0 ? (
        <p className="text-sm text-muted-foreground">{pt("fin.event.noEntries")}</p>
      ) : (
        <ul className="flex flex-col divide-y divide-border">
          {entries.map((e) => (
            <li
              key={e.id}
              className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-2"
            >
              <span
                className={cn(
                  "min-w-0 wrap-break-word",
                  e.reversed && "text-muted-foreground line-through",
                )}
              >
                {e.description}
                <span className="block text-sm text-muted-foreground no-underline">
                  {formatDateTime(e.occurred_at)}
                  {e.funds_source ? `, ${fundsSourceLabel(e.funds_source)}` : ""}
                  {e.reversed ? `, ${pt("fin.event.reversed")}` : ""}
                </span>
              </span>
              <span
                className={cn(
                  "font-bold tabular-nums whitespace-nowrap",
                  e.reversed && "text-muted-foreground line-through",
                )}
              >
                {rupiah(e.amount_idr)}
              </span>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

/**
 * Tab Keuangan event: ringkasan peserta + keuangan dari satu snapshot server, lalu ekspor laporan
 * pembayaran. h2 karena h1 halaman adalah judul event (EventLayout).
 */
export default function EventFinance() {
  const orgId = useOrgId();
  const eventId = useParams().eventId ?? "";
  const summary = useFinanceSummary(orgId, eventId);
  const [exporting, setExporting] = useState<"" | "csv" | "json">("");
  const canExport = useOrgRole(orgId).can("finance");

  const runExport = async (format: "csv" | "json") => {
    setExporting(format);
    try {
      await exportPayments(orgId, eventId, format);
      toast(format === "csv" ? pt("fin.event.exportedCsv") : pt("fin.event.exportedJson"));
    } catch (err) {
      toast(financeError(err), "danger");
    } finally {
      setExporting("");
    }
  };

  const exportActions = (
    <>
      <Button
        variant="outline"
        size="sm"
        loading={exporting === "csv"}
        onClick={() => void runExport("csv")}
      >
        <DownloadSimpleIcon aria-hidden="true" weight="bold" />
        {pt("fin.event.exportCsv")}
      </Button>
      <Button
        variant="secondary"
        size="sm"
        loading={exporting === "json"}
        onClick={() => void runExport("json")}
      >
        <DownloadSimpleIcon aria-hidden="true" weight="bold" />
        {pt("fin.event.exportJson")}
      </Button>
    </>
  );

  return (
    <Section title={pt("eventFinance.title")} actions={canExport ? exportActions : undefined}>
      {canExport ? (
        <p className="max-w-[68ch] text-sm text-muted-foreground">{pt("fin.event.exportHelp")}</p>
      ) : (
        <RoleNotice orgId={orgId} action="finance" />
      )}
      {summary.isPending ? (
        <LoadingBlock rows={3} />
      ) : summary.isError ? (
        <ErrorState error={summary.error} onRetry={() => void summary.refetch()} />
      ) : (
        (() => {
          const s = summary.data;
          const f = s.finance;
          const p = s.participants;
          const methods = Object.entries(p.attended_by_method ?? {});
          return (
            <div className="flex flex-col gap-6">
              {s.payment_mode === "sandbox" ? (
                <Alert tone="warning" icon={FlaskIcon} title={pt("fin.mode.sandbox.title")}>
                  {pt("fin.mode.sandbox.body")}
                </Alert>
              ) : null}
              <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
                <KpiCard
                  label={pt("fin.event.ticketIncome")}
                  value={f.ticket_income_idr}
                  icon={ReceiptIcon}
                  format={rupiah}
                />
                <KpiCard
                  label={pt("fin.event.sponsor")}
                  value={f.sponsor_idr}
                  icon={HandCoinsIcon}
                  format={rupiah}
                />
                <KpiCard
                  label={pt("fin.event.expense")}
                  value={f.expense_idr}
                  icon={WalletIcon}
                  format={rupiah}
                />
                <KpiCard
                  label={pt("fin.event.balance")}
                  value={f.balance_idr}
                  icon={VaultIcon}
                  format={rupiah}
                  variant="ink"
                />
              </div>
              <div className="grid gap-4 lg:grid-cols-2">
                <Card title={pt("fin.event.financeDetail")} as="h3">
                  <KeyValues
                    rows={[
                      {
                        label: pt("fin.event.incomeOnline"),
                        value: rupiah(f.ticket_income_online_idr),
                      },
                      {
                        label: pt("fin.event.incomeManual"),
                        value: rupiah(f.ticket_income_manual_idr),
                      },
                      {
                        label: pt("fin.event.incomeSandbox"),
                        value: rupiah(f.ticket_income_sandbox_idr),
                      },
                      { label: pt("fin.event.customerFee"), value: rupiah(f.customer_fee_idr) },
                      { label: pt("fin.event.tripayFee"), value: rupiah(f.fee_idr) },
                      { label: pt("fin.event.refunded"), value: rupiah(f.refund_idr) },
                      { label: pt("fin.event.net"), value: rupiah(f.net_idr), strong: true },
                      { label: pt("fin.event.payout"), value: rupiah(f.payout_idr) },
                      {
                        label: pt("fin.event.balance"),
                        value: rupiah(f.balance_idr),
                        strong: true,
                      },
                    ]}
                  />
                  {f.refund_pending_count > 0 || f.refund_declined_count > 0 ? (
                    <div className="flex flex-col gap-1 rounded-2xl bg-muted p-3 text-sm">
                      {f.refund_pending_count > 0 ? (
                        <p>
                          {pt("fin.event.pendingCases", {
                            n: f.refund_pending_count,
                            nominal: rupiah(f.refund_pending_idr),
                          })}
                        </p>
                      ) : null}
                      {f.refund_declined_count > 0 ? (
                        <p>{pt("fin.event.declinedCases", { n: f.refund_declined_count })}</p>
                      ) : null}
                      <Link to={panelPath(orgId, "refund")} className={textLinkClass}>
                        {pt("fin.event.openCases")}
                      </Link>
                    </div>
                  ) : null}
                </Card>
                <Card title={pt("fin.event.participants")} as="h3">
                  <KeyValues
                    rows={[
                      {
                        label: pt("fin.event.registrations"),
                        value: formatNumber(p.registrations),
                      },
                      {
                        label: pt("fin.event.confirmed"),
                        value: formatNumber(p.confirmed),
                        strong: true,
                      },
                      {
                        label: pt("fin.event.pendingPayment"),
                        value: formatNumber(p.pending_payment),
                      },
                      { label: pt("fin.event.paidOnline"), value: formatNumber(p.paid_online) },
                      { label: pt("fin.event.paidManual"), value: formatNumber(p.paid_manual) },
                      { label: pt("fin.event.paidSandbox"), value: formatNumber(p.paid_sandbox) },
                      { label: pt("fin.event.free"), value: formatNumber(p.free) },
                      {
                        label: pt("fin.event.cancelledExpired"),
                        value: formatNumber(p.cancelled + p.expired),
                      },
                      {
                        label: pt("fin.event.attended"),
                        value: formatNumber(p.attended),
                        strong: true,
                      },
                      ...methods.map(([m, n]) => ({
                        label: pt("fin.event.attendedBy", { metode: entryMethodLabel(m) }),
                        value: formatNumber(n),
                      })),
                      {
                        label: pt("fin.event.certIssued"),
                        value: formatNumber(p.certificates_issued),
                      },
                      {
                        label: pt("fin.event.certRevoked"),
                        value: formatNumber(p.certificates_revoked),
                      },
                    ]}
                  />
                </Card>
              </div>
              {s.notes.length > 0 ? (
                <Alert tone="info" icon={InfoIcon} title={pt("fin.event.notes")}>
                  <ul className="list-disc pl-5">
                    {s.notes.map((n) => (
                      <li key={n}>{n}</li>
                    ))}
                  </ul>
                </Alert>
              ) : null}
              <div className="grid gap-4 lg:grid-cols-3">
                <EntryList title={pt("fin.event.sponsors")} entries={s.sponsors} />
                <EntryList title={pt("fin.event.expenses")} entries={s.expenses} />
                <EntryList title={pt("fin.event.payouts")} entries={s.payouts} />
              </div>
              <p className="text-sm text-muted-foreground">
                {pt("fin.generatedAt", { waktu: formatDateTime(s.generated_at) })}
              </p>
            </div>
          );
        })()
      )}
    </Section>
  );
}
