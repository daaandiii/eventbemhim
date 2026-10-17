import { CheckCircleIcon, PlusIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { StatusBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { fieldLabelClass, PageHeader, selectClass, tableLinkClass } from "@/features/panel/ui";
import { formatDateTime, formatNumber } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { type DsrFilter, type DsrRequest, useCreateDsr, useDsrList } from "@/pages/admin/api";
import {
  DSR_KINDS,
  type DsrCreateErrors,
  type DsrCreateInput,
  dsrCreateBody,
  dsrDueView,
  dsrErrorMessage,
  dsrKindLabel,
  dsrStatusView,
  dsrSubject,
  useNow,
  validateDsrCreate,
} from "@/pages/admin/dsr-model";

export const textareaClass =
  "min-h-24 w-full rounded-md border border-input bg-card px-4 py-3 text-base text-foreground focus-visible:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring aria-invalid:border-2 aria-invalid:border-destructive";

const FILTERS: { value: string; label: () => string }[] = [
  { value: "open", label: () => t("admin.dsr.filter.open") },
  { value: "all", label: () => t("admin.dsr.filter.all") },
  { value: "received", label: () => t("admin.dsr.status.received") },
  { value: "in_progress", label: () => t("admin.dsr.status.in_progress") },
  { value: "completed", label: () => t("admin.dsr.status.completed") },
  { value: "rejected", label: () => t("admin.dsr.status.rejected") },
];

/** Nilai ?status= di URL ke filter API ("all" = tanpa filter, bawaan "open"). */
export function dsrFilterFromParam(value: string | null): DsrFilter {
  if (value === "all") return "";
  if (value && FILTERS.some((f) => f.value === value)) return value as DsrFilter;
  return "open";
}

const emptyInput: DsrCreateInput = {
  by: "email",
  email: "",
  userId: "",
  kind: "access",
  receivedLocal: "",
  note: "",
};

function CreateDsrDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const [input, setInput] = useState<DsrCreateInput>(emptyInput);
  const [errors, setErrors] = useState<DsrCreateErrors>({});
  const mutation = useCreateDsr();
  const navigate = useNavigate();
  const set = <K extends keyof DsrCreateInput>(key: K, value: DsrCreateInput[K]) =>
    setInput((prev) => ({ ...prev, [key]: value }));

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const next = validateDsrCreate(input);
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    mutation.mutate(dsrCreateBody(input), {
      onSuccess: (row) => {
        toast(t("admin.dsr.created", { tanggal: formatDateTime(row.due_at) }));
        setInput(emptyInput);
        onOpenChange(false);
        navigate(`/admin/hak-subjek/${row.id}`);
      },
    });
  };

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("admin.dsr.add")}
      description={t("admin.dsr.lead")}
      size="form"
    >
      <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1.5 text-sm font-bold">{t("admin.dsr.form.subjectBy")}</legend>
          <div className="flex flex-wrap gap-x-6 gap-y-2">
            {(["email", "id"] as const).map((by) => (
              <label key={by} className="inline-flex min-h-11 items-center gap-2 text-base">
                <input
                  type="radio"
                  name="dsr-subject-by"
                  value={by}
                  checked={input.by === by}
                  onChange={() => set("by", by)}
                  className="size-5 accent-primary"
                />
                {by === "email" ? t("admin.dsr.form.byEmail") : t("admin.dsr.form.byId")}
              </label>
            ))}
          </div>
        </fieldset>
        {input.by === "email" ? (
          <Field
            label={t("admin.dsr.form.email")}
            help={t("admin.dsr.form.emailHelp")}
            error={errors.email}
          >
            {(props) => (
              <Input
                {...props}
                type="email"
                autoComplete="off"
                value={input.email}
                maxLength={254}
                onChange={(e) => set("email", e.target.value)}
              />
            )}
          </Field>
        ) : (
          <Field
            label={t("admin.dsr.form.userId")}
            help={t("admin.dsr.form.userIdHelp")}
            error={errors.userId}
          >
            {(props) => (
              <Input
                {...props}
                value={input.userId}
                maxLength={36}
                autoCapitalize="none"
                spellCheck={false}
                className="font-mono"
                onChange={(e) => set("userId", e.target.value)}
              />
            )}
          </Field>
        )}
        <Field label={t("admin.dsr.form.kind")}>
          {(props) => (
            <select
              {...props}
              value={input.kind}
              onChange={(e) => set("kind", e.target.value)}
              className={selectClass}
            >
              {DSR_KINDS.map((k) => (
                <option key={k} value={k}>
                  {dsrKindLabel(k)}
                </option>
              ))}
            </select>
          )}
        </Field>
        <Field
          label={t("admin.dsr.form.receivedAt")}
          help={t("admin.dsr.form.receivedAtHelp")}
          error={errors.receivedLocal}
          optional
        >
          {(props) => (
            <Input
              {...props}
              type="datetime-local"
              value={input.receivedLocal}
              onChange={(e) => set("receivedLocal", e.target.value)}
            />
          )}
        </Field>
        <Field
          label={t("admin.dsr.form.note")}
          help={t("admin.dsr.form.noteHelp")}
          error={errors.note}
          optional
        >
          {(props) => (
            <textarea
              {...props}
              rows={3}
              maxLength={1000}
              value={input.note}
              onChange={(e) => set("note", e.target.value)}
              className={textareaClass}
            />
          )}
        </Field>
        {mutation.isError ? <Alert tone="danger" title={dsrErrorMessage(mutation.error)} /> : null}
        <div className="flex flex-col-reverse gap-3 pt-2 sm:flex-row sm:justify-end">
          <Button type="button" variant="secondary" onClick={() => onOpenChange(false)}>
            {t("btn.cancel")}
          </Button>
          <Button type="submit" loading={mutation.isPending} loadingText={t("btn.saving")}>
            {t("admin.dsr.add")}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

