import {
  ArrowSquareOutIcon,
  CheckCircleIcon,
  ClockCountdownIcon,
  type Icon,
  InfoIcon,
  MinusCircleIcon,
  ReceiptIcon,
} from "@phosphor-icons/react";
import type { ReactNode } from "react";
import { Link } from "react-router";
import type { Registration } from "@/api/types";
import { CopyButton } from "@/components/CopyButton";
import { type BadgeTone, StatusBadge } from "@/components/StatusBadge";
import { type CopyKey, t } from "@/copy/id";
import {
  type RefundState,
  type RegistrationRefund,
  receiptHref,
  refundDecisionNote,
  refundReasonLabel,
  refundState,
} from "@/features/checkout/rules";
import { formatDateTime, formatRupiah } from "@/lib/idfmt";
import { cn } from "@/lib/utils";

const cardClass =
  "surface-default rounded-3xl bg-card text-card-foreground shadow-card flex flex-col gap-4 p-5 md:p-6";
const linkClass =
  "inline-flex min-h-11 items-center gap-1.5 font-bold text-primary underline decoration-2 underline-offset-4 hover:text-primary-hover";

const BADGE: Record<RefundState, { tone: BadgeTone; icon: Icon; label: CopyKey }> = {
  pending: { tone: "warning", icon: ClockCountdownIcon, label: "checkout.refund.pending.badge" },
  completed: { tone: "info", icon: CheckCircleIcon, label: "checkout.refund.completed.badge" },
  declined: { tone: "neutral", icon: MinusCircleIcon, label: "checkout.refund.declined.badge" },
  unknown: { tone: "neutral", icon: InfoIcon, label: "checkout.refund.unknown.badge" },
};

/** Tautan ke halaman dokumen di tab baru, dengan keterangan "(tab baru)" untuk pembaca layar. */
export function NewTabLink({ to, children }: { to: string; children: ReactNode }) {
  return (
    <a href={to} target="_blank" rel="noopener noreferrer" className={linkClass}>
      {children}
      <ArrowSquareOutIcon aria-hidden="true" weight="bold" className="size-4 shrink-0" />{" "}
      <span className="sr-only">{t("checkout.newTab")}</span>
    </a>
  );
}

function RefundBody({ refund, state }: { refund: RegistrationRefund; state: RefundState }) {
  const amount = formatRupiah(refund.amount_idr, { zeroAsFree: false });
  if (state === "pending") return <p>{t("checkout.refund.pending.body")}</p>;
  if (state === "completed") {
    return (
      <p>
        {refund.completed_at
          ? t("checkout.refund.completed.body", {
              jumlah: amount,
              tanggal: formatDateTime(refund.completed_at),
            })
          : t("checkout.refund.completed.bodyNoDate", { jumlah: amount })}
      </p>
    );
  }
  if (state === "unknown") return <p>{t("checkout.refund.unknown.body")}</p>;
  const note = refundDecisionNote(refund);
  return (
    <>
      <p>{t("checkout.refund.declined.body")}</p>
      {note ? <p>{t("checkout.refund.declined.reason", { alasan: note })}</p> : null}
      <p>{t("checkout.refund.declined.contact")}</p>
    </>
  );
}

function RefundCard({ reg, refund }: { reg: Registration; refund: RegistrationRefund }) {
  const state = refundState(refund.status);
  const badge = BADGE[state];
  const duplicate = refund.reason === "duplicate_payment" && reg.status === "confirmed";
  const title = duplicate
    ? t("checkout.refund.duplicateTitle")
    : t("checkout.refund.caseTitle", { alasan: refundReasonLabel(refund.reason) });
  const showTotal =
    typeof refund.payment_total_idr === "number" &&
    refund.payment_total_idr !== refund.amount_idr &&
    refund.payment_total_idr > 0;
  return (
    <article className={cardClass} aria-label={title}>
      <div className="flex flex-col gap-2">
        <h3 className="font-display text-lg leading-7 font-bold md:text-xl">{title}</h3>
        <StatusBadge tone={badge.tone} icon={badge.icon} label={t(badge.label)} />
      </div>
      <div className="flex flex-col gap-2 text-base leading-6">
        <RefundBody refund={refund} state={state} />
        {state !== "completed" ? (
          <p className="text-muted-foreground">
            {t("checkout.refund.amount", {
              jumlah: formatRupiah(refund.amount_idr, { zeroAsFree: false }),
            })}{" "}
            {showTotal
              ? t("checkout.refund.total", {
                  total: formatRupiah(refund.payment_total_idr, { zeroAsFree: false }),
                })
              : null}
          </p>
        ) : null}
      </div>
      {refund.merchant_ref ? (
        <div className="flex flex-col gap-1.5">
          <p className="text-sm font-bold text-muted-foreground">
            {t("checkout.refund.reference")}
          </p>
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl bg-muted px-4 py-2.5">
            <span className="min-w-0 font-mono text-sm break-all">{refund.merchant_ref}</span>
            <CopyButton size="sm" value={refund.merchant_ref} />
          </div>
        </div>
      ) : null}
      <div className="flex flex-wrap gap-x-6 gap-y-1">
        {refund.payment_id ? (
          <Link to={receiptHref(refund.payment_id)} className={linkClass}>
            <ReceiptIcon aria-hidden="true" weight="bold" className="size-4 shrink-0" />
            {t("checkout.receipt.link")}
          </Link>
        ) : null}
        <NewTabLink to="/kebijakan-refund">{t("checkout.refund.policy")}</NewTabLink>
      </div>
    </article>
  );
}

/**
 * Kartu info kasus pengembalian dana per pembayaran (BL-44, W6): pending ditinjau panitia,
 * completed dikembalikan, declined tidak dikembalikan, status lain netral. Tanpa formulir rekening dan tanpa
 * janji refund (DECISIONS 17-10: panitia yang memutuskan pengecualian di luar sistem).
 */
export function RefundCards({ reg, className }: { reg: Registration; className?: string }) {
  const refunds = Array.isArray(reg.refunds) ? reg.refunds : [];
  if (refunds.length === 0) return null;
  return (
    <section aria-labelledby="kasus-pembayaran" className={cn("flex flex-col gap-3", className)}>
      <h2
        id="kasus-pembayaran"
        className="font-display text-xl leading-7 font-extrabold tracking-[-0.015em] md:text-2xl md:leading-8"
      >
        {t("checkout.refund.heading")}
      </h2>
      {refunds.map((refund) => (
        <RefundCard key={refund.id} reg={reg} refund={refund} />
      ))}
    </section>
  );
}
