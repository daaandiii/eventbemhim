import {
  ArrowClockwiseIcon,
  CheckCircleIcon,
  EnvelopeSimpleIcon,
  EyeIcon,
  type Icon,
  InfoIcon,
  MinusCircleIcon,
  QuestionIcon,
  WarningCircleIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { useState } from "react";
import { Link } from "react-router";
import { errorMessage } from "@/api/client";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { StatusBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { ConfirmDialog, Dialog } from "@/components/ui/dialog";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { type CopyKey, t } from "@/copy/id";
import type { Tone } from "@/features/journey/journey";
import {
  cardTitleClass,
  Disclosure,
  PageHeader,
  sectionTitleClass,
  tableButtonClass,
  textLinkClass,
} from "@/features/panel/ui";
import { formatDateTime, formatNumber, formatRelative } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import {
  type DlqMessage,
  type EmailReasonCount,
  type EmailWarning,
  type FlowCheck,
  type HealthCheck,
  type QueueInfo,
  useDlqPeek,
  useFlows,
  useHealth,
  useQueues,
  useRequeue,
} from "@/pages/admin/api";

const healthTone: Record<HealthCheck["status"], { tone: Tone; icon: Icon }> = {
  ok: { tone: "success", icon: CheckCircleIcon },
  degraded: { tone: "warning", icon: WarningCircleIcon },
  down: { tone: "danger", icon: XCircleIcon },
  disabled: { tone: "neutral", icon: MinusCircleIcon },
};

const healthNames: Record<string, CopyKey> = {
  database: "admin.health.name.database",
  rabbitmq: "admin.health.name.rabbitmq",
  absensi: "admin.health.name.absensi",
  smtp: "admin.health.name.smtp",
  tripay: "admin.health.name.tripay",
  google: "admin.health.name.google",
  privacy_notice: "admin.health.name.privacy_notice",
  payment_mode: "admin.health.name.payment_mode",
  email: "admin.health.name.email",
  payment_review: "admin.health.name.payment_review",
};

/** Label antrean RabbitMQ yang dikenal (nama tanpa prefiks eventbem.); lainnya tampil mentah. */
const queueLabels: Record<string, CopyKey> = {
  "notifications-auth": "admin.queue.label.notifications-auth",
  notifications: "admin.queue.label.notifications",
  ticketing: "admin.queue.label.ticketing",
  "absensi-sync": "admin.queue.label.absensi-sync",
  certificates: "admin.queue.label.certificates",
};

/** Label manusia untuk antrean (asal DLQ bila DLQ), atau null bila tidak dikenal. */
export function queueLabel(q: { name: string; original_queue?: string }): string | null {
  const base = q.original_queue ?? q.name.replace(/^eventbem\./, "").replace(/\.dlq$/, "");
  const key = queueLabels[base];
  return key ? t(key) : null;
}

const mailModes: Record<string, CopyKey> = {
  log: "admin.config.mail.log",
  sink: "admin.config.mail.sink",
  smtp: "admin.config.mail.smtp",
};

const emailStatus: Record<string, CopyKey> = {
  sent: "admin.emails.status.sent",
  failed: "admin.emails.status.failed",
  throttled: "admin.emails.status.throttled",
  queued: "admin.emails.status.queued",
  suppressed: "admin.emails.status.suppressed",
  deferred: "admin.emails.status.deferred",
  sending: "admin.emails.status.sending",
};

/** Label status email_log; status baru tampil mentah. */
export function emailStatusLabel(status: string): string {
  const key = emailStatus[status];
  return key ? t(key) : status;
}

/** Label status kesehatan (MICROCOPY §10 health). */
export function healthLabel(status: string): string {
  const key = `status.health.${status}` as CopyKey;
  return status in healthTone ? t(key) : status;
}

/**
 * Tone baris alur macet: -1 tidak diketahui, 0 lancar, >0 tertahan. Email tertahan konfigurasi
 * (email_blocked_24h) disorot rust karena peserta tidak menerima email sama sekali.
 */
export function flowView(count: number, key?: string): { tone: Tone; icon: Icon; label: string } {
  if (count < 0) return { tone: "neutral", icon: QuestionIcon, label: t("admin.flows.unknown") };
  if (count === 0) return { tone: "success", icon: CheckCircleIcon, label: t("admin.flows.clear") };
  if (key === "email_blocked_24h") {
    return {
      tone: "danger",
      icon: XCircleIcon,
      label: t("admin.flows.blocked", { n: formatNumber(count) }),
    };
  }
  return {
    tone: "warning",
    icon: WarningCircleIcon,
    label: t("admin.flows.stuck", { n: formatNumber(count) }),
  };
}

function SectionTitle({ children, id }: { children: string; id: string }) {
  return (
    <h2 id={id} className={sectionTitleClass}>
      {children}
    </h2>
  );
}

function HealthSection() {
  const health = useHealth();
  return (
    <section aria-labelledby="admin-health" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <SectionTitle id="admin-health">{t("admin.health")}</SectionTitle>
        <Button
          variant="secondary"
          size="sm"
          loading={health.isFetching}
          loadingText={t("btn.refreshing")}
          onClick={() => void health.refetch()}
        >
          <ArrowClockwiseIcon aria-hidden="true" />
          {t("admin.refresh")}
        </Button>
      </div>
      {health.isPending ? (
        <LoadingBlock rows={2} />
      ) : health.isError ? (
        <ErrorState error={health.error} onRetry={() => void health.refetch()} />
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-3">
            <StatusBadge
              tone={health.data.status === "ok" ? "success" : "warning"}
              icon={health.data.status === "ok" ? CheckCircleIcon : WarningCircleIcon}
              label={
                health.data.status === "ok"
                  ? t("admin.health.overall.ok")
                  : t("admin.health.overall.degraded")
              }
            />
            <span className="text-sm text-muted-foreground">
              {t("admin.lastCheck", { relatif: formatRelative(health.data.checked_at) })}
            </span>
          </div>
          <ul className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            {health.data.checks.map((check) => {
              const view = healthTone[check.status] ?? healthTone.degraded;
              const nameKey = healthNames[check.name];
              return (
                <li
                  key={check.name}
                  className="flex flex-col items-start gap-3 rounded-3xl bg-card p-5 shadow-card"
                >
                  <div className="flex w-full items-start justify-between gap-2">
                    <p className="font-display text-lg leading-6 font-bold">
                      {nameKey ? t(nameKey) : check.name}
                    </p>
                    <span className="pt-0.5 font-mono text-[13px] whitespace-nowrap text-muted-foreground tabular-nums">
                      {t("admin.health.latency", { n: formatNumber(check.latency_ms) })}
                    </span>
                  </div>
                  <StatusBadge
                    tone={view.tone}
                    icon={view.icon}
                    label={healthLabel(check.status)}
                  />
                  {check.detail ? (
                    <p className="text-sm text-muted-foreground">{check.detail}</p>
                  ) : null}
                  {check.name === "payment_review" && check.status !== "ok" ? (
                    <span className="flex flex-wrap gap-x-4 gap-y-1">
                      <Link to="/admin/tinjauan-pembayaran" className={textLinkClass}>
                        {t("admin.health.openReview")}
                      </Link>
                      <Link to="/admin/rekonsiliasi" className={textLinkClass}>
                        {t("admin.health.openRecon")}
                      </Link>
                    </span>
                  ) : null}
                </li>
              );
            })}
          </ul>
          <ConfigList
            mail={health.data.config.mail_delivery}
            tripayVerify={health.data.config.tripay_callback_verify}
            dbLeastPrivilege={health.data.config.db_least_privilege}
          />
        </>
      )}
    </section>
  );
}

function ConfigList({
  mail,
  tripayVerify,
  dbLeastPrivilege,
}: {
  mail: string;
  tripayVerify: string;
  dbLeastPrivilege: boolean | null;
}) {
  const mailKey = mailModes[mail];
  const yesNo = (v: boolean | null) =>
    v === null ? t("admin.config.unknown") : v ? t("admin.config.yes") : t("admin.config.no");
  return (
    <div className="rounded-3xl bg-card p-5 shadow-card md:p-6">
      <h3 className={cardTitleClass}>{t("admin.config.title")}</h3>
      <dl className="mt-4 grid gap-x-6 gap-y-2.5 text-sm sm:grid-cols-[auto_1fr]">
        <dt className="font-semibold text-muted-foreground">{t("admin.config.mail")}</dt>
        <dd>
          <span className="font-mono font-medium">{mail}</span>
          {mailKey ? <span className="text-muted-foreground"> ({t(mailKey)})</span> : null}
        </dd>
        <dt className="font-semibold text-muted-foreground">{t("admin.config.tripayVerify")}</dt>
        <dd className="font-mono font-medium">{tripayVerify}</dd>
        <dt className="font-semibold text-muted-foreground">{t("admin.config.dbPriv")}</dt>
        <dd className="font-semibold">{yesNo(dbLeastPrivilege)}</dd>
      </dl>
    </div>
  );
}

function DlqMessageCard({
  message,
  onRetry,
}: {
  message: DlqMessage;
  onRetry: (message: DlqMessage) => void;
}) {
  return (
    <li className="flex flex-col gap-2 rounded-2xl bg-background p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="flex flex-col">
          <span className="font-mono text-sm font-bold break-all">{message.type || "-"}</span>
          <span className="text-sm text-muted-foreground">
            {t("admin.dlq.attempt", { n: message.attempt })}
            {message.timestamp ? `, ${formatDateTime(message.timestamp)}` : ""}
          </span>
        </div>
        <Button variant="outline" size="sm" onClick={() => onRetry(message)}>
          <ArrowClockwiseIcon aria-hidden="true" />
          {t("admin.dlq.retry")}
        </Button>
      </div>
      {message.last_error ? (
        <p className="text-sm">
          <span className="font-bold">{t("admin.dlq.error")}: </span>
          {message.last_error}
        </p>
      ) : null}
      {message.death_reason ? (
        <p className="text-sm">
          <span className="font-bold">{t("admin.dlq.reason")}: </span>
          {message.death_reason}
        </p>
      ) : null}
      <Disclosure summary={t("admin.dlq.payload")}>
        <pre className="mb-1 max-h-64 overflow-auto rounded-md bg-card p-3 font-mono text-[13px] leading-5 whitespace-pre-wrap break-all">
          {JSON.stringify(message.payload ?? {}, null, 2)}
        </pre>
      </Disclosure>
      <p className="font-mono text-[13px] text-muted-foreground break-all">
        {message.message_id}
        {message.correlation_id ? ` (${t("p360.correlationId")}: ${message.correlation_id})` : ""}
      </p>
    </li>
  );
}

function DlqDialog({ queue, onClose }: { queue: string | null; onClose: () => void }) {
  const peek = useDlqPeek(queue);
  const requeue = useRequeue(queue ?? "");
  const [confirm, setConfirm] = useState<{ ids: string[] | null; count: number } | null>(null);
  const messages = peek.data?.messages ?? [];

  const doRequeue = () => {
    if (!confirm) return;
    requeue.mutate(confirm.ids, {
      onSuccess: (res) => {
        toast(t("admin.dlq.requeued", { n: res.requeued }));
        if (res.warning) toast(res.warning, "warning");
        setConfirm(null);
      },
      onError: (error) => {
        toast(errorMessage(error), "danger");
        setConfirm(null);
      },
    });
  };

  return (
    <>
      <Dialog
        open={queue !== null && confirm === null}
        onOpenChange={(open) => {
          if (!open) onClose();
        }}
        title={t("admin.dlq.title", { queue: queue ?? "" })}
        description={t("admin.dlq.lead")}
        size="form"
      >
        {peek.isPending ? (
          <LoadingBlock rows={2} />
        ) : peek.isError ? (
          <ErrorState error={peek.error} onRetry={() => void peek.refetch()} />
        ) : messages.length === 0 ? (
          <EmptyState body={t("admin.dlq.empty")} />
        ) : (
          <div className="flex flex-col gap-3">
            <Button
              variant="teal"
              className="self-start"
              onClick={() => setConfirm({ ids: null, count: messages.length })}
            >
              <ArrowClockwiseIcon aria-hidden="true" />
              {t("admin.dlq.retryAll")}
            </Button>
            <ul className="flex flex-col gap-3">
              {messages.map((m) => (
                <DlqMessageCard
                  key={m.message_id}
                  message={m}
                  onRetry={(msg) => setConfirm({ ids: [msg.message_id], count: 1 })}
                />
              ))}
            </ul>
          </div>
        )}
      </Dialog>
      <ConfirmDialog
        open={confirm !== null}
        onOpenChange={(open) => {
          if (!open) setConfirm(null);
        }}
        title={
          confirm?.ids
            ? t("admin.dlq.retry.title")
            : t("admin.dlq.retryAll.title", { n: confirm?.count ?? 0, queue: queue ?? "" })
        }
        description={t("admin.dlq.retry.body")}
        confirmLabel={confirm?.ids ? t("admin.dlq.retry") : t("admin.dlq.retryAll")}
        onConfirm={doRequeue}
        loading={requeue.isPending}
      />
    </>
  );
}

function QueuesSection() {
  const queues = useQueues();
  const [peek, setPeek] = useState<string | null>(null);
  const columns: Column<QueueInfo>[] = [
    {
      key: "name",
      header: t("admin.queue.col.name"),
      primary: true,
      cell: (q) => (
        <span className="inline-flex flex-wrap items-center gap-2">
          <span className="flex min-w-0 flex-col">
            <span className="font-mono text-sm break-all">{q.name}</span>
            {queueLabel(q) ? (
              <span className="text-sm text-muted-foreground">{queueLabel(q)}</span>
            ) : null}
          </span>
          {q.is_dlq ? (
            <StatusBadge
              size="sm"
              tone={q.messages > 0 ? "danger" : "neutral"}
              icon={q.messages > 0 ? WarningCircleIcon : MinusCircleIcon}
              label={t("admin.dlq")}
            />
          ) : null}
        </span>
      ),
    },
    {
      key: "ready",
      header: t("admin.queue.col.ready"),
      numeric: true,
      cell: (q) => formatNumber(q.messages_ready),
    },
    {
      key: "unacked",
      header: t("admin.queue.col.unacked"),
      numeric: true,
      cell: (q) => formatNumber(q.messages_unacknowledged),
    },
    {
      key: "consumers",
      header: t("admin.queue.col.consumers"),
      numeric: true,
      cell: (q) => formatNumber(q.consumers),
    },
    {
      key: "action",
      header: t("admin.queue.col.action"),
      cell: (q) =>
        q.is_dlq && q.original_queue ? (
          <Button
            variant="outline"
            size="sm"
            className={tableButtonClass}
            aria-label={`${t("admin.dlq.peek")} ${q.name}`}
            disabled={q.messages === 0}
            onClick={() => setPeek(q.original_queue ?? null)}
          >
            <EyeIcon aria-hidden="true" />
            {t("admin.dlq.peek")}
          </Button>
        ) : (
          <span className="text-muted-foreground">-</span>
        ),
    },
  ];
  const rows = [...(queues.data?.queues ?? [])].sort(
    (a, b) => Number(b.is_dlq && b.messages > 0) - Number(a.is_dlq && a.messages > 0),
  );
  return (
    <section aria-labelledby="admin-queues" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <SectionTitle id="admin-queues">{`${t("admin.queue")} dan ${t("admin.dlq")}`}</SectionTitle>
        {queues.data ? (
          <span className="text-sm text-muted-foreground">
            {t("admin.lastCheck", { relatif: formatRelative(queues.data.checked_at) })}
          </span>
        ) : null}
      </div>
      {queues.isPending ? (
        <LoadingBlock rows={2} />
      ) : queues.isError ? (
        <ErrorState error={queues.error} onRetry={() => void queues.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState body={t("admin.queue.empty")} />
      ) : (
        <DataTable
          caption={t("admin.queue")}
          columns={columns}
          rows={rows}
          rowKey={(q) => q.name}
        />
      )}
      <DlqDialog queue={peek} onClose={() => setPeek(null)} />
    </section>
  );
}

/** Kartu peringatan email (BL-41): warning = kuning, info = netral; judul, detail, jumlah. */
function EmailWarnings({ warnings }: { warnings: EmailWarning[] }) {
  if (warnings.length === 0) return null;
  return (
    <div className="flex flex-col gap-3">
      <h3 className={cardTitleClass}>{t("admin.emails.warnings")}</h3>
      <ul className="grid gap-3 md:grid-cols-2">
        {warnings.map((w) => {
          const warning = w.level === "warning";
          return (
            <li
              key={w.key}
              className={cn(
                "flex flex-col gap-2 rounded-3xl p-5",
                warning ? "bg-warning-subtle" : "bg-card shadow-card",
              )}
            >
              <div className="flex flex-wrap items-start justify-between gap-2">
                <p
                  className={cn(
                    "flex items-start gap-2 font-bold",
                    warning ? "text-warning" : "text-foreground",
                  )}
                >
                  {warning ? (
                    <WarningCircleIcon
                      aria-hidden="true"
                      weight="bold"
                      className="mt-0.5 size-5 shrink-0"
                    />
                  ) : (
                    <InfoIcon aria-hidden="true" weight="bold" className="mt-0.5 size-5 shrink-0" />
                  )}
                  <span>{w.title}</span>
                </p>
                <span className="font-display text-base font-extrabold whitespace-nowrap tabular-nums">
                  {t("admin.emails.warningCount", { n: formatNumber(w.count) })}
                </span>
              </div>
              <p className="text-sm text-foreground">{w.detail}</p>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

const breakdownColumns: Column<EmailReasonCount>[] = [
  {
    key: "label",
    header: t("admin.emails.col.label"),
    primary: true,
    cell: (r) => (
      <span className="flex flex-col gap-0.5">
        <span className="inline-flex items-start gap-1.5 font-semibold">
          {r.level === "warning" ? (
            <WarningCircleIcon
              aria-hidden="true"
              weight="bold"
              className="mt-0.5 size-4 shrink-0 text-warning"
            />
          ) : null}
          {r.label}
        </span>
        {r.hint ? <span className="text-sm text-muted-foreground">{r.hint}</span> : null}
      </span>
    ),
  },
  { key: "status", header: t("admin.emails.col.status"), cell: (r) => emailStatusLabel(r.status) },
  {
    key: "reason",
    header: t("admin.emails.col.reason"),
    cell: (r) => <span className="font-mono text-[13px] break-all">{r.reason || "-"}</span>,
  },
  {
    key: "count",
    header: t("admin.emails.col.count"),
    numeric: true,
    cell: (r) => formatNumber(r.count),
  },
];

/** Rincian email 24 jam per status dan alasan; saran (hint) tertulis di bawah label. */
function EmailBreakdown({ rows }: { rows: EmailReasonCount[] }) {
  if (rows.length === 0) return null;
  return (
    <div className="mt-5 flex flex-col gap-3">
      <h4 className="text-base font-bold">{t("admin.emails.breakdown")}</h4>
      <DataTable
        caption={t("admin.emails.breakdown")}
        columns={breakdownColumns}
        rows={rows}
        rowKey={(r) => `${r.status}:${r.reason ?? ""}`}
      />
    </div>
  );
}

function FlowsSection() {
  const flows = useFlows();
  return (
    <section aria-labelledby="admin-flows" className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <SectionTitle id="admin-flows">{t("admin.flows.title")}</SectionTitle>
        <p className="text-muted-foreground">{t("admin.flows.lead")}</p>
      </div>
      {flows.isPending ? (
        <LoadingBlock rows={2} />
      ) : flows.isError ? (
        <ErrorState error={flows.error} onRetry={() => void flows.refetch()} />
      ) : (
        <>
          <ul className="flex flex-col divide-y divide-border rounded-3xl bg-card px-5 shadow-card md:px-6">
            {flows.data.flows.map((flow: FlowCheck) => {
              const view = flowView(flow.count, flow.key);
              return (
                <li
                  key={flow.key}
                  className="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:justify-between"
                >
                  <span className="font-semibold">{flow.label}</span>
                  <StatusBadge tone={view.tone} icon={view.icon} label={view.label} />
                </li>
              );
            })}
          </ul>
          <EmailWarnings warnings={flows.data.email_warnings ?? []} />
          <div className="rounded-3xl bg-card p-5 shadow-card md:p-6">
            <h3 className={cn(cardTitleClass, "flex items-center gap-2.5")}>
              <span
                aria-hidden="true"
                className="inline-flex size-9 shrink-0 items-center justify-center rounded-md bg-muted text-primary"
              >
                <EnvelopeSimpleIcon weight="bold" className="size-5" />
              </span>
              {t("admin.emails.title")}
            </h3>
            {Object.keys(flows.data.emails_24h).length === 0 ? (
              <p className="mt-3 text-sm text-muted-foreground">{t("admin.emails.none")}</p>
            ) : (
              <dl className="mt-4 grid grid-cols-[auto_1fr] gap-x-6 gap-y-1.5 text-sm">
                {Object.entries(flows.data.emails_24h).map(([status, n]) => {
                  return (
                    <div key={status} className="contents">
                      <dt className="font-semibold text-muted-foreground">
                        {emailStatusLabel(status)}
                      </dt>
                      <dd className="font-display text-base font-extrabold tabular-nums">
                        {formatNumber(n)}
                      </dd>
                    </div>
                  );
                })}
              </dl>
            )}
            <EmailBreakdown rows={flows.data.email_breakdown_24h ?? []} />
            <p className="mt-4 text-sm text-muted-foreground">
              {t("admin.config.mail")}:{" "}
              <span className="font-mono font-medium text-foreground">
                {flows.data.config.mail_delivery ?? "-"}
              </span>
            </p>
          </div>
        </>
      )}
    </section>
  );
}

/** /admin/integrasi: health per sistem, antrean dan DLQ, alur macet, mode email (PLAN §8.6). */
export default function IntegrasiPage() {
  usePageTitle(t("admin.integration.title"));
  return (
    <div className="flex flex-col gap-10">
      <PageHeader title={t("admin.integration.title")} lead={t("admin.integration.lead")} />
      <HealthSection />
      <QueuesSection />
      <FlowsSection />
    </div>
  );
}
