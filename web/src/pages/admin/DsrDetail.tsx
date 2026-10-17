import { ArrowLeftIcon, DownloadSimpleIcon, InfoIcon, TrashIcon } from "@phosphor-icons/react";
import { type FormEvent, type ReactNode, useEffect, useState } from "react";
import { Link, useParams } from "react-router";
import { ApiError } from "@/api/client";
import { Alert, ErrorState, LoadingBlock } from "@/components/States";
import { StatusBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { Card, PageHeader, selectClass, textLinkClass } from "@/features/panel/ui";
import { formatDateTime } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import {
  type DsrRequest,
  downloadDsrExport,
  useDsr,
  useEraseDsr,
  useUpdateDsr,
} from "@/pages/admin/api";
import { SubjectCell, textareaClass } from "@/pages/admin/Dsr";
import {
  dsrDueView,
  dsrErrorMessage,
  dsrIsOpen,
  dsrKindLabel,
  dsrNextStatuses,
  dsrStatusView,
  dsrSubject,
  useNow,
} from "@/pages/admin/dsr-model";

function Facts({ row }: { row: DsrRequest }) {
  const now = useNow();
  const status = dsrStatusView(row.status);
  const due = dsrDueView(row, now);
  const item = (label: string, value: ReactNode) => (
    <div className="flex flex-col gap-0.5 sm:contents">
      <dt className="font-semibold text-muted-foreground">{label}</dt>
      <dd className="min-w-0 break-words">{value}</dd>
    </div>
  );
  return (
    <Card>
      <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-[auto_1fr]">
        {item(t("admin.dsr.detail.subject"), <SubjectCell row={row} />)}
        {row.user_id
          ? item(
              t("admin.dsr.detail.userId"),
              <span className="font-mono text-[13px] break-all">{row.user_id}</span>,
            )
          : null}
        {item(t("admin.dsr.col.kind"), dsrKindLabel(row.kind))}
        {item(
          t("admin.dsr.col.status"),
          <StatusBadge size="sm" tone={status.tone} icon={status.icon} label={status.label} />,
        )}
        {item(t("admin.dsr.col.received"), formatDateTime(row.received_at))}
        {item(
          t("admin.dsr.col.due"),
          <span className="flex flex-wrap items-center gap-2">
            <span>{formatDateTime(row.due_at)}</span>
            {due ? (
              <StatusBadge size="sm" tone={due.tone} icon={due.icon} label={due.label} />
            ) : null}
          </span>,
        )}
        {row.handled_by_email ? item(t("admin.dsr.detail.handledBy"), row.handled_by_email) : null}
        {row.resolved_at
          ? item(t("admin.dsr.detail.resolvedAt"), formatDateTime(row.resolved_at))
          : null}
        {item(t("admin.dsr.detail.createdAt"), formatDateTime(row.created_at))}
        {item(
          t("admin.dsr.detail.note"),
          row.note ? (
            <span className="whitespace-pre-wrap">{row.note}</span>
          ) : (
            <span className="text-muted-foreground">{t("admin.dsr.detail.noNote")}</span>
          ),
        )}
      </dl>
    </Card>
  );
}

function UpdateForm({ row, onClosed }: { row: DsrRequest; onClosed: () => void }) {
  const mutation = useUpdateDsr(row.id);
  const [status, setStatus] = useState(row.status);
  const [note, setNote] = useState(row.note ?? "");
  const [error, setError] = useState<string | undefined>();
  useEffect(() => {
    setStatus(row.status);
    setNote(row.note ?? "");
  }, [row.status, row.note]);
  const options = dsrNextStatuses(row.status);

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const trimmed = note.trim();
    if (status === "rejected" && !trimmed) {
      setError(t("admin.dsr.val.rejectNote"));
      return;
    }
    if (trimmed.length > 1000) {
      setError(t("admin.dsr.val.note"));
      return;
    }
    setError(undefined);
    const body: { status?: string; note?: string | null } = {};
    if (status !== row.status) body.status = status;
    if (trimmed !== (row.note ?? "")) body.note = trimmed === "" ? null : trimmed;
    if (Object.keys(body).length === 0) {
      toast(t("admin.dsr.updated"));
      return;
    }
    mutation.mutate(body, {
      onSuccess: () => toast(t("admin.dsr.updated")),
      onError: (err) => {
        if (err instanceof ApiError && err.code === "DSR_CLOSED") onClosed();
      },
    });
  };

  return (
    <Card title={t("admin.dsr.update.title")}>
      <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
        <Field label={t("admin.dsr.update.status")}>
          {(props) => (
            <select
              {...props}
              value={status}
              onChange={(e) => setStatus(e.target.value)}
              className={selectClass}
            >
              {options.map((s) => (
                <option key={s} value={s}>
                  {dsrStatusView(s).label}
                </option>
              ))}
            </select>
          )}
        </Field>
        <Field
          label={t("admin.dsr.update.note")}
          help={t("admin.dsr.update.noteHelp")}
          error={error}
        >
          {(props) => (
            <textarea
              {...props}
              rows={3}
              maxLength={1000}
              value={note}
              onChange={(e) => setNote(e.target.value)}
              className={textareaClass}
            />
          )}
        </Field>
        {mutation.isError ? <Alert tone="danger" title={dsrErrorMessage(mutation.error)} /> : null}
        <Button
          type="submit"
          className="self-start"
          loading={mutation.isPending}
          loadingText={t("btn.saving")}
        >
          {t("admin.dsr.update.save")}
        </Button>
      </form>
    </Card>
  );
}

