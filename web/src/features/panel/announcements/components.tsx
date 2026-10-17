import {
  CheckCircleIcon,
  EnvelopeSimpleIcon,
  HourglassHighIcon,
  MegaphoneIcon,
  PaperPlaneTiltIcon,
  UsersIcon,
  WarningCircleIcon,
} from "@phosphor-icons/react";
import { EmptyState } from "@/components/States";
import { pt } from "@/copy/panel";
import {
  type Announcement,
  type AnnouncementLimits,
  type AnnouncementPreview,
  type Audience,
  announcementStatus,
  announcementStatusView,
  audienceLabel,
  blockedText,
  quotaView,
} from "@/features/panel/announcements/logic";
import { ToneBadge } from "@/features/panel/components";
import { Card, Disclosure, Meter } from "@/features/panel/ui";
import { formatDateTime, formatNumber } from "@/lib/idfmt";
import { cn } from "@/lib/utils";

/** Kartu sisa kuota 24 jam: umum dan promosi, plus waktu boleh kirim lagi bila habis. */
export function QuotaCard({
  limits,
  audience,
}: {
  limits: AnnouncementLimits;
  audience: Audience;
}) {
  const q = quotaView(limits, audience);
  const rows = [
    {
      key: "general",
      text: pt("ann.quota.general", {
        sisa: formatNumber(q.general.left),
        batas: formatNumber(q.general.limit),
      }),
      ratio: q.general.limit ? q.general.left / q.general.limit : 0,
      empty: q.general.left === 0,
    },
    {
      key: "promotion",
      text: pt("ann.quota.promotion", {
        sisa: formatNumber(q.promotion.left),
        batas: formatNumber(q.promotion.limit),
      }),
      ratio: q.promotion.limit ? q.promotion.left / q.promotion.limit : 0,
      empty: q.promotion.left === 0,
    },
  ];
  return (
    <Card title={pt("ann.quota.title")} as="h2">
      <ul className="flex flex-col gap-3">
        {rows.map((row) => (
          <li key={row.key} className="flex flex-col gap-1.5">
            <span
              className={cn(
                "inline-flex items-center gap-2 text-base",
                row.empty ? "font-bold text-warning" : "font-semibold text-foreground",
              )}
            >
              {row.empty ? (
                <WarningCircleIcon aria-hidden="true" weight="bold" className="size-5 shrink-0" />
              ) : null}
              {row.text}
            </span>
            <Meter ratio={row.ratio} fillClassName={row.empty ? "bg-warning" : "bg-primary"} />
          </li>
        ))}
      </ul>
      {q.blocked && limits.next_allowed_at ? (
        <p className="rounded-2xl bg-warning-subtle px-4 py-3 text-sm font-bold text-warning">
          {pt("ann.quota.next", { waktu: formatDateTime(limits.next_allowed_at) })}
        </p>
      ) : null}
      <p className="text-sm text-muted-foreground">{pt("ann.quota.note")}</p>
    </Card>
  );
}

