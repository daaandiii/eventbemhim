import {
  ArrowsClockwiseIcon,
  BrowserIcon,
  CertificateIcon,
  ClockIcon,
  HandPointingIcon,
  type Icon,
  KeyboardIcon,
  QrCodeIcon,
  UserCheckIcon,
  UserMinusIcon,
  UserPlusIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { errorMessage } from "@/api/client";
import { KpiCard } from "@/components/KpiCard";
import { ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import {
  useAttendanceSummary,
  useManualCheckin,
  usePanelMe,
  useParticipants,
} from "@/features/panel/api";
import { LiveAttendance } from "@/features/panel/components";
import { entryMethodLabel } from "@/features/panel/format";
import { WalkinDialog } from "@/features/panel/participants/WalkinDialog";
import { RoleNotice } from "@/features/panel/RoleNotice";
import type { OrgEvent } from "@/features/panel/types";
import { Card, FormError, Section, selectClass } from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { formatClock, formatNumber } from "@/lib/idfmt";
import { useEventOutlet } from "@/pages/panel/EventLayout";

const methodIcon: Partial<Record<string, Icon>> = {
  qr: QrCodeIcon,
  short_code: KeyboardIcon,
  manual: HandPointingIcon,
  panel: BrowserIcon,
};

function ManualCheckin({ orgId, eventId }: { orgId: string; eventId: string }) {
  const list = useParticipants(orgId, eventId, "confirmed", "");
  const checkin = useManualCheckin(orgId, eventId);
  const [regId, setRegId] = useState("");
  const [reason, setReason] = useState("");
  const [error, setError] = useState("");
  const candidates = (list.data?.pages.flatMap((p) => p.items) ?? []).filter(
    (r) => !r.checked_in_at,
  );

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const trimmed = reason.trim();
    if (!regId) {
      setError(pt("att.manual.pick"));
      return;
    }
    if (trimmed.length < 5 || trimmed.length > 200) {
      setError(pt("att.manual.reasonHelp"));
      return;
    }
    setError("");
    try {
      await checkin.mutateAsync({ registration_id: regId, reason: trimmed });
      toast(pt("att.manual.done"));
      setRegId("");
      setReason("");
    } catch (err) {
      setError(errorMessage(err));
    }
  };

  return (
    <Card title={pt("att.manual.title")}>
      <p className="max-w-[68ch] text-base text-muted-foreground">{pt("att.manual.body")}</p>
      {list.isPending ? (
        <LoadingBlock rows={1} />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => void list.refetch()} />
      ) : candidates.length === 0 ? (
        <p className="text-base font-semibold">{pt("att.manual.none")}</p>
      ) : (
        <form onSubmit={submit} noValidate className="flex max-w-xl flex-col gap-4">
          {error ? <FormError>{error}</FormError> : null}
          <Field label={pt("att.manual.participant")}>
            {(p) => (
              <select
                {...p}
                value={regId}
                onChange={(e) => setRegId(e.target.value)}
                className={selectClass}
              >
                <option value="">{pt("att.manual.pick")}</option>
                {candidates.map((c) => (
                  <option key={c.registration_id} value={c.registration_id}>
                    {c.full_name} ({c.email_masked})
                  </option>
                ))}
              </select>
            )}
          </Field>
          <Field label={pt("att.manual.reason")} help={pt("att.manual.reasonHelp")}>
            {(p) => (
              <Input
                {...p}
                value={reason}
                maxLength={200}
                onChange={(e) => setReason(e.target.value)}
              />
            )}
          </Field>
          <Button type="submit" className="w-fit" loading={checkin.isPending}>
            <UserCheckIcon aria-hidden="true" />
            {pt("att.manual.submit")}
          </Button>
        </form>
      )}
    </Card>
  );
}

/** Kartu pendaftaran di tempat (walk-in) dengan dialog form; hanya untuk event terbit. */
function WalkinCard({ orgId, event }: { orgId: string; event: OrgEvent }) {
  const [open, setOpen] = useState(false);
  return (
    <Card title={pt("pp.walkin.cardTitle")}>
      <p className="max-w-[68ch] text-base text-muted-foreground">{pt("pp.walkin.cardBody")}</p>
      <Button variant="teal" className="w-full sm:w-fit" onClick={() => setOpen(true)}>
        <UserPlusIcon aria-hidden="true" />
        {pt("pp.walkin.open")}
      </Button>
      <WalkinDialog open={open} onOpenChange={setOpen} orgId={orgId} event={event} />
    </Card>
  );
}