function ExportCard({ row }: { row: DsrRequest }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const run = async () => {
    setBusy(true);
    setError(null);
    try {
      const name = await downloadDsrExport(row.id);
      toast(t("admin.dsr.exported", { berkas: name }));
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card title={t("admin.dsr.export.title")}>
      <p className="text-sm text-muted-foreground">{t("admin.dsr.export.body")}</p>
      {error ? <Alert tone="danger" title={dsrErrorMessage(error)} /> : null}
      <Button
        variant="secondary"
        className="self-start"
        loading={busy}
        loadingText={t("loading.processing")}
        onClick={() => void run()}
      >
        <DownloadSimpleIcon aria-hidden="true" weight="bold" />
        {t("admin.dsr.export.btn")}
      </Button>
    </Card>
  );
}

function EraseCard({ row }: { row: DsrRequest }) {
  const mutation = useEraseDsr(row.id);
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const close = (o: boolean) => {
    setOpen(o);
    if (!o) {
      setTyped("");
      mutation.reset();
    }
  };
  const confirm = () => {
    if (typed !== "HAPUS") return;
    mutation.mutate(undefined, {
      onSuccess: () => {
        toast(t("admin.dsr.erased"));
        close(false);
      },
    });
  };
  return (
    <Card title={t("admin.dsr.erase.title")}>
      <p className="text-sm text-muted-foreground">{t("admin.dsr.erase.body")}</p>
      <Button variant="destructive" className="self-start" onClick={() => setOpen(true)}>
        <TrashIcon aria-hidden="true" weight="bold" />
        {t("admin.dsr.erase.btn")}
      </Button>
      <ConfirmDialog
        destructive
        open={open}
        onOpenChange={close}
        title={t("admin.dsr.erase.confirmTitle", { nama: dsrSubject(row).primary })}
        description={t("admin.dsr.erase.confirmBody")}
        confirmLabel={t("admin.dsr.erase.confirm")}
        confirmDisabled={typed !== "HAPUS"}
        loading={mutation.isPending}
        onConfirm={confirm}
      >
        <Field label={t("admin.dsr.erase.confirmLabel")}>
          {(props) => (
            <Input
              {...props}
              value={typed}
              autoComplete="off"
              autoCapitalize="characters"
              spellCheck={false}
              onChange={(e) => setTyped(e.target.value.trim())}
            />
          )}
        </Field>
        {mutation.isError ? <Alert tone="danger" title={dsrErrorMessage(mutation.error)} /> : null}
      </ConfirmDialog>
    </Card>
  );
}

/** /admin/hak-subjek/:dsrId: detail, ubah status, ekspor, dan hapus akun subjek. */
export default function DsrDetailPage() {
  const { dsrId = "" } = useParams();
  const query = useDsr(dsrId);
  usePageTitle(t("admin.dsr.detail.title"));
  const row = query.data;
  const open = row ? dsrIsOpen(row.status) : false;
  return (
    <section className="flex flex-col gap-6">
      <Link to="/admin/hak-subjek" className={`${textLinkClass} self-start`}>
        <ArrowLeftIcon aria-hidden="true" weight="bold" />
        {t("admin.dsr.back")}
      </Link>
      <PageHeader
        title={t("admin.dsr.detail.title")}
        lead={row ? `${dsrKindLabel(row.kind)}, ${dsrSubject(row).primary}` : undefined}
      />
      {query.isPending ? (
        <LoadingBlock />
      ) : query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : row ? (
        <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,22rem)]">
          <div className="flex min-w-0 flex-col gap-6">
            <Facts row={row} />
            {open ? (
              <UpdateForm row={row} onClosed={() => void query.refetch()} />
            ) : (
              <Alert tone="info" icon={InfoIcon}>
                {`${t("admin.dsr.closedInfo", { status: dsrStatusView(row.status).label.toLowerCase() })} ${t("admin.dsr.actions.closed")}`}
              </Alert>
            )}
          </div>
          <div className="flex min-w-0 flex-col gap-6">
            {!open ? null : !row.user_id || row.subject_erased ? (
              <Alert tone="warning">{t("admin.dsr.actions.gone")}</Alert>
            ) : (
              <>
                <ExportCard row={row} />
                {row.kind === "erasure" ? (
                  <EraseCard row={row} />
                ) : (
                  <Alert tone="info" icon={InfoIcon}>
                    {t("admin.dsr.erase.onlyErasure")}
                  </Alert>
                )}
              </>
            )}
          </div>
        </div>
      ) : null}
    </section>
  );
}
