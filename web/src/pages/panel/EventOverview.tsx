import {
  ArrowSquareOutIcon,
  CertificateIcon,
  DoorIcon,
  DownloadSimpleIcon,
  FilePdfIcon,
  LockIcon,
  PencilSimpleIcon,
  ProhibitIcon,
  RocketLaunchIcon,
} from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router";
import { errorMessage } from "@/api/client";
import { Perforation } from "@/components/Perforation";
import { Alert } from "@/components/States";
import { Button } from "@/components/ui/button";
import { ConfirmDialog, Dialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import { previewCertificate, useCloseInfo, useUpdateEvent } from "@/features/panel/api";
import { ToneBadge } from "@/features/panel/components";
import { EventForm } from "@/features/panel/EventForm";
import { useOrgContact } from "@/features/panel/event/api";
import { CancelEventDialog } from "@/features/panel/event/cancel";
import { CloseEventDialog } from "@/features/panel/event/close";
import { ContactList, resolveContact } from "@/features/panel/event/contact";
import { problemText } from "@/features/panel/event/errors";
import { PosterCard } from "@/features/panel/event/PosterCard";
import type { EventWarning, OrgEventX } from "@/features/panel/event/types";
import { eventWarnings, WarningsPanel } from "@/features/panel/event/warnings";
import { registrationWindow } from "@/features/panel/event/window";
import { RoleNotice } from "@/features/panel/RoleNotice";
import type { OrgEvent } from "@/features/panel/types";
import { Card, FormError, Meter, Section, textLinkClass } from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { formatDateTime, formatNumber, formatRupiah } from "@/lib/idfmt";
import { cn } from "@/lib/utils";
import { useEventOutlet } from "@/pages/panel/EventLayout";

export { CloseSummary } from "@/features/panel/event/close";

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

/**
 * Rincian event bermotif tiket: jadwal, kursi, harga di atas; status jendela pendaftaran, kontak
 * terselesaikan, dan alamat halaman di sobekan bawah.
 */
function EventFacts({
  event,
  onCloseRegistration,
}: {
  event: OrgEventX;
  onCloseRegistration?: () => void;
}) {
  const isPublic = event.status === "published" || event.status === "closed";
  const win = registrationWindow(event);
  // Kontak dari server (event lalu org); backend lama tanpa `contact`: hitung dari isian event.
  const contact = event.contact === undefined ? resolveContact(event, null) : event.contact;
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
      <dl className="grid gap-4 p-5 pt-3 sm:grid-cols-2 md:px-6 md:pb-6">
        <div>
          <dt className={dtClass}>{pt("event.window.label")}</dt>
          <dd className="mt-1 flex flex-col items-start gap-2" data-testid="registration-window">
            <ToneBadge tone={win.tone} label={win.label} size="sm" />
            {onCloseRegistration && (win.state === "open" || win.state === "full") ? (
              <Button variant="outline" size="sm" onClick={onCloseRegistration}>
                <DoorIcon aria-hidden="true" />
                {pt("event.window.closeNow")}
              </Button>
            ) : null}
          </dd>
        </div>
        <div>
          <dt className={dtClass}>{pt("event.contact.resolved")}</dt>
          <dd className="mt-1">
            {contact ? (
              <ContactList contact={contact} />
            ) : (
              <span className="text-sm text-muted-foreground">{pt("event.contact.none")}</span>
            )}
          </dd>
        </div>
        <div className="sm:col-span-2">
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
          <div className="sm:col-span-2">
            <dt className={dtClass}>{pt("event.form.summary")}</dt>
            <dd className="mt-0.5 max-w-[68ch] text-base">{event.summary}</dd>
          </div>
        ) : null}
      </dl>
    </div>
  );
}

/** Warnings dari navigasi setelah event dibuat (Events.tsx), dibaca sekali. */
function useInitialWarnings(): [EventWarning[], (w: EventWarning[]) => void] {
  const location = useLocation();
  const navigate = useNavigate();
  const [warnings, setWarnings] = useState<EventWarning[]>(() =>
    eventWarnings(location.state as unknown),
  );
  useEffect(() => {
    if (location.state && (location.state as { warnings?: unknown }).warnings) {
      navigate(`${location.pathname}${location.search}`, { replace: true, state: null });
    }
  }, [location, navigate]);
  return [warnings, setWarnings];
}

/**
 * Ringkasan event: rincian, ubah, terbitkan, tutup pendaftaran, poster, batalkan beralasan,
 * tutup event (dengan konfirmasi penutupan lebih awal), pratinjau sertifikat.
 */
