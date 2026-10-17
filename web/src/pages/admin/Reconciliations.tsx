import {
  ArrowsClockwiseIcon,
  CheckCircleIcon,
  type Icon,
  InfoIcon,
  MinusCircleIcon,
  PlayIcon,
  QuestionIcon,
  WarningCircleIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { ApiError, errorMessage } from "@/api/client";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { type BadgeTone, StatusBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { type CopyKey, t } from "@/copy/id";
import { cardTitleClass, Disclosure, PageHeader, sectionTitleClass } from "@/features/panel/ui";
import { formatDateTime, formatNumber, formatRelative, formatRupiah } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import {
  adminKeys,
  type Reconciliation,
  type ReconciliationItem,
  useReconciliations,
  useRunReconciliation,
} from "@/pages/admin/api";

const statusViews: Record<string, { tone: BadgeTone; icon: Icon; key: CopyKey }> = {
  ok: { tone: "success", icon: CheckCircleIcon, key: "admin.recon.status.ok" },
  differences: { tone: "warning", icon: WarningCircleIcon, key: "admin.recon.status.differences" },
  partial: { tone: "warning", icon: MinusCircleIcon, key: "admin.recon.status.partial" },
  failed: { tone: "danger", icon: XCircleIcon, key: "admin.recon.status.failed" },
};

/** Status rekonsiliasi: ikon + label (status_label server bila ada); tak dikenal netral. */
export function reconStatusView(
  status: string,
  serverLabel?: string,
): { tone: BadgeTone; icon: Icon; label: string } {
  const v = statusViews[status];
  if (!v) return { tone: "neutral", icon: QuestionIcon, label: serverLabel || status };
  return { tone: v.tone, icon: v.icon, label: serverLabel || t(v.key) };
}

/** Validasi rentang hari tombol "jalankan sekarang" (backend: 1 sampai 14). */
export function validDays(raw: string): number | null {
  if (!/^\d{1,2}$/.test(raw.trim())) return null;
  const n = Number(raw);
  return n >= 1 && n <= 14 ? n : null;
}

const actionKeys: Record<string, CopyKey> = {
  applied: "admin.recon.action.applied",
  flagged: "admin.recon.action.flagged",
  held: "admin.recon.action.held",
  reported: "admin.recon.action.reported",
};

const itemColumns: Column<ReconciliationItem>[] = [
  {
    key: "kind",
    header: t("admin.recon.col.kind"),
    primary: true,
    cell: (i) => (
      <span className="inline-flex flex-wrap items-center gap-2">
        <span className="font-semibold">{i.kind_label || i.kind}</span>
        <StatusBadge
          size="sm"
          tone={i.severity === "difference" ? "warning" : "neutral"}
          icon={i.severity === "difference" ? WarningCircleIcon : InfoIcon}
          label={
            i.severity === "difference"
              ? t("admin.recon.severity.difference")
              : i.severity === "info"
                ? t("admin.recon.severity.info")
                : i.severity
          }
        />
      </span>
    ),
  },
  {
    key: "action",
    header: t("admin.recon.col.action"),
    cell: (i) => (actionKeys[i.action] ? t(actionKeys[i.action] as CopyKey) : i.action),
  },
  {
    key: "ref",
    header: t("admin.recon.col.ref"),
    cell: (i) => (
      <span className="flex flex-col font-mono text-[13px] break-all">
        <span>{i.merchant_ref || "-"}</span>
        {i.reference ? <span className="text-muted-foreground">{i.reference}</span> : null}
      </span>
    ),
  },
  {
    key: "detail",
    header: t("admin.recon.col.detail"),
    cell: (i) => {
      const parts: string[] = [];
      if (i.local_status || i.provider_status) {
        parts.push(`${i.local_status ?? "-"} / ${i.provider_status ?? "-"}`);
      }
      if (typeof i.local_total_idr === "number" || typeof i.provider_total_idr === "number") {
        parts.push(
          `${typeof i.local_total_idr === "number" ? formatRupiah(i.local_total_idr) : "-"} / ${
            typeof i.provider_total_idr === "number" ? formatRupiah(i.provider_total_idr) : "-"
          }`,
        );
      }
      return (
        <span className="flex flex-col gap-0.5">
          {i.detail ? <span>{i.detail}</span> : null}
          {parts.length > 0 ? (
            <span className="text-sm text-muted-foreground">{parts.join("; ")}</span>
          ) : null}
        </span>
      );
    },
  },
];

/** Alasan status "Sebagian" selain truncated: satu baris per angka > 0. */
const partialKeys = [
  ["unverified", "admin.recon.partial.unverified"],
  ["verify_errors", "admin.recon.partial.verifyErrors"],
  ["undecodable", "admin.recon.partial.undecodable"],
  ["other_mode", "admin.recon.partial.otherMode"],
] as const satisfies readonly (readonly [string, CopyKey])[];

/** Baris penjelasan ringkasan (angka > 0 saja); diekspor untuk tes. */
export function partialNotes(summary: Reconciliation["summary"] | undefined): string[] {
  const notes: string[] = [];
  for (const [k, key] of partialKeys) {
    const v = summary?.[k];
    if (typeof v === "number" && v > 0) notes.push(t(key, { n: formatNumber(v) }));
  }
  return notes;
}

const summaryKeys = [
  "provider_paid",
  "local_paid",
  "matched",
  "differences",
  "applied",
  "flagged",
] as const;

function ReportCard({ report }: { report: Reconciliation }) {
  const status = reconStatusView(report.status, report.status_label);
  const sourceKey: CopyKey | undefined =
    report.source === "schedule"
      ? "admin.recon.source.schedule"
      : report.source === "manual"
        ? "admin.recon.source.manual"
        : undefined;
  const modeKey: CopyKey | undefined =
    report.payment_mode === "sandbox"
      ? "admin.recon.mode.sandbox"
      : report.payment_mode === "production"
        ? "admin.recon.mode.production"
        : undefined;
  const summary: Reconciliation["summary"] = report.summary ?? {};
  const notes = partialNotes(summary);
  const items = report.items ?? [];
  return (
    <li className="flex flex-col gap-4 rounded-3xl bg-card p-5 shadow-card md:p-6">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
        <div className="flex flex-col gap-1">
          <h3 className={cardTitleClass}>
            {t("admin.recon.window", {
              dari: formatDateTime(report.window_from),
              sampai: formatDateTime(report.window_to),
            })}
          </h3>
          <p className="text-sm text-muted-foreground">
            {[
              sourceKey ? t(sourceKey) : report.source,
              modeKey ? t(modeKey) : report.payment_mode,
              t("admin.recon.finished", { waktu: formatRelative(report.finished_at) }),
            ]
              .filter(Boolean)
              .join(", ")}
          </p>
        </div>
        <StatusBadge tone={status.tone} icon={status.icon} label={status.label} />
      </div>
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
        {summaryKeys.map((k) => (
          <div key={k} className="flex flex-col gap-0.5 rounded-2xl bg-background p-3">
            <dt className="text-[13px] leading-5 font-semibold text-muted-foreground">
              {t(`admin.recon.sum.${k}` as CopyKey)}
            </dt>
            <dd className="font-display text-xl font-extrabold tabular-nums">
              {typeof summary[k] === "number" ? formatNumber(summary[k] as number) : "-"}
            </dd>
          </div>
        ))}
      </dl>
      {summary.truncated ? <Alert tone="warning" title={t("admin.recon.truncated")} /> : null}
      {notes.length > 0 ? (
        <Alert tone="warning" title={t("admin.recon.partial.title")}>
          <ul className="list-disc pl-5">
            {notes.map((n) => (
              <li key={n}>{n}</li>
            ))}
          </ul>
        </Alert>
      ) : null}
      {report.error ? (
        <Alert tone="danger" title={t("admin.recon.error", { pesan: report.error })} />
      ) : null}
      {items.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t("admin.recon.noItems")}</p>
      ) : (
        <Disclosure summary={t("admin.recon.items", { n: formatNumber(items.length) })}>
          <div className="mt-2 flex flex-col gap-3">
            {summary.items_truncated ? (
              <p className="text-sm text-muted-foreground">{t("admin.recon.itemsTruncated")}</p>
            ) : null}
            <DataTable
              caption={t("admin.recon.items", { n: formatNumber(items.length) })}
              columns={itemColumns}
              rows={items}
              rowKey={(i) => `${i.kind}:${i.merchant_ref}:${i.reference}`}
            />
          </div>
        </Disclosure>
      )}
    </li>
  );
}

