import {
  CheckCircleIcon,
  ClockCountdownIcon,
  HourglassIcon,
  type Icon,
  QuestionIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { Link } from "react-router";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { type BadgeTone, StatusBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { t } from "@/copy/id";
import { paymentStatusLabel } from "@/features/panel/format";
import { fieldLabelClass, PageHeader, selectClass, tableLinkClass } from "@/features/panel/ui";
import { formatDateTime, formatNumber, formatRelative, formatRupiah } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import {
  type PaymentReviewFilter,
  type PaymentReviewItem,
  useAdminOrgs,
  useAdminPaymentReviews,
} from "@/pages/admin/api";
import { UUID_RE } from "@/pages/admin/dsr-model";

/** Tautan ke antrean tinjauan di panel org (keputusan diambil panitia di sana). */
export function panelReviewHref(orgId: string): string {
  return `/panel/${encodeURIComponent(orgId)}/tinjauan-pembayaran`;
}

function ReviewState({ item }: { item: PaymentReviewItem }) {
  if (item.review_open) {
    return (
      <StatusBadge
        size="sm"
        tone="warning"
        icon={ClockCountdownIcon}
        label={t("admin.reviews.waiting")}
      />
    );
  }
  return (
    <StatusBadge
      size="sm"
      tone="neutral"
      icon={CheckCircleIcon}
      label={item.resolution_label || item.resolution || t("admin.reviews.state.resolved")}
    />
  );
}

const providerTones: Record<string, { tone: BadgeTone; icon: Icon }> = {
  PAID: { tone: "success", icon: CheckCircleIcon },
  UNPAID: { tone: "warning", icon: HourglassIcon },
  CREATING: { tone: "warning", icon: HourglassIcon },
  EXPIRED: { tone: "neutral", icon: XCircleIcon },
  FAILED: { tone: "danger", icon: XCircleIcon },
  CREATE_FAILED: { tone: "danger", icon: XCircleIcon },
  REFUND: { tone: "neutral", icon: ClockCountdownIcon },
};

/** Status Tripay sebagai ikon + label; kode tak dikenal netral dengan kode mentah. */
export function providerStatusView(status: string): { tone: BadgeTone; icon: Icon; label: string } {
  const v = providerTones[status.toUpperCase()] ?? { tone: "neutral", icon: QuestionIcon };
  return { ...v, label: paymentStatusLabel(status) };
}

const columns: Column<PaymentReviewItem>[] = [
  {
    key: "payment",
    header: t("admin.reviews.col.payment"),
    primary: true,
    cell: (i) => (
      <span className="flex min-w-0 flex-col">
        <span className="font-bold break-words">{i.participant_name || "-"}</span>
        <span className="text-sm break-all text-muted-foreground">
          {i.participant_email_masked}
        </span>
        <span className="font-mono text-[13px] break-all text-meta">{i.merchant_ref}</span>
      </span>
    ),
  },
  {
    key: "org",
    header: t("admin.reviews.col.org"),
    cell: (i) => (
      <span className="flex min-w-0 flex-col">
        <span className="font-semibold">{i.org_name}</span>
        <span className="text-sm break-words text-muted-foreground">{i.event_title}</span>
      </span>
    ),
  },
  {
    key: "amount",
    header: t("admin.reviews.col.amount"),
    numeric: true,
    cell: (i) => formatRupiah(i.amount_idr),
  },
  {
    key: "reason",
    header: t("admin.reviews.col.reason"),
    cell: (i) => (
      <span className="flex flex-col items-start gap-1">
        <span>{i.review_reason_label || i.review_reason}</span>
        <ReviewState item={i} />
      </span>
    ),
  },
  {
    key: "status",
    header: t("admin.reviews.col.status"),
    cell: (i) => (
      <span className="inline-flex flex-wrap items-center gap-2">
        <StatusBadge size="sm" {...providerStatusView(i.status)} />
        {i.sandbox ? (
          <StatusBadge size="sm" tone="demo" label={t("admin.reviews.sandbox")} />
        ) : null}
      </span>
    ),
  },
  {
    key: "flagged",
    header: t("admin.reviews.col.flagged"),
    cell: (i) =>
      i.flagged_at ? (
        <time dateTime={i.flagged_at} title={formatDateTime(i.flagged_at)}>
          {formatRelative(i.flagged_at)}
        </time>
      ) : (
        "-"
      ),
  },
  {
    key: "action",
    header: t("admin.reviews.col.action"),
    cell: (i) => (
      <Link
        to={panelReviewHref(i.org_id)}
        aria-label={t("admin.reviews.openLabel", { org: i.org_name })}
        className={tableLinkClass}
      >
        {t("admin.reviews.open")}
      </Link>
    ),
  },
];

const initial: PaymentReviewFilter = { org_id: "", state: "open", event_id: "" };

/** /admin/tinjauan-pembayaran: antrean tinjauan pembayaran semua org (baca saja). */
export default function PaymentReviewsPage() {
  usePageTitle(t("admin.reviews.title"));
  const orgs = useAdminOrgs();
  const [draft, setDraft] = useState<PaymentReviewFilter>(initial);
  const [filter, setFilter] = useState<PaymentReviewFilter>(initial);
  const [eventError, setEventError] = useState<string | undefined>();
  const query = useAdminPaymentReviews(filter);
  const rows = query.data?.pages.flatMap((p) => p.items) ?? [];
  const total = query.data?.pages[0]?.pagination.total;

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const eventId = draft.event_id.trim();
    if (eventId && !UUID_RE.test(eventId)) {
      setEventError(t("admin.reviews.val.eventId"));
      return;
    }
    setEventError(undefined);
    setFilter({ ...draft, event_id: eventId });
  };

  return (
    <section className="flex flex-col gap-6">
      <PageHeader title={t("admin.reviews.title")} lead={t("admin.reviews.lead")} />
      <form
        onSubmit={submit}
        noValidate
        aria-label={t("admin.audit.filter.apply")}
        className="flex flex-col gap-3 rounded-3xl bg-card p-4 shadow-card md:p-5 lg:flex-row lg:items-start"
      >
        <label className={cn(fieldLabelClass, "lg:w-60")}>
          {t("admin.reviews.filter.org")}
          <select
            value={draft.org_id}
            onChange={(e) => setDraft((d) => ({ ...d, org_id: e.target.value }))}
            className={selectClass}
          >
            <option value="">{t("admin.reviews.filter.orgAll")}</option>
            {(orgs.data?.items ?? []).map((o) => (
              <option key={o.id} value={o.id}>
                {o.name}
              </option>
            ))}
          </select>
        </label>
        <label className={cn(fieldLabelClass, "lg:w-56")}>
          {t("admin.reviews.filter.state")}
          <select
            value={draft.state}
            onChange={(e) =>
              setDraft((d) => ({
                ...d,
                state: e.target.value === "resolved" ? "resolved" : "open",
              }))
            }
            className={selectClass}
          >
            <option value="open">{t("admin.reviews.state.open")}</option>
            <option value="resolved">{t("admin.reviews.state.resolved")}</option>
          </select>
        </label>
        <Field
          label={t("admin.reviews.filter.event")}
          help={t("admin.reviews.filter.eventHelp")}
          error={eventError}
          optional
          className="lg:flex-1"
        >
          {(props) => (
            <Input
              {...props}
              value={draft.event_id}
              maxLength={36}
              spellCheck={false}
              autoCapitalize="none"
              className="font-mono"
              onChange={(e) => setDraft((d) => ({ ...d, event_id: e.target.value }))}
            />
          )}
        </Field>
        <Button type="submit" variant="secondary" className="lg:mt-[26px]">
          {t("admin.audit.filter.apply")}
        </Button>
      </form>
      {typeof total === "number" ? (
        <p className="text-sm font-semibold text-muted-foreground" aria-live="polite">
          {t("admin.reviews.total", { n: formatNumber(total) })}
        </p>
      ) : null}
      {query.isPending ? (
        <LoadingBlock />
      ) : query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState
          body={
            filter.org_id || filter.event_id
              ? t("empty.filtered")
              : filter.state === "open"
                ? t("admin.reviews.empty")
                : t("admin.reviews.emptyResolved")
          }
        />
      ) : (
        <>
          <DataTable
            caption={t("admin.reviews.title")}
            columns={columns}
            rows={rows}
            rowKey={(i) => i.payment_id}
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
    </section>
  );
}
