import {
  ArrowUUpLeftIcon,
  BellIcon,
  CertificateIcon,
  CreditCardIcon,
  type Icon,
  ScanIcon,
  ShieldCheckIcon,
  TicketIcon,
  UserPlusIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { Link } from "react-router";
import { useActivity } from "@/api/queries";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { type CopyKey, t } from "@/copy/id";
import { formatDateTime, formatRelative } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { AppPage } from "@/pages/app/AppPage";

/**
 * Ikon per jenis kejadian dari awalan action (registration.created, ticket.issued, ...).
 * Dekoratif: judul dari server tetap pembawa makna.
 */
export function activityIcon(action: string): Icon {
  if (action === "refund.declined") return XCircleIcon;
  switch (action.split(".")[0]) {
    case "registration":
      return UserPlusIcon;
    case "payment":
      return CreditCardIcon;
    case "ticket":
      return TicketIcon;
    case "attendance":
      return ScanIcon;
    case "certificate":
      return CertificateIcon;
    case "refund":
      return ArrowUUpLeftIcon;
    case "consent":
      return ShieldCheckIcon;
    default:
      return BellIcon;
  }
}

/** Judul cadangan untuk aksi yang judul servernya masih umum ("Aktivitas tercatat"). */
const FALLBACK_TITLE: Record<string, CopyKey> = {
  "refund.created": "activity.refund.created",
  "refund.completed": "activity.refund.completed",
  "refund.declined": "activity.refund.declined",
  "consent.terms_accepted": "activity.consent.terms_accepted",
};

/**
 * Judul tampilan: judul server bila spesifik; untuk aksi yang dikenal tetapi judulnya umum atau
 * kosong, pakai salinan lokal. Aksi tak dikenal tetap memakai judul server (netral).
 */
export function activityTitle(item: { action: string; title: string }): string {
  const generic = !item.title.trim() || item.title.trim() === t("activity.generic");
  const fallback = FALLBACK_TITLE[item.action];
  if (generic && fallback) return t(fallback);
  return item.title.trim() || t("activity.generic");
}

/**
 * Feed aktivitas peserta (PLAN §4g): timeline audit milik pengguna, teks dari server. Arah B:
 * satu kartu putih, simpul ikon tint teal, garis putus-putus penghubung (gema perforasi tiket).
 */
export default function Aktivitas() {
  usePageTitle(t("activity.title"));
  const { data, isPending, isError, error, refetch } = useActivity();
  const items = data?.items ?? [];
  return (
    <AppPage title={t("activity.title")}>
      {isPending ? (
        <LoadingBlock rows={3} />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : items.length === 0 ? (
        <EmptyState
          icon={BellIcon}
          body={t("activity.empty")}
          action={
            <Button asChild>
              <Link to="/events">{t("app.emptyCta")}</Link>
            </Button>
          }
        />
      ) : (
        <ol className="flex flex-col rounded-3xl bg-card p-2 text-card-foreground shadow-card md:p-3">
          {items.map((item, i) => {
            const ItemIcon = activityIcon(item.action);
            return (
              <li key={`${item.at}-${item.action}`} className="relative flex gap-4 p-3">
                {i < items.length - 1 ? (
                  // Dari bawah simpul ini (12 + 40px) sampai atas simpul berikutnya (padding 12px).
                  <span
                    aria-hidden="true"
                    className="absolute top-[3.25rem] -bottom-3 left-[31px] border-l-2 border-dashed border-border"
                  />
                ) : null}
                <span
                  aria-hidden="true"
                  className="relative inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-muted text-primary"
                >
                  <ItemIcon weight="bold" className="size-5" />
                </span>
                <div className="flex min-w-0 flex-1 flex-col gap-0.5 pt-0.5">
                  <p className="text-base leading-6 font-semibold break-words">
                    {activityTitle(item)}
                  </p>
                  <p className="text-[13px] leading-[18px] text-muted-foreground">
                    <time dateTime={item.at} title={formatDateTime(item.at)}>
                      {formatRelative(item.at)}
                    </time>
                  </p>
                </div>
              </li>
            );
          })}
        </ol>
      )}
    </AppPage>
  );
}
