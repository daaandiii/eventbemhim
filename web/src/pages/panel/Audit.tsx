import { ListMagnifyingGlassIcon } from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { pt } from "@/copy/panel";
import { useOrgAudit, useOrgEvents } from "@/features/panel/api";
import { SourceBadge } from "@/features/panel/components";
import { normalizeAction } from "@/features/panel/format";
import type { AuditFilter, AuditItem } from "@/features/panel/types";
import { Disclosure, PageHeader, selectClass } from "@/features/panel/ui";
import { formatDateTime } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { useOrgId } from "@/pages/panel/guard";

const SOURCES = ["", "core", "panel", "absensi", "tripay", "worker"];

function Details({ value }: { value: unknown }) {
  if (value === null || value === undefined) return null;
  const text = typeof value === "string" ? value : JSON.stringify(value, null, 2);
  if (!text || text === "{}" || text === "null") return null;
  return (
    <Disclosure summary={pt("audit.details")}>
      <pre className="mt-1 mb-2 max-w-[28rem] overflow-x-auto rounded-md bg-muted p-3 font-mono text-xs leading-5 text-foreground">
        {text}
      </pre>
    </Disclosure>
  );
}

/** Audit explorer org: filter aksi/sumber/event, badge sumber, request_id/correlation_id. */
export default function Audit() {
  usePageTitle(pt("audit.title"));
  const orgId = useOrgId();
  const events = useOrgEvents(orgId);
  const [draft, setDraft] = useState<AuditFilter>({});
  const [filter, setFilter] = useState<AuditFilter>({});
  const audit = useOrgAudit(orgId, filter);
  const rows = audit.data?.pages.flatMap((p) => p.items) ?? [];

  const apply = (e: FormEvent) => {
    e.preventDefault();
    setFilter({
      action: draft.action ? normalizeAction(draft.action) || undefined : undefined,
      source_system: draft.source_system || undefined,
      event_id: draft.event_id || undefined,
    });
  };

  const columns: Column<AuditItem>[] = [
    {
      key: "seq",
      header: pt("audit.col.seq"),
      numeric: true,
      cell: (r) => <span className="font-mono text-[13px] text-meta">#{r.seq}</span>,
    },
    { key: "time", header: pt("audit.col.time"), cell: (r) => `${formatDateTime(r.ts)}` },
    {
      key: "action",
      header: pt("audit.col.action"),
      primary: true,
      cell: (r) => (
        <div className="flex flex-col gap-1">
          <code className="font-mono text-sm font-bold">{r.action}</code>
          <Details value={r.details} />
        </div>
      ),
    },
    {
      key: "source",
      header: pt("audit.col.source"),
      cell: (r) => <SourceBadge source={r.source_system} />,
    },
    { key: "actor", header: pt("audit.col.actor"), cell: (r) => r.actor_type },
    {
      key: "entity",
      header: pt("audit.col.entity"),
      cell: (r) =>
        r.entity_type ? `${r.entity_type}${r.entity_id ? ` ${r.entity_id.slice(0, 8)}` : ""}` : "-",
    },
    {
      key: "ids",
      header: pt("audit.col.ids"),
      cell: (r) => (
        <div className="flex flex-col text-xs text-muted-foreground">
          {r.request_id ? (
            <span>
              {pt("p360.requestId")}: <code className="font-mono break-all">{r.request_id}</code>
            </span>
          ) : null}
          {r.correlation_id ? (
            <span>
              {pt("p360.correlationId")}:{" "}
              <code className="font-mono break-all">{r.correlation_id}</code>
            </span>
          ) : null}
        </div>
      ),
    },
  ];

  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={pt("audit.title")} lead={pt("audit.body")} />
      <form
        onSubmit={apply}
        className="grid gap-4 rounded-3xl bg-card p-4 shadow-card md:grid-cols-[1fr_12rem_1fr_auto] md:items-end md:p-5"
      >
        <Field label={pt("audit.filter.action")} help={pt("audit.filter.actionHelp")}>
          {(p) => (
            <Input
              {...p}
              value={draft.action ?? ""}
              onChange={(e) => setDraft((d) => ({ ...d, action: e.target.value }))}
            />
          )}
        </Field>
        <Field label={pt("audit.filter.source")}>
          {(p) => (
            <select
              {...p}
              value={draft.source_system ?? ""}
              onChange={(e) => setDraft((d) => ({ ...d, source_system: e.target.value }))}
              className={selectClass}
            >
              {SOURCES.map((s) => (
                <option key={s || "all"} value={s}>
                  {s || pt("audit.filter.all")}
                </option>
              ))}
            </select>
          )}
        </Field>
        <Field label={pt("audit.filter.event")}>
          {(p) => (
            <select
              {...p}
              value={draft.event_id ?? ""}
              onChange={(e) => setDraft((d) => ({ ...d, event_id: e.target.value }))}
              className={selectClass}
            >
              <option value="">{pt("audit.filter.all")}</option>
              {(events.data?.items ?? []).map((ev) => (
                <option key={ev.id} value={ev.id}>
                  {ev.title}
                </option>
              ))}
            </select>
          )}
        </Field>
        {/* Sejajar dengan kotak input: teks bantu di bawah field aksi setinggi 20px + jarak 6px. */}
        <Button type="submit" variant="secondary" className="md:mb-[26px]">
          {pt("audit.apply")}
        </Button>
      </form>
      {audit.isPending ? (
        <LoadingBlock rows={3} />
      ) : audit.isError ? (
        <ErrorState error={audit.error} onRetry={() => void audit.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState icon={ListMagnifyingGlassIcon} body={pt("audit.empty")} />
      ) : (
        <>
          <DataTable
            caption={pt("audit.title")}
            columns={columns}
            rows={rows}
            rowKey={(r) => String(r.seq)}
          />
          {audit.hasNextPage ? (
            <Button
              variant="secondary"
              className="w-fit"
              loading={audit.isFetchingNextPage}
              onClick={() => void audit.fetchNextPage()}
            >
              {pt("audit.loadMore")}
            </Button>
          ) : null}
        </>
      )}
    </div>
  );
}
