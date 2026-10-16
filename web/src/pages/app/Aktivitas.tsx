import { BellIcon } from "@phosphor-icons/react";
import { useActivity } from "@/api/queries";
import { PageHeading } from "@/components/PageHeading";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { t } from "@/copy/id";
import { formatDateTime, formatRelative } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";

/** Feed aktivitas peserta (PLAN §4g): timeline audit milik pengguna, teks dari server. */
export default function Aktivitas() {
  usePageTitle(t("activity.title"));
  const { data, isPending, isError, error, refetch } = useActivity();
  const items = data?.items ?? [];
  return (
    <div className="flex flex-col gap-6">
      <PageHeading>{t("activity.title")}</PageHeading>
      {isPending ? (
        <LoadingBlock rows={3} />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : items.length === 0 ? (
        <EmptyState icon={BellIcon} body={t("activity.empty")} />
      ) : (
        <ol className="flex flex-col divide-y divide-border rounded-lg border border-border bg-card">
          {items.map((item) => (
            <li key={`${item.at}-${item.action}`} className="flex flex-col gap-1 p-4">
              <p className="text-base">{item.title}</p>
              <p className="text-[13px] leading-[18px] text-muted-foreground">
                <time dateTime={item.at} title={formatDateTime(item.at)}>
                  {formatRelative(item.at)}
                </time>
              </p>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}