/** Hasil pratinjau: jumlah penerima, subjek email lengkap, dan isi teks persis seperti terkirim. */
export function PreviewPanel({ preview, stale }: { preview: AnnouncementPreview; stale: boolean }) {
  return (
    <section
      aria-labelledby="ann-preview-title"
      className="flex flex-col gap-4 rounded-2xl bg-muted p-4 md:p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h3 id="ann-preview-title" className="font-display text-lg leading-6 font-bold">
          {pt("ann.preview.title")}
        </h3>
        <span className="inline-flex items-center gap-2 rounded-full bg-card px-3 py-1.5 text-sm font-bold text-foreground">
          <UsersIcon aria-hidden="true" weight="bold" className="size-4 shrink-0 text-primary" />
          <span className="sr-only">{pt("ann.preview.recipientsLabel")}: </span>
          {pt("ann.preview.recipients", { n: formatNumber(preview.recipient_count) })}
        </span>
      </div>
      {stale ? (
        <p className="flex items-start gap-2 text-sm font-bold text-warning">
          <WarningCircleIcon aria-hidden="true" weight="bold" className="mt-0.5 size-4 shrink-0" />
          {pt("ann.preview.stale")}
        </p>
      ) : null}
      {!preview.allowed ? (
        <div className="flex items-start gap-3 rounded-2xl bg-warning-subtle px-4 py-3.5 text-warning">
          <WarningCircleIcon aria-hidden="true" weight="bold" className="mt-0.5 size-5 shrink-0" />
          <div className="flex flex-col gap-1">
            <p className="text-base font-bold">{pt("ann.preview.blocked")}</p>
            <p className="text-sm leading-5 text-foreground">{blockedText(preview)}</p>
          </div>
        </div>
      ) : null}
      <dl className="flex flex-col gap-3 rounded-2xl bg-card p-4">
        <div className="flex flex-col gap-1">
          <dt className="text-sm font-bold text-meta">{pt("ann.preview.subjectLabel")}</dt>
          <dd className="text-base font-bold break-words text-foreground">{preview.subject}</dd>
        </div>
        <div className="flex flex-col gap-1">
          <dt className="text-sm font-bold text-meta">{pt("ann.preview.bodyLabel")}</dt>
          <dd className="text-sm leading-6 break-words whitespace-pre-wrap text-foreground">
            {preview.text}
          </dd>
        </div>
      </dl>
      <p className="text-sm text-muted-foreground">{pt("ann.preview.note")}</p>
    </section>
  );
}

const statusIcon = {
  queued: HourglassHighIcon,
  sending: PaperPlaneTiltIcon,
  partial: WarningCircleIcon,
  done: CheckCircleIcon,
  empty: EnvelopeSimpleIcon,
} as const;

function HistoryItem({ item }: { item: Announcement }) {
  const status = announcementStatus(item);
  const view = announcementStatusView(status);
  const d = item.delivery;
  return (
    <li className="flex flex-col gap-3 rounded-2xl bg-muted p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <h3 className="min-w-0 text-base font-bold break-words text-foreground">{item.subject}</h3>
        <ToneBadge tone={view.tone} label={view.label} icon={statusIcon[status]} size="sm" />
      </div>
      <p className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-meta">
        <span className="font-semibold">{audienceLabel(item.audience)}</span>
        <span>{formatDateTime(item.created_at)}</span>
        {item.created_by_name ? (
          <span>{pt("ann.history.by", { nama: item.created_by_name })}</span>
        ) : null}
        <span className="font-semibold">
          {pt("ann.history.recipients", { n: formatNumber(item.recipient_count) })}
        </span>
      </p>
      {item.fanned_out_at ? (
        <p className="text-sm text-foreground">
          {pt("ann.history.delivery", {
            sent: formatNumber(d.sent),
            pending: formatNumber(d.pending),
            failed: formatNumber(d.failed),
            notSent: formatNumber(d.not_sent),
          })}
        </p>
      ) : null}
      <Disclosure summary={pt("ann.history.showBody")}>
        <p className="mt-2 rounded-2xl bg-card p-4 text-sm leading-6 break-words whitespace-pre-wrap text-foreground">
          {item.body}
        </p>
      </Disclosure>
    </li>
  );
}

/** Riwayat pengumuman terbaru dulu, dengan status pengiriman dari email_log. */
export function AnnouncementHistory({ items }: { items: Announcement[] }) {
  if (items.length === 0) {
    return (
      <section aria-label={pt("ann.history.title")}>
        <EmptyState
          icon={MegaphoneIcon}
          title={pt("ann.history.empty.title")}
          body={pt("ann.history.empty")}
        />
      </section>
    );
  }
  return (
    <Card title={pt("ann.history.title")} meta={pt("ann.history.meta")}>
      <ul className="flex flex-col gap-3">
        {items.map((item) => (
          <HistoryItem key={item.id} item={item} />
        ))}
      </ul>
      <p className="text-sm text-muted-foreground">{pt("ann.status.notSentNote")}</p>
    </Card>
  );
}
