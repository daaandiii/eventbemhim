import {
  CalendarBlankIcon,
  CertificateIcon,
  ProhibitIcon,
  QuestionIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { useParams } from "react-router";
import { ApiError } from "@/api/client";
import { useVerify } from "@/api/queries";
import { PageHeading } from "@/components/PageHeading";
import { Perforation } from "@/components/Perforation";
import { ErrorState, LoadingBlock } from "@/components/States";
import { StatusBadge } from "@/components/StatusBadge";
import { t } from "@/copy/id";
import { formatDateLong } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { RingPattern } from "@/pages/Beranda";

/** Kode masalah yang berarti data sertifikat sudah dihapus (hak hapus UU PDP). */
const UNAVAILABLE_CODES = new Set([
  "CERTIFICATE_UNAVAILABLE",
  "CERTIFICATE_ERASED",
  "GONE",
  "ERASED",
]);

/**
 * /verify/:code arah B: pita teal berisi judul dan kode yang diperiksa, lalu satu kartu hasil.
 * Sertifikat valid tampil sebagai kartu tiket (nama penerima, perforasi, rincian event).
 */
export default function Verify() {
  const { code = "" } = useParams();
  usePageTitle(t("verify.title"));
  const { data, isPending, isError, error, refetch } = useVerify(code);

  let body: React.ReactNode;
  if (isPending) {
    body = (
      <div className="rounded-3xl bg-card p-6 shadow-raised md:p-7">
        <LoadingBlock rows={1} />
      </div>
    );
  } else if (isError) {
    const apiErr = error instanceof ApiError ? error : null;
    const unavailable =
      apiErr && (apiErr.status === 410 || UNAVAILABLE_CODES.has(apiErr.code ?? ""));
    if (apiErr && (apiErr.status === 404 || unavailable)) {
      body = (
        <div className="flex flex-col items-start gap-4 rounded-3xl bg-card p-6 text-card-foreground shadow-raised md:p-7">
          <StatusBadge
            tone="neutral"
            icon={unavailable ? ProhibitIcon : QuestionIcon}
            label={unavailable ? t("verify.unavailable") : t("verify.notFound")}
          />
          <p className="text-base text-muted-foreground">
            {unavailable ? t("verify.unavailableBody") : t("verify.notFoundBody")}
          </p>
        </div>
      );
    } else {
      body = <ErrorState error={error} onRetry={() => void refetch()} />;
    }
  } else if (data) {
    const valid = data.status === "valid";
    body = (
      <article className="overflow-hidden rounded-3xl bg-card text-card-foreground shadow-raised">
        <div className="flex flex-col gap-5 px-6 pt-6 pb-5 md:px-7 md:pt-7">
          <StatusBadge
            tone={valid ? "success" : "danger"}
            icon={valid ? CertificateIcon : XCircleIcon}
            label={valid ? t("verify.valid") : t("verify.revoked")}
          />
          <dl>
            <div>
              <dt className="text-sm font-bold text-muted-foreground">{t("verify.name")}</dt>
              <dd className="mt-1 font-display text-[28px] leading-tight font-extrabold tracking-[-0.02em] break-words md:text-[32px]">
                {data.recipient_name}
              </dd>
            </div>
          </dl>
        </div>
        <Perforation />
        <dl className="grid gap-5 px-6 pt-3 pb-6 sm:grid-cols-2 md:px-7 md:pb-7">
          <div>
            <dt className="text-sm font-bold text-muted-foreground">{t("verify.event")}</dt>
            <dd className="mt-0.5 font-semibold">{data.event_title}</dd>
          </div>
          <div>
            <dt className="text-sm font-bold text-muted-foreground">{t("verify.date")}</dt>
            <dd className="mt-0.5 flex items-center gap-2 font-semibold">
              <CalendarBlankIcon
                aria-hidden="true"
                weight="bold"
                className="size-4 shrink-0 text-primary"
              />
              {formatDateLong(`${data.event_date}T12:00:00+07:00`)}
            </dd>
          </div>
        </dl>
      </article>
    );
  }

  return (
    <div className="pb-16 md:pb-20">
      <section className="surface-inverse relative overflow-hidden bg-primary text-primary-foreground">
        <RingPattern corner className="lg:size-56 xl:size-64" />
        <div className="relative mx-auto w-full max-w-[40rem] px-4 pt-8 pb-20 sm:px-6 md:pt-12 md:pb-24">
          <PageHeading className="text-white">{t("verify.title")}</PageHeading>
          <p className="mt-4 flex flex-wrap items-baseline gap-x-3 gap-y-1">
            <span className="text-sm font-bold text-ink-muted">{t("verify.code")}</span>
            <span className="font-mono text-base font-bold tracking-[0.06em] break-all text-white">
              {code}
            </span>
          </p>
        </div>
      </section>
      <div className="relative z-10 mx-auto -mt-14 w-full max-w-[40rem] px-4 sm:px-6">{body}</div>
    </div>
  );
}
