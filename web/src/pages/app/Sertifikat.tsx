import { CertificateIcon, DownloadSimpleIcon } from "@phosphor-icons/react";
import { useState } from "react";
import { downloadWithAuth, errorMessage } from "@/api/client";
import { useCertificates } from "@/api/queries";
import type { Certificate } from "@/api/types";
import { CopyButton } from "@/components/CopyButton";
import { PageHeading } from "@/components/PageHeading";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { StatusBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { formatDateLong } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";

/** Sertifikat: daftar sertifikat terbit, unduh PDF (fetch + Bearer), salin tautan verifikasi. */
export default function Sertifikat() {
  usePageTitle(t("cert.title"));
  const { data, isPending, isError, error, refetch } = useCertificates();
  const items = data?.items ?? [];
  return (
    <div className="flex flex-col gap-6">
      <PageHeading>{t("cert.title")}</PageHeading>
      {isPending ? (
        <LoadingBlock rows={2} />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : items.length === 0 ? (
        <EmptyState icon={CertificateIcon} body={t("cert.empty")} />
      ) : (
        <ul className="flex flex-col gap-4">
          {items.map((cert) => (
            <li key={cert.id}>
              <CertificateItem cert={cert} />
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function CertificateItem({ cert }: { cert: Certificate }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const revoked = Boolean(cert.revoked_at);
  const download = async () => {
    setBusy(true);
    setError(null);
    try {
      await downloadWithAuth(
        `/api/v1/certificates/${cert.id}/pdf`,
        `sertifikat-${cert.event.slug}.pdf`,
      );
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  };
  return (
    <article className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4 md:p-6">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <h2 className="font-display text-xl font-bold">{cert.event.title}</h2>
        <StatusBadge
          tone={revoked ? "neutral" : "success"}
          icon={CertificateIcon}
          label={revoked ? t("status.certificate.revoked") : t("status.certificate.issued")}
        />
      </div>
      <dl className="grid gap-2 text-sm sm:grid-cols-2">
        <div>
          <dt className="font-bold text-muted-foreground">{t("cert.name")}</dt>
          <dd className="text-base">{cert.recipient_name}</dd>
        </div>
        <div>
          <dt className="font-bold text-muted-foreground">{t("cert.number")}</dt>
          <dd className="text-base tabular-nums">{cert.serial}</dd>
        </div>
        <div>
          <dt className="font-bold text-muted-foreground">{t("verify.date")}</dt>
          <dd className="text-base">{formatDateLong(cert.event.starts_at)}</dd>
        </div>
      </dl>
      {cert.official === false ? (
        <p className="text-sm text-muted-foreground">{t("cert.specimen")}</p>
      ) : null}
      {error ? <Alert tone="danger" title={errorMessage(error)} /> : null}
      <div className="flex flex-col gap-3 sm:flex-row">
        <Button
          block="mobile"
          onClick={download}
          loading={busy}
          loadingText={t("btn.downloading")}
          disabled={revoked}
        >
          <DownloadSimpleIcon aria-hidden="true" />
          {t("cert.download")}
        </Button>
        <CopyButton
          block="mobile"
          value={cert.verify_url}
          label={t("cert.copyVerify")}
          copiedLabel={t("btn.linkCopied")}
        />
      </div>
    </article>
  );
}
