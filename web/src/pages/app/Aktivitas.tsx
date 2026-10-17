import {
  BellIcon,
  CertificateIcon,
  CreditCardIcon,
  type Icon,
  ScanIcon,
  TicketIcon,
  UserPlusIcon,
} from "@phosphor-icons/react";
import { Link } from "react-router";
import { useActivity } from "@/api/queries";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { formatDateTime, formatRelative } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { AppPage } from "@/pages/app/AppPage";

/**
 * Ikon per jenis kejadian dari awalan action (registration.created, ticket.issued, ...).
 * Dekoratif: judul dari server tetap pembawa makna.
 */
function activityIcon(action: string): Icon {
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
    default:
      return BellIcon;
  }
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
                  <p className="text-base leading-6 font-semibold break-words">{item.title}</p>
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
