import {
  ArrowSquareOutIcon,
  CertificateIcon,
  FilePdfIcon,
  LockIcon,
  PencilSimpleIcon,
  ProhibitIcon,
  RocketLaunchIcon,
} from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import { errorMessage } from "@/api/client";
import { Alert, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { ConfirmDialog, Dialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import {
  previewCertificate,
  useAttendanceSummary,
  useCloseEvent,
  useCloseInfo,
  useUpdateEvent,
} from "@/features/panel/api";
import { Section } from "@/features/panel/components";
import { EventForm } from "@/features/panel/EventForm";
import { canCancelEvent } from "@/features/panel/format";
import type { CloseInfo } from "@/features/panel/types";
import { formatDateTime, formatNumber, formatRupiah } from "@/lib/idfmt";
import { useEventOutlet } from "@/pages/panel/EventLayout";

/** Isi dialog tutup event yang informatif (tidak memblokir): N hadir, M absen, K nama, tiket. */
export function CloseSummary({ info, onPreview }: { info: CloseInfo; onPreview?: () => void }) {
  return (
    <div className="flex flex-col gap-3">
      <ul className="flex flex-col gap-1 text-base">
        <li>{pt("event.close.attended", { n: formatNumber(info.attended) })}</li>
        <li>{pt("event.close.absent", { n: formatNumber(info.absent) })}</li>
        <li className={info.names_to_check > 0 ? "font-bold text-warning" : undefined}>
          {pt("event.close.names", { n: formatNumber(info.names_to_check) })}
        </li>
        <li className={info.tickets_unsynced > 0 ? "font-bold text-warning" : undefined}>
          {pt("event.close.unsynced", { n: formatNumber(info.tickets_unsynced) })}
        </li>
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
    <Section title={pt("cert.preview.title")}>
      <p className="text-base text-muted-foreground">{pt("cert.preview.body")}</p>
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
      {error ? (
        <p role="alert" className="text-sm font-bold text-destructive">
          {error}
        </p>
      ) : null}
      {url ? (
        <div className="flex flex-col gap-2">
          <iframe
            title={pt("cert.preview.frame")}
            src={url}
            className="h-[420px] w-full rounded-lg border border-border bg-white"
          />
          <a
            href={url}
            download="pratinjau-sertifikat.pdf"
            className="w-fit text-sm font-bold text-primary underline"
          >
            {pt("cert.preview.download")}
          </a>
        </div>
      ) : null}
    </Section>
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

  return (
    <div className="flex flex-col gap-8">
      <Section
        title={pt("event.tab.overview")}
        actions={
          locked ? null : (
            <>
              <Button variant="outline" onClick={() => setEditing(true)}>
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
                <Button onClick={() => setClosing(true)}>
                  <LockIcon aria-hidden="true" />
                  {pt("event.close.btn")}
                </Button>
              ) : null}
            </>
          )
        }
      >
        <dl className="grid gap-4 rounded-lg border border-border bg-card p-4 sm:grid-cols-2 md:p-6">
          <div>
            <dt className="text-sm font-bold text-muted-foreground">{pt("event.form.start")}</dt>
            <dd>{formatDateTime(event.starts_at)}</dd>
          </div>
          <div>
            <dt className="text-sm font-bold text-muted-foreground">{pt("event.form.end")}</dt>
            <dd>{formatDateTime(event.ends_at)}</dd>
          </div>
          <div>
            <dt className="text-sm font-bold text-muted-foreground">{pt("events.col.seats")}</dt>
            <dd className="tabular-nums">
              {formatNumber(event.seats_taken)}/{formatNumber(event.capacity)}
            </dd>
          </div>
          <div>
            <dt className="text-sm font-bold text-muted-foreground">{pt("events.col.price")}</dt>
            <dd>{event.price_idr === 0 ? pt("common.free") : formatRupiah(event.price_idr)}</dd>
          </div>
          <div className="sm:col-span-2">
            <dt className="text-sm font-bold text-muted-foreground">{pt("event.form.slug")}</dt>
            <dd className="flex flex-wrap items-center gap-2">
              <span className="break-all">/events/{event.slug}</span>
              {isPublished || event.status === "closed" ? (
                <a
                  href={`/events/${event.slug}`}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 text-sm font-bold text-primary underline"
                >
                  {pt("event.publicPage")}
                  <ArrowSquareOutIcon aria-hidden="true" className="size-4" />
                </a>
              ) : null}
            </dd>
          </div>
          {event.summary ? (
            <div className="sm:col-span-2">
              <dt className="text-sm font-bold text-muted-foreground">
                {pt("event.form.summary")}
              </dt>
              <dd>{event.summary}</dd>
            </div>
          ) : null}
        </dl>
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
          <div className="flex flex-col gap-2">
            <Button
              variant="outline"
              className="w-fit"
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

      <ConfirmDialog
        open={closing}
        onOpenChange={setClosing}
        title={pt("event.close.title", { event: event.title })}
        description={
          closeInfo.data
            ? pt("event.close.auto", { waktu: formatDateTime(closeInfo.data.auto_close_at) })
            : undefined
        }
        confirmLabel={pt("event.close.btn")}
        loading={close.isPending}
        confirmDisabled={!closeInfo.data}
        onConfirm={async () => {
          try {
            await close.mutateAsync();
            toast(pt("event.close.done"));
            setClosing(false);
          } catch (err) {
            toast(errorMessage(err), "danger");
          }
        }}
      >
        {closeInfo.isPending ? (
          <LoadingBlock rows={1} />
        ) : closeInfo.isError ? (
          <ErrorState error={closeInfo.error} onRetry={() => void closeInfo.refetch()} />
        ) : (
          <CloseSummary info={closeInfo.data} onPreview={() => void openPreview(orgId, event.id)} />
        )}
      </ConfirmDialog>
    </div>
  );
}
