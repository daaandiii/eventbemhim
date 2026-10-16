import { CertificateIcon, ProhibitIcon, QuestionIcon, XCircleIcon } from "@phosphor-icons/react";
import { useParams } from "react-router";
import { ApiError } from "@/api/client";
import { useVerify } from "@/api/queries";
import { PageHeading } from "@/components/PageHeading";
import { ErrorState, LoadingBlock } from "@/components/States";
import { StatusBadge } from "@/components/StatusBadge";
import { t } from "@/copy/id";
import { formatDateLong } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";

/** Kode masalah yang berarti data sertifikat sudah dihapus (hak hapus UU PDP). */
const UNAVAILABLE_CODES = new Set([
  "CERTIFICATE_UNAVAILABLE",
  "CERTIFICATE_ERASED",
  "GONE",
  "ERASED",
]);

/** /verify/:code: satu kartu berisi status, nama, event, tanggal, kode verifikasi. */
export default function Verify() {
  const { code = "" } = useParams();
  usePageTitle(t("verify.title"));
  const { data, isPending, isError, error, refetch } = useVerify(code);

  let body: React.ReactNode;
  if (isPending) {
    body = <LoadingBlock rows={1} />;
  } else if (isError) {
    const apiErr = error instanceof ApiError ? error : null;
    const unavailable =
      apiErr && (apiErr.status === 410 || UNAVAILABLE_CODES.has(apiErr.code ?? ""));
    if (apiErr && (apiErr.status === 404 || unavailable)) {
      body = (
        <div className="flex flex-col items-start gap-3 rounded-lg border border-border bg-card p-6">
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
      <div className="flex flex-col gap-4 rounded-lg border border-border bg-card p-6">
        <StatusBadge
          tone={valid ? "success" : "danger"}
          icon={valid ? CertificateIcon : XCircleIcon}
          label={valid ? t("verify.valid") : t("verify.revoked")}
        />
        <dl className="grid gap-3">
          <div>
            <dt className="text-sm font-bold text-muted-foreground">{t("verify.name")}</dt>
            <dd className="text-lg font-bold">{data.recipient_name}</dd>
          </div>
          <div>
            <dt className="text-sm font-bold text-muted-foreground">{t("verify.event")}</dt>
            <dd>{data.event_title}</dd>
          </div>
          <div>
            <dt className="text-sm font-bold text-muted-foreground">{t("verify.date")}</dt>
            <dd>{formatDateLong(`${data.event_date}T12:00:00+07:00`)}</dd>
          </div>
          <div>
            <dt className="text-sm font-bold text-muted-foreground">{t("verify.code")}</dt>
            <dd className="font-mono text-sm break-all">{code}</dd>
          </div>
        </dl>
      </div>
    );
  }

  return (
    <div className="mx-auto flex w-full max-w-[40rem] flex-col gap-6 px-4 py-12 sm:px-6">
      <PageHeading>{t("verify.title")}</PageHeading>
      {body}
    </div>
  );
}