function DueCell({ row, now }: { row: DsrRequest; now: Date }) {
  const view = dsrDueView(row, now);
  return (
    <span className="flex flex-col items-start gap-1">
      <span>{formatDateTime(row.due_at)}</span>
      {view ? <StatusBadge size="sm" tone={view.tone} icon={view.icon} label={view.label} /> : null}
    </span>
  );
}

export function SubjectCell({ row }: { row: DsrRequest }) {
  const s = dsrSubject(row);
  return (
    <span className="flex min-w-0 flex-col">
      <span className={cn("font-bold break-words", row.subject_erased && "text-muted-foreground")}>
        {s.primary}
      </span>
      {s.secondary ? (
        <span className="text-sm break-all text-muted-foreground">{s.secondary}</span>
      ) : null}
    </span>
  );
}

/** /admin/hak-subjek: daftar permintaan hak subjek + filter status + catat permintaan. */
export default function DsrPage() {
  usePageTitle(t("admin.dsr.title"));
  const [params, setParams] = useSearchParams();
  const param = params.get("status") ?? "open";
  const status = dsrFilterFromParam(param);
  const query = useDsrList(status);
  const [open, setOpen] = useState(false);
  const now = useNow();
  const rows = query.data?.pages.flatMap((p) => p.items) ?? [];
  const summary = query.data?.pages[0]?.summary;

  const columns: Column<DsrRequest>[] = [
    {
      key: "subject",
      header: t("admin.dsr.col.subject"),
      primary: true,
      cell: (r) => <SubjectCell row={r} />,
    },
    { key: "kind", header: t("admin.dsr.col.kind"), cell: (r) => dsrKindLabel(r.kind) },
    {
      key: "status",
      header: t("admin.dsr.col.status"),
      cell: (r) => {
        const v = dsrStatusView(r.status);
        return <StatusBadge size="sm" tone={v.tone} icon={v.icon} label={v.label} />;
      },
    },
    {
      key: "received",
      header: t("admin.dsr.col.received"),
      cell: (r) => formatDateTime(r.received_at),
    },
    { key: "due", header: t("admin.dsr.col.due"), cell: (r) => <DueCell row={r} now={now} /> },
    {
      key: "action",
      header: t("admin.dsr.col.action"),
      cell: (r) => (
        <Link
          to={`/admin/hak-subjek/${r.id}`}
          aria-label={t("admin.dsr.openLabel", { subjek: dsrSubject(r).primary })}
          className={tableLinkClass}
        >
          {t("admin.dsr.open")}
        </Link>
      ),
    },
  ];

  return (
    <section className="flex flex-col gap-6">
      <PageHeader
        title={t("admin.dsr.title")}
        lead={t("admin.dsr.lead")}
        actions={
          <Button onClick={() => setOpen(true)}>
            <PlusIcon aria-hidden="true" weight="bold" />
            {t("admin.dsr.add")}
          </Button>
        }
      />
      {summary ? (
        <div className="flex flex-wrap items-center gap-2">
          <StatusBadge
            tone="info"
            icon={CheckCircleIcon}
            label={t("admin.dsr.summary.open", { n: formatNumber(summary.open) })}
          />
          {summary.overdue > 0 ? (
            <StatusBadge
              tone="danger"
              icon={WarningCircleIcon}
              label={t("admin.dsr.summary.overdue", { n: formatNumber(summary.overdue) })}
            />
          ) : (
            <StatusBadge
              tone="success"
              icon={CheckCircleIcon}
              label={t("admin.dsr.summary.onTime")}
            />
          )}
        </div>
      ) : null}
      <div className="flex flex-col gap-3 rounded-3xl bg-card p-4 shadow-card sm:flex-row sm:items-end md:p-5">
        <label className={cn(fieldLabelClass, "sm:w-72")}>
          {t("admin.dsr.filter.status")}
          <select
            value={FILTERS.some((f) => f.value === param) ? param : "open"}
            onChange={(e) => {
              const next = new URLSearchParams(params);
              if (e.target.value === "open") next.delete("status");
              else next.set("status", e.target.value);
              setParams(next, { replace: true });
            }}
            className={selectClass}
          >
            {FILTERS.map((f) => (
              <option key={f.value} value={f.value}>
                {f.label()}
              </option>
            ))}
          </select>
        </label>
      </div>
      {query.isPending ? (
        <LoadingBlock />
      ) : query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState
          body={
            status === "open"
              ? t("admin.dsr.emptyOpen")
              : status === ""
                ? t("admin.dsr.empty")
                : t("empty.filtered")
          }
        />
      ) : (
        <>
          <DataTable
            caption={t("admin.dsr.title")}
            columns={columns}
            rows={rows}
            rowKey={(r) => r.id}
          />
          {query.hasNextPage ? (
            <Button
              variant="secondary"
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
      <CreateDsrDialog open={open} onOpenChange={setOpen} />
    </section>
  );
}