export default function EventOverview() {
  const outlet = useEventOutlet();
  const orgId = outlet.orgId;
  const event = outlet.event as OrgEventX;
  const update = useUpdateEvent(orgId, event.id);
  const isPublished = event.status === "published";
  const [editing, setEditing] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [closing, setClosing] = useState(false);
  const [closingReg, setClosingReg] = useState(false);
  const [warnings, setWarnings] = useInitialWarnings();
  const orgContact = useOrgContact(editing ? orgId : "");
  const closeInfo = useCloseInfo(orgId, event.id, event.status === "closed");
  const locked = event.status === "closed" || event.status === "cancelled";
  const role = useOrgRole(orgId);
  const canManage = role.can("manageEvent");
  const canClose = role.can("closeCancel");

  const publish = async () => {
    try {
      const res = await update.mutateAsync({ version: event.version, status: "published" });
      setWarnings(eventWarnings(res));
      toast(pt("event.published"));
      setPublishing(false);
    } catch (err) {
      toast(problemText(err), "danger");
    }
  };

  const closeRegistrationNow = async () => {
    try {
      const res = await update.mutateAsync({
        version: event.version,
        registration_closes_at: new Date().toISOString(),
      } as Parameters<typeof update.mutateAsync>[0]);
      setWarnings(eventWarnings(res));
      toast(pt("event.window.closedNow"));
      setClosingReg(false);
    } catch (err) {
      toast(problemText(err), "danger");
    }
  };

  return (
    <div className="flex flex-col gap-8">
      <Section
        title={pt("event.tab.overview")}
        actions={
          locked || (!canManage && !canClose) ? null : (
            <>
              {canManage ? (
                <Button variant="secondary" onClick={() => setEditing(true)}>
                  <PencilSimpleIcon aria-hidden="true" />
                  {pt("event.edit")}
                </Button>
              ) : null}
              {canManage && event.status === "draft" ? (
                <Button onClick={() => setPublishing(true)}>
                  <RocketLaunchIcon aria-hidden="true" />
                  {pt("event.publish")}
                </Button>
              ) : null}
              {canClose && isPublished ? (
                <Button variant="destructive" onClick={() => setClosing(true)}>
                  <LockIcon aria-hidden="true" />
                  {pt("event.close.btn")}
                </Button>
              ) : null}
            </>
          )
        }
      >
        <WarningsPanel warnings={warnings} onDismiss={() => setWarnings([])} />
        <EventFacts
          event={event}
          onCloseRegistration={isPublished && canManage ? () => setClosingReg(true) : undefined}
        />
        {!locked ? (
          <>
            <RoleNotice orgId={orgId} action="manageEvent" />
            <RoleNotice orgId={orgId} action="closeCancel" />
          </>
        ) : null}
        {event.status === "cancelled" ? (
          <Alert
            tone="danger"
            icon={ProhibitIcon}
            title={
              event.cancelled_at
                ? pt("event.cancelledInfo", { waktu: formatDateTime(event.cancelled_at) })
                : pt("event.cancelled")
            }
          >
            {event.cancel_reason
              ? pt("event.cancelledReason", { alasan: event.cancel_reason })
              : null}
          </Alert>
        ) : null}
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
        {!locked && canClose ? (
          <div className="flex flex-col items-start gap-2">
            <Button variant="destructive" onClick={() => setCancelling(true)}>
              <ProhibitIcon aria-hidden="true" />
              {pt("event.cancel.btn")}
            </Button>
            <p className="max-w-[68ch] text-sm text-muted-foreground">{pt("event.cancel2.hint")}</p>
          </div>
        ) : null}
      </Section>

      <PosterCard orgId={orgId} event={event} canManage={canManage} />

      {canManage ? <CertificatePreview orgId={orgId} eventId={event.id} /> : null}

      <Dialog open={editing} onOpenChange={setEditing} title={pt("event.edit")} size="form">
        {editing ? (
          <EventForm
            event={event}
            submitLabel={pt("event.form.save")}
            pending={update.isPending}
            onCancel={() => setEditing(false)}
            orgContact={orgContact.data}
            orgContactLoading={orgContact.isPending && orgContact.fetchStatus !== "idle"}
            onSubmit={async (input) => {
              const res = await update.mutateAsync({ ...input, version: event.version });
              setWarnings(eventWarnings(res));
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
        onConfirm={() => void publish()}
      />

      <ConfirmDialog
        open={closingReg}
        onOpenChange={setClosingReg}
        title={pt("event.window.closeNow.title")}
        description={pt("event.window.closeNow.body")}
        confirmLabel={pt("event.window.closeNow")}
        loading={update.isPending}
        onConfirm={() => void closeRegistrationNow()}
      />

      <CancelEventDialog
        open={cancelling}
        onOpenChange={setCancelling}
        orgId={orgId}
        event={event as OrgEvent}
      />

      <CloseEventDialog open={closing} onOpenChange={setClosing} orgId={orgId} event={event} />
    </div>
  );
}
