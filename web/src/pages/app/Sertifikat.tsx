import {
  CertificateIcon,
  DownloadSimpleIcon,
  FlaskIcon,
  ProhibitIcon,
} from "@phosphor-icons/react";
import { useState } from "react";
import { Link } from "react-router";
import { downloadWithAuth, errorMessage } from "@/api/client";
import { useCertificates } from "@/api/queries";
import type { Certificate } from "@/api/types";
import { CopyButton } from "@/components/CopyButton";
import { Perforation } from "@/components/Perforation";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { StatusBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { formatDateLong } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { AppPage } from "@/pages/app/AppPage";

/** Sertifikat: daftar sertifikat terbit, unduh PDF (fetch + Bearer), salin tautan verifikasi. */
export default function Sertifikat() {
  usePageTitle(t("cert.title"));
  const { data, isPending, isError, error, refetch } = useCertificates();
  const items = data?.items ?? [];
  return (
    <AppPage title={t("cert.title")}>
      {isPending ? (
        <LoadingBlock rows={2} />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : items.length === 0 ? (
        <EmptyState
          icon={CertificateIcon}
          body={t("cert.empty")}
          action={
            <Button asChild variant="outline">
              <Link to="/app">{t("nav.app.registrations")}</Link>
            </Button>
          }
        />
      ) : (
        <ul className="flex flex-col gap-5">
          {items.map((cert) => (
            <li key={cert.id}>
              <CertificateItem cert={cert} />
            </li>
          ))}
        </ul>
      )}
    </AppPage>
  );
}

/** Bentuk datar lama GET /me/certificates (sebelum field `event` ditambahkan backend). */
type FlatCertificate = {
  event_id?: string;
  event_title?: string;
  event_starts_at?: string;
  org_name?: string;
};

/** Event sertifikat: pakai `event` (kontrak) bila ada, kalau tidak bidang datar lama. */
export function certificateEvent(cert: Certificate): {
  slug: string;
  title: string;
  starts_at: string;
} {
  if (cert.event) return cert.event;
  const flat = cert as Certificate & FlatCertificate;
  return {
    slug: flat.event_id ?? cert.id,
    title: flat.event_title ?? "",
    starts_at: flat.event_starts_at ?? cert.issued_at,
  };
}

const dtClass = "text-xs leading-4 font-semibold text-muted-foreground";

/**
 * Kartu sertifikat arah B: ubin ikon ink + ikon lime (selaras chip "Sertifikat terbit"), badge
 * status, judul, rincian, perforasi bertakik, lalu aksi. Dicabut = netral bergaris putus.
 */
function CertificateItem({ cert }: { cert: Certificate }) {
  const event = certificateEvent(cert);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const revoked = Boolean(cert.revoked_at);
  const download = async () => {
    setBusy(true);
    setError(null);
    try {
      await downloadWithAuth(`/api/v1/certificates/${cert.id}/pdf`, `sertifikat-${event.slug}.pdf`);
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  };
  return (
    <article className="surface-default overflow-hidden rounded-3xl bg-card text-card-foreground shadow-card">
      <div className="flex flex-col gap-5 p-5 md:p-6">
        <div className="flex items-start gap-4">
          <span
            aria-hidden="true"
            className={cn(
              "inline-flex size-14 shrink-0 items-center justify-center rounded-lg",
              revoked
                ? "border-[1.5px] border-dashed border-neutral-border bg-neutral text-neutral-foreground"
                : "bg-ink text-spark",
            )}
          >
            <CertificateIcon weight="bold" className="size-7" />
          </span>
          <div className="flex min-w-0 flex-1 flex-col items-start gap-2">
            <StatusBadge
              tone={revoked ? "neutral" : "ink"}
              icon={revoked ? ProhibitIcon : CertificateIcon}
              label={revoked ? t("status.certificate.revoked") : t("status.certificate.issued")}
              size="sm"
            />
            <h2 className="font-display text-xl leading-7 font-extrabold tracking-[-0.015em] break-words md:text-[22px]">
              {event.title}
            </h2>
          </div>
        </div>
        <dl className="grid gap-x-6 gap-y-3 sm:grid-cols-2">
          <div>
            <dt className={dtClass}>{t("cert.name")}</dt>
            <dd className="mt-1 text-base leading-6 font-bold break-words">
              {cert.recipient_name}
            </dd>
          </div>
          <div>
            <dt className={dtClass}>{t("cert.number")}</dt>
            <dd className="mt-1 font-mono text-[15px] leading-6 font-bold break-all">
              {cert.serial}
            </dd>
          </div>
          <div>
            <dt className={dtClass}>{t("verify.date")}</dt>
            <dd className="mt-1 text-base leading-6 font-bold">
              {formatDateLong(event.starts_at)}
            </dd>
          </div>
        </dl>
        {cert.official === false ? (
          <p className="flex items-start gap-2 rounded-2xl border-[1.5px] border-dashed border-neutral-border bg-neutral px-3.5 py-2.5 text-sm leading-5 text-neutral-foreground">
            <FlaskIcon aria-hidden="true" weight="bold" className="mt-0.5 size-4 shrink-0" />
            <span>{t("cert.specimen")}</span>
          </p>
        ) : null}
      </div>
      <Perforation />
      <div className="flex flex-col gap-3 px-5 pt-3 pb-5 md:px-6 md:pb-6">
        {error ? <Alert tone="danger" title={errorMessage(error)} /> : null}
        <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap">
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
      </div>
    </article>
  );
}
