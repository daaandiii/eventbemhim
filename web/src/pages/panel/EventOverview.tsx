import {
  ArrowSquareOutIcon,
  ArrowsClockwiseIcon,
  CertificateIcon,
  DownloadSimpleIcon,
  FilePdfIcon,
  type Icon,
  IdentificationCardIcon,
  LockIcon,
  PencilSimpleIcon,
  ProhibitIcon,
  RocketLaunchIcon,
  UserMinusIcon,
  WarningCircleIcon,
} from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import { errorMessage } from "@/api/client";
import { Perforation } from "@/components/Perforation";
import { Alert, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { ConfirmDialog, Dialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import {
  previewCertificate,
  useAttendanceSummary,
  useCloseEvent,
  useCloseInfo,
  useUpdateEvent,
} from "@/features/panel/api";
import { EventForm } from "@/features/panel/EventForm";
import { canCancelEvent } from "@/features/panel/format";
import type { CloseInfo, OrgEvent } from "@/features/panel/types";
import { Card, FormError, Meter, Section, textLinkClass } from "@/features/panel/ui";
import { formatDateTime, formatNumber, formatRupiah } from "@/lib/idfmt";
import { cn } from "@/lib/utils";
import { useEventOutlet } from "@/pages/panel/EventLayout";

type CloseRow = { key: string; text: string; icon: Icon; warn: boolean };

/**
 * Isi dialog tutup event yang informatif (tidak memblokir): N hadir, M absen, K nama, tiket.
 * Baris yang perlu dicek memakai latar kuning, ikon peringatan, dan teks tebal.
 */
export function CloseSummary({ info, onPreview }: { info: CloseInfo; onPreview?: () => void }) {
  const rows: CloseRow[] = [
    {
      key: "attended",
      text: pt("event.close.attended", { n: formatNumber(info.attended) }),
      icon: CertificateIcon,
      warn: false,
    },
    {
      key: "absent",
      text: pt("event.close.absent", { n: formatNumber(info.absent) }),
      icon: UserMinusIcon,
      warn: false,
    },
    {
      key: "names",
      text: pt("event.close.names", { n: formatNumber(info.names_to_check) }),
      icon: IdentificationCardIcon,
      warn: info.names_to_check > 0,
    },
    {
      key: "unsynced",
      text: pt("event.close.unsynced", { n: formatNumber(info.tickets_unsynced) }),
      icon: ArrowsClockwiseIcon,
      warn: info.tickets_unsynced > 0,
    },
  ];
  return (
    <div className="flex flex-col gap-4">
      <ul className="flex flex-col gap-2 text-base">
        {rows.map((row) => {
          const RowIcon = row.warn ? WarningCircleIcon : row.icon;
          return (
            <li
              key={row.key}
              className={cn(
                "flex items-center gap-3 rounded-2xl px-3 py-2.5",
                row.warn ? "bg-warning-subtle font-bold text-warning" : "bg-muted text-foreground",
              )}
            >
              <span
                aria-hidden="true"
                className={cn(
                  "inline-flex size-9 shrink-0 items-center justify-center rounded-md",
                  row.warn ? "bg-white/70" : "bg-card text-primary",
                )}
              >
                <RowIcon weight="bold" className="size-5" />
              </span>
              <span>{row.text}</span>
            </li>
          );
        })}
      </ul>
      {/* info.messages sengaja tidak dirender: isinya mengulang angka di atas (teks backend). */}
      <p className="text-sm text-muted-foreground">{pt("event.close.note")}</p>
      {onPreview ? (
        <Button variant="link" className="w-fit" onClick={onPreview}>
          <FilePdfIcon aria-hidden="true" />
          {pt("event.close.preview")}
        </Button>
      ) : null}
    </div>
  );
}

/** Buka PDF pratinjau di tab baru (blob URL), jatuh ke unduhan bila popup diblok. */
async function openPreview(orgId: string, eventId: string) {
  try {
    const blob = await previewCertificate(orgId, eventId, {});
    const href = URL.createObjectURL(blob);
    const win = window.open(href, "_blank", "noopener");
    if (!win) {
      const a = document.createElement("a");
      a.href = href;
      a.download = "pratinjau-sertifikat.pdf";
      document.body.append(a);
      a.click();
      a.remove();
    }
    setTimeout(() => URL.revokeObjectURL(href), 60_000);
  } catch (err) {
    toast(errorMessage(err), "danger");
  }
}

function CertificatePreview({ orgId, eventId }: { orgId: string; eventId: string }) {
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => () => (url ? URL.revokeObjectURL(url) : undefined), [url]);
  const make = async () => {
    setBusy(true);
    setError("");
    try {
      const blob = await previewCertificate(
        orgId,
        eventId,
        name.trim() ? { recipient_name: name.trim() } : {},
      );
      setUrl(URL.createObjectURL(blob));
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card title={pt("cert.preview.title")}>
      <p className="max-w-[68ch] text-base text-muted-foreground">{pt("cert.preview.body")}</p>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
        <Field label={pt("cert.preview.name")} optional className="sm:flex-1">
          {(p) => (
            <Input {...p} value={name} maxLength={80} onChange={(e) => setName(e.target.value)} />
          )}
        </Field>
        <Button variant="outline" onClick={() => void make()} loading={busy}>
          <FilePdfIcon aria-hidden="true" />
          {pt("cert.preview.make")}
        </Button>
      </div>
      {error ? <FormError>{error}</FormError> : null}
      {url ? (
        <div className="flex flex-col gap-2">
          <iframe
            title={pt("cert.preview.frame")}
            src={url}
            className="h-[420px] w-full rounded-2xl border border-border bg-white"
          />
          <a href={url} download="pratinjau-sertifikat.pdf" className={cn(textLinkClass, "w-fit")}>
            <DownloadSimpleIcon aria-hidden="true" weight="bold" className="size-4" />
            {pt("cert.preview.download")}
          </a>
        </div>
      ) : null}
    </Card>
  );
}

const dtClass = "text-[13px] leading-5 font-semibold text-muted-foreground";
const ddClass = "mt-0.5 text-base font-bold text-foreground";

/** Rincian event bermotif tiket: jadwal, kursi, harga di atas; alamat halaman di sobekan bawah. */
function EventFacts({ event }: { event: OrgEvent }) {
  const isPublic = event.status === "published" || event.status === "closed";
  return (
    <div className="overflow-hidden rounded-3xl bg-card shadow-card">
      <dl className="grid gap-x-6 gap-y-4 p-5 sm:grid-cols-2 md:p-6 lg:grid-cols-4">
        <div>
          <dt className={dtClass}>{pt("event.form.start")}</dt>
          <dd className={ddClass}>{formatDateTime(event.starts_at)}</dd>
        </div>
        <div>
          <dt className={dtClass}>{pt("event.form.end")}</dt>
          <dd className={ddClass}>{formatDateTime(event.ends_at)}</dd>
        </div>
        <div>
          <dt className={dtClass}>{pt("events.col.seats")}</dt>
          <dd className={cn(ddClass, "tabular-nums")}>
            {formatNumber(event.seats_taken)}/{formatNumber(event.capacity)}
            <Meter
              ratio={event.capacity > 0 ? event.seats_taken / event.capacity : 0}
              className="mt-2 h-1.5 max-w-40"
            />
          </dd>
        </div>
        <div>
          <dt className={dtClass}>{pt("events.col.price")}</dt>
          <dd className={ddClass}>
            {event.price_idr === 0 ? pt("common.free") : formatRupiah(event.price_idr)}
          </dd>
        </div>
      </dl>
      <Perforation />
      <dl className="grid gap-4 p-5 pt-3 md:px-6 md:pb-6">
        <div>
          <dt className={dtClass}>{pt("event.form.slug")}</dt>
          <dd className="mt-0.5 flex flex-wrap items-center gap-x-4 gap-y-1">
            <span className="font-mono text-sm font-medium break-all text-meta">
              /events/{event.slug}
            </span>
            {isPublic ? (
              <a
                href={`/events/${event.slug}`}
                target="_blank"
                rel="noreferrer"
                className={cn(textLinkClass, "text-sm")}
              >
                {pt("event.publicPage")}
                <ArrowSquareOutIcon aria-hidden="true" weight="bold" className="size-4" />
              </a>
            ) : null}
          </dd>
        </div>
        {event.summary ? (
          <div>
            <dt className={dtClass}>{pt("event.form.summary")}</dt>
            <dd className="mt-0.5 max-w-[68ch] text-base">{event.summary}</dd>
          </div>
        ) : null}
      </dl>
    </div>
  );
}

/** Ringkasan event: rincian, ubah, terbitkan, batalkan (bila 0 lunas), tutup, pratinjau sertifikat. */
export default function EventOverview() {
  const { event, orgId } = useEventOutlet();
  const update = useUpdateEvent(orgId, event.id);
  const isPublished = event.status === "published";
  const summary = useAttendanceSummary(orgId, event.id, 60_000);
  const confirmed = summary.data?.confirmed ?? 0;
  const [editing, setEditing] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [closing, setClosing] = useState(false);
  const closeInfo = useCloseInfo(orgId, event.id, closing || event.status === "closed");
  const close = useCloseEvent(orgId, event.id);
  const locked = event.status === "closed" || event.status === "cancelled";
  const cancellable = canCancelEvent(event.status, confirmed) && !summary.isPending;

  const patchStatus = async (status: "published" | "cancelled", okMsg: string) => {
    try {
      await update.mutateAsync({ version: event.version, status });
      toast(okMsg);
    } catch (err) {
      toast(errorMessage(err), "danger");
    }
  };

  const confirmClose = async () => {
    try {
      await close.mutateAsync();
      toast(pt("event.close.done"));
      setClosing(false);
    } catch (err) {
      toast(errorMessage(err), "danger");
    }
  };

  return (
    <div className="flex flex-col gap-8">
      <Section
        title={pt("event.tab.overview")}
        actions={
          locked ? null : (
            <>
              <Button variant="secondary" onClick={() => setEditing(true)}>
                <PencilSimpleIcon aria-hidden="true" />
                {pt("event.edit")}
              </Button>
              {event.status === "draft" ? (
                <Button onClick={() => setPublishing(true)}>
                  <RocketLaunchIcon aria-hidden="true" />
                  {pt("event.publish")}
                </Button>
              ) : null}
              {isPublished ? (
                <Button variant="destructive" onClick={() => setClosing(true)}>
                  <LockIcon aria-hidden="true" />
                  {pt("event.close.btn")}
                </Button>
              ) : null}
            </>
          )
        }
      >
        <EventFacts event={event} />
        {locked ? <Alert tone="info" title={pt("event.locked")} /> : null}
        {event.status === "closed" && closeInfo.data ? (
          <Alert
            tone="success"
            icon={CertificateIcon}
            title={pt("event.close.closedAt", {
              waktu: formatDateTime(closeInfo.data.closed_at ?? event.closed_at ?? event.ends_at),
              n: formatNumber(closeInfo.data.certificates_issued),
            })}
          />
        ) : null}
        {!locked ? (
          <div className="flex flex-col items-start gap-2">
            <Button
              variant="destructive"
              disabled={!cancellable}
              onClick={() => setCancelling(true)}
            >
              <ProhibitIcon aria-hidden="true" />
              {pt("event.cancel.btn")}
            </Button>
            {!cancellable && confirmed > 0 ? (
              <p className="text-sm text-muted-foreground">{pt("event.cancel.blocked")}</p>
            ) : null}
          </div>
        ) : null}
      </Section>

      <CertificatePreview orgId={orgId} eventId={event.id} />

      <Dialog open={editing} onOpenChange={setEditing} title={pt("event.edit")} size="form">
        {editing ? (
          <EventForm
            event={event}
            submitLabel={pt("event.form.save")}
            pending={update.isPending}
            onCancel={() => setEditing(false)}
            onSubmit={async (input) => {
              await update.mutateAsync({ ...input, version: event.version });
              toast(pt("event.saved"));
              setEditing(false);
            }}
          />
        ) : null}
      </Dialog>

      <ConfirmDialog
        open={publishing}
        onOpenChange={setPublishing}
        title={pt("event.publish.title", { event: event.title })}
        description={pt("event.publish.body")}
        confirmLabel={pt("event.publish")}
        loading={update.isPending}
        onConfirm={() =>
          void patchStatus("published", pt("event.published")).then(() => setPublishing(false))
        }
      />

      <ConfirmDialog
        open={cancelling}
        onOpenChange={setCancelling}
        destructive
        title={pt("event.cancel.title", { event: event.title })}
        description={pt("event.cancel.body")}
        confirmLabel={pt("event.cancel.btn")}
        loading={update.isPending}
        onConfirm={() =>
          void patchStatus("cancelled", pt("event.cancelled")).then(() => setCancelling(false))
        }
      />

      {/*
       * Tutup event: dialog informatif (role dialog, fokus awal tidak dipaksa ke Batal) dengan
       * konfirmasi rust padat, selaras tombol pemicunya; menutup event tidak bisa diurungkan.
       */}
      <Dialog
        open={closing}
        onOpenChange={setClosing}
        title={pt("event.close.title", { event: event.title })}
        description={
          closeInfo.data
            ? pt("event.close.auto", { waktu: formatDateTime(closeInfo.data.auto_close_at) })
            : undefined
        }
        footer={
          <>
            <Button variant="secondary" onClick={() => setClosing(false)}>
              {t("btn.cancel")}
            </Button>
            <Button
              variant="destructive-solid"
              onClick={() => void confirmClose()}
              loading={close.isPending}
              loadingText={t("loading.processing")}
              disabled={!closeInfo.data}
            >
              <LockIcon aria-hidden="true" />
              {pt("event.close.btn")}
            </Button>
          </>
        }
      >
        {closeInfo.isPending ? (
          <LoadingBlock rows={1} />
        ) : closeInfo.isError ? (
          <ErrorState error={closeInfo.error} onRetry={() => void closeInfo.refetch()} />
        ) : (
          <CloseSummary info={closeInfo.data} onPreview={() => void openPreview(orgId, event.id)} />
        )}
      </Dialog>
    </div>
  );
}