/** Kehadiran event: penghitung langsung, ringkasan, cara masuk, walk-in, check-in manual. */
export default function Attendance() {
  const { event, orgId } = useEventOutlet();
  const role = useOrgRole(orgId);
  const me = usePanelMe();
  const demo = Boolean(me.data?.is_demo);
  const summary = useAttendanceSummary(orgId, event.id, 15_000);
  const s = summary.data;
  const methods = Object.entries(s?.by_entry_method ?? {});
  return (
    <div className="flex flex-col gap-8">
      <Section title={pt("att.title")}>
        <div className="grid gap-4 lg:grid-cols-[2fr_3fr]">
          <div className="surface-inverse flex flex-col gap-4 rounded-3xl bg-primary p-5 text-primary-foreground shadow-raised md:p-6">
            <div className="flex items-start justify-between gap-2">
              <p className="text-[13px] leading-5 font-bold text-ink-muted">
                {pt("kpi.attendingNow")}
              </p>
              <span
                aria-hidden="true"
                className="inline-flex size-8 shrink-0 items-center justify-center rounded-sm bg-white/15"
              >
                <UserCheckIcon weight="bold" className="size-[18px]" />
              </span>
            </div>
            <LiveAttendance orgId={orgId} eventId={event.id} demo={demo} tone="teal" />
          </div>
          {summary.isPending ? (
            <LoadingBlock rows={1} />
          ) : summary.isError ? (
            <ErrorState error={summary.error} onRetry={() => void summary.refetch()} />
          ) : s ? (
            <div className="grid grid-cols-2 gap-4">
              <KpiCard label={pt("att.notAttended")} value={s.not_attended} icon={UserMinusIcon} />
              <KpiCard label={pt("att.rejections")} value={s.rejections} icon={XCircleIcon} />
              <KpiCard
                label={pt("att.unsynced")}
                value={s.tickets_unsynced}
                icon={ArrowsClockwiseIcon}
              />
              <KpiCard
                label={pt("att.certificates")}
                value={s.certificates}
                icon={CertificateIcon}
              />
            </div>
          ) : null}
        </div>
        {s?.last_scan_at ? (
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            <ClockIcon aria-hidden="true" weight="bold" className="size-4 shrink-0" />
            {pt("att.lastScan", { jam: formatClock(s.last_scan_at) })}
          </p>
        ) : null}
        {methods.length > 0 ? (
          <div className="flex flex-col gap-3">
            <h3 className="font-display text-lg leading-6 font-bold">{pt("att.byMethod")}</h3>
            <ul className="flex flex-wrap gap-2">
              {methods.map(([method, n]) => {
                const MethodIcon = methodIcon[method] ?? QrCodeIcon;
                return (
                  <li
                    key={method}
                    className="inline-flex h-10 items-center gap-2 rounded-full bg-card pr-4 pl-3 text-sm shadow-1"
                  >
                    <MethodIcon
                      aria-hidden="true"
                      weight="bold"
                      className="size-[18px] shrink-0 text-primary"
                    />
                    <span className="font-bold">{entryMethodLabel(method)}</span>{" "}
                    <span className="font-display text-base font-extrabold tabular-nums">
                      {formatNumber(n)}
                    </span>
                  </li>
                );
              })}
            </ul>
          </div>
        ) : null}
      </Section>
      {event.status === "published" && role.can("walkin") ? (
        <WalkinCard orgId={orgId} event={event} />
      ) : null}
      {event.status === "published" && role.can("gate") ? (
        <ManualCheckin orgId={orgId} eventId={event.id} />
      ) : null}
      {event.status === "published" ? (
        <>
          <RoleNotice orgId={orgId} action="walkin" />
          <RoleNotice orgId={orgId} action="gate" />
        </>
      ) : null}
    </div>
  );
}