function RunForm() {
  const client = useQueryClient();
  const run = useRunReconciliation();
  const [days, setDays] = useState("");
  const [error, setError] = useState<string | undefined>();
  const [status, setStatus] = useState("");
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const blank = days.trim() === "";
    const n = blank ? null : validDays(days);
    if (!blank && n === null) {
      setError(t("admin.recon.daysHelp"));
      return;
    }
    setError(undefined);
    setStatus("");
    run.mutate(n, {
      onSuccess: (res) => {
        const msg = t("admin.recon.started", { n: res.days ?? n ?? "-" });
        setStatus(msg);
        toast(msg);
        // Putaran berjalan di latar; muat ulang daftar setelah beberapa detik.
        timer.current = setTimeout(
          () => void client.invalidateQueries({ queryKey: adminKeys.reconciliations }),
          5000,
        );
      },
    });
  };

  const runError =
    run.error instanceof ApiError && run.error.status === 503
      ? t("admin.recon.unavailable")
      : run.error
        ? errorMessage(run.error)
        : undefined;

  return (
    <form
      onSubmit={submit}
      noValidate
      className="flex flex-col gap-3 rounded-3xl bg-card p-4 shadow-card sm:flex-row sm:items-start md:p-5"
    >
      <Field
        label={t("admin.recon.days")}
        help={t("admin.recon.daysHint")}
        error={error}
        className="sm:w-56"
      >
        {(props) => (
          <Input
            {...props}
            type="number"
            inputMode="numeric"
            min={1}
            max={14}
            value={days}
            onChange={(e) => setDays(e.target.value)}
          />
        )}
      </Field>
      <div className="flex flex-col gap-3 sm:flex-1 sm:pt-[26px]">
        <Button
          type="submit"
          variant="teal"
          className="self-start"
          loading={run.isPending}
          loadingText={t("loading.processing")}
        >
          <PlayIcon aria-hidden="true" weight="bold" />
          {t("admin.recon.run")}
        </Button>
        <div aria-live="polite" className="flex flex-col gap-2">
          {status ? <Alert tone="success" icon={CheckCircleIcon} title={status} /> : null}
          {runError ? <Alert tone="danger" title={runError} /> : null}
        </div>
      </div>
    </form>
  );
}

/** /admin/rekonsiliasi: laporan rekonsiliasi Tripay + jalankan sekarang (BL-58). */
export default function ReconciliationsPage() {
  usePageTitle(t("admin.recon.title"));
  const query = useReconciliations();
  const reports = query.data?.items ?? [];
  return (
    <section className="flex flex-col gap-6">
      <PageHeader title={t("admin.recon.title")} lead={t("admin.recon.lead")} />
      <RunForm />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className={sectionTitleClass}>{t("admin.recon.history")}</h2>
        <Button
          variant="secondary"
          size="sm"
          loading={query.isFetching}
          loadingText={t("btn.refreshing")}
          onClick={() => void query.refetch()}
        >
          <ArrowsClockwiseIcon aria-hidden="true" />
          {t("admin.refresh")}
        </Button>
      </div>
      {query.isPending ? (
        <LoadingBlock />
      ) : query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : reports.length === 0 ? (
        <EmptyState body={t("admin.recon.empty")} />
      ) : (
        <ul className="flex flex-col gap-4">
          {reports.map((r) => (
            <ReportCard key={r.id} report={r} />
          ))}
        </ul>
      )}
    </section>
  );
}
