import { CheckCircleIcon, ShieldCheckIcon, XCircleIcon } from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { PageHeading } from "@/components/PageHeading";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { StatusBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { type CopyKey, t } from "@/copy/id";
import { formatDateTime, formatNumber, formatRelative } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import {
  type AuditEntry,
  type AuditFilter,
  type AuditVerify,
  useAudit,
  useVerifyAudit,
} from "@/pages/admin/api";

const sources: { value: string; key: CopyKey; vars?: { name: string } }[] = [
  { value: "core", key: "source.core" },
  { value: "panel", key: "source.panel" },
  { value: "absensi", key: "source.absensi" },
  { value: "tripay", key: "source.tripay" },
  { value: "google-oidc", key: "source.google" },
  { value: "worker:ticketing", key: "source.worker", vars: { name: "ticketing" } },
  { value: "worker:absensi-sync", key: "source.worker", vars: { name: "absensi-sync" } },
  { value: "worker:certificates", key: "source.worker", vars: { name: "certificates" } },
  { value: "seed", key: "source.seed" },
];

/** Ringkasan hasil verifikasi rantai (MICROCOPY §16 audit.ok / audit.broken). */
export function verifySummary(result: AuditVerify): string {
  if (result.valid) return t("audit.ok", { n: formatNumber(result.head.seq) });
  return t("audit.broken", { id: result.first_broken_seq ?? result.valid_until_seq + 1 });
}

function VerifyPanel() {
  const verify = useVerifyAudit();
  const result = verify.data;
  return (
    <section
      aria-labelledby="audit-verify"
      className="flex flex-col gap-4 rounded-lg border border-border bg-card p-4 md:p-6"
    >
      <div className="flex flex-col gap-1">
        <h2 id="audit-verify" className="font-display text-xl font-bold md:text-[22px]">
          {t("audit.verify")}
        </h2>
        <p className="text-muted-foreground">{t("admin.audit.verifyLead")}</p>
      </div>
      <Button
        className="self-start"
        onClick={() => verify.mutate()}
        loading={verify.isPending}
        loadingText={t("loading.processing")}
      >
        <ShieldCheckIcon aria-hidden="true" />
        {t("audit.verify")}
      </Button>
      <div aria-live="polite" className="flex flex-col gap-2">
        {verify.isError ? <ErrorState error={verify.error} /> : null}
        {result ? (
          <>
            <StatusBadge
              tone={result.valid ? "success" : "danger"}
              icon={result.valid ? CheckCircleIcon : XCircleIcon}
              label={verifySummary(result)}
            />
            <ul className="flex flex-col gap-1 text-sm text-muted-foreground">
              <li>{t("admin.audit.head", { n: formatNumber(result.head.seq) })}</li>
              {result.checkpoint_seq > 0 ? (
                <li>
                  {result.checkpoint_ok
                    ? t("admin.audit.checkpoint", { n: formatNumber(result.checkpoint_seq) })
                    : t("admin.audit.checkpointBad", { n: formatNumber(result.checkpoint_seq) })}
                </li>
              ) : null}
              <li>{t("admin.lastCheck", { relatif: formatRelative(result.checked_at) })}</li>
            </ul>
          </>
        ) : null}
      </div>
    </section>
  );
}

/** Label sumber audit (source_system backend: core, panel, absensi, tripay, worker:*, seed). */
export function sourceLabel(value: string): string {
  const found = sources.find((s) => s.value === value);
  if (found) return t(found.key, found.vars);
  if (value.startsWith("worker:")) return t("source.worker", { name: value.slice(7) });
  return value;
}

const columns: Column<AuditEntry>[] = [
  {
    key: "action",
    header: t("admin.audit.col.action"),
    primary: true,
    cell: (e) => <span className="font-mono text-sm break-all">{e.action}</span>,
  },
  {
    key: "seq",
    header: t("admin.audit.col.seq"),
    numeric: true,
    cell: (e) => `#${e.seq}`,
  },
  { key: "time", header: t("admin.audit.col.time"), cell: (e) => formatDateTime(e.ts) },
  {
    key: "actor",
    header: t("admin.audit.col.actor"),
    cell: (e) => (
      <span className="break-all">
        {e.actor_type}
        {e.actor_id ? (
          <span className="font-mono text-[13px]"> {e.actor_id.slice(0, 8)}</span>
        ) : null}
      </span>
    ),
  },
  {
    key: "entity",
    header: t("admin.audit.col.entity"),
    cell: (e) =>
      e.entity_type ? (
        <span className="break-all">
          {e.entity_type}
          {e.entity_id ? (
            <span className="font-mono text-[13px]"> {e.entity_id.slice(0, 8)}</span>
          ) : null}
        </span>
      ) : (
        "-"
      ),
  },
  { key: "source", header: t("admin.audit.col.source"), cell: (e) => sourceLabel(e.source_system) },
  {
    key: "details",
    header: t("admin.audit.details"),
    cell: (e) => (
      <details>
        <summary className="cursor-pointer text-sm font-bold text-primary">
          {t("admin.audit.details")}
        </summary>
        <pre className="mt-2 max-w-[28rem] overflow-auto rounded-md bg-muted p-2 font-mono text-[13px] whitespace-pre-wrap break-all">
          {JSON.stringify(
            {
              details: e.details,
              request_id: e.request_id,
              correlation_id: e.correlation_id,
              org_id: e.org_id,
              event_id: e.event_id,
              subject_user_id: e.subject_user_id,
            },
            null,
            2,
          )}
        </pre>
      </details>
    ),
  },
];

function Explorer() {
  const [action, setAction] = useState("");
  const [entity, setEntity] = useState("");
  const [source, setSource] = useState("");
  const [filter, setFilter] = useState<AuditFilter>({});
  const query = useAudit(filter);
  const rows = query.data?.pages.flatMap((p) => p.items) ?? [];
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setFilter({
      action: action.trim() || undefined,
      entity_type: entity.trim() || undefined,
      source_system: source || undefined,
    });
  };
  const filtered = Boolean(filter.action || filter.entity_type || filter.source_system);
  return (
    <section aria-labelledby="audit-explorer" className="flex flex-col gap-4">
      <h2 id="audit-explorer" className="font-display text-xl font-bold md:text-[22px]">
        {t("admin.audit.explorer")}
      </h2>
      <form
        onSubmit={submit}
        className="grid gap-3 sm:grid-cols-2 lg:grid-cols-[1fr_1fr_auto_auto] lg:items-end"
      >
        <label htmlFor="audit-action" className="flex flex-col gap-1.5 text-sm font-bold">
          {t("admin.audit.filter.action")}
          <Input
            id="audit-action"
            value={action}
            placeholder={t("admin.audit.filter.actionHelp")}
            onChange={(e) => setAction(e.target.value)}
          />
        </label>
        <label htmlFor="audit-entity" className="flex flex-col gap-1.5 text-sm font-bold">
          {t("admin.audit.filter.entity")}
          <Input id="audit-entity" value={entity} onChange={(e) => setEntity(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1.5 text-sm font-bold">
          {t("admin.audit.filter.source")}
          <select
            value={source}
            onChange={(e) => setSource(e.target.value)}
            className="h-11 rounded-md border border-input bg-card px-3 text-base font-normal"
          >
            <option value="">{t("admin.audit.filter.source.all")}</option>
            {sources.map((s) => (
              <option key={s.value} value={s.value}>
                {t(s.key, s.vars)}
              </option>
            ))}
          </select>
        </label>
        <Button type="submit" variant="outline">
          {t("admin.audit.filter.apply")}
        </Button>
      </form>
      {query.isPending ? (
        <LoadingBlock />
      ) : query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState body={filtered ? t("empty.filtered") : t("admin.audit.empty")} />
      ) : (
        <>
          <DataTable
            caption={t("admin.audit.explorer")}
            columns={columns}
            rows={rows}
            rowKey={(e) => String(e.seq)}
          />
          {query.hasNextPage ? (
            <Button
              variant="outline"
              className="self-start"
              loading={query.isFetchingNextPage}
              loadingText={t("loading.generic")}
              onClick={() => void query.fetchNextPage()}
            >
              {t("admin.loadMore")}
            </Button>
          ) : null}
        </>
      )}
    </section>
  );
}

/** /admin/audit: verifikasi rantai MAC + penjelajah audit global (PLAN §8.2). */
export default function AuditPage() {
  usePageTitle(t("admin.audit.title"));
  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-2">
        <PageHeading>{t("admin.audit.title")}</PageHeading>
        <p className="max-w-[68ch] text-muted-foreground">{t("admin.audit.lead")}</p>
      </div>
      <VerifyPanel />
      <Explorer />
    </div>
  );
}
