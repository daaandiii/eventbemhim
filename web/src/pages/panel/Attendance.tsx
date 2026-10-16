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
import { LiveAttendance, Section } from "@/features/panel/components";
import { entryMethodLabel } from "@/features/panel/format";
import { formatClock, formatNumber } from "@/lib/idfmt";
import { useEventOutlet } from "@/pages/panel/EventLayout";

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
    <Section title={pt("att.manual.title")}>
      <p className="text-base text-muted-foreground">{pt("att.manual.body")}</p>
      {list.isPending ? (
        <LoadingBlock rows={1} />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => void list.refetch()} />
      ) : candidates.length === 0 ? (
        <p className="text-base">{pt("att.manual.none")}</p>
      ) : (
        <form onSubmit={submit} noValidate className="flex max-w-xl flex-col gap-4">
          {error ? (
            <p
              role="alert"
              className="rounded-lg bg-destructive-subtle p-3 text-sm font-bold text-destructive"
            >
              {error}
            </p>
          ) : null}
          <Field label={pt("att.manual.participant")}>
            {(p) => (
              <select
                {...p}
                value={regId}
                onChange={(e) => setRegId(e.target.value)}
                className="h-11 rounded-md border border-input bg-card px-3 text-base"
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
            {pt("att.manual.submit")}
          </Button>
        </form>
      )}
    </Section>
  );
}

/** Kehadiran event: penghitung langsung, ringkasan, cara masuk, check-in manual. */
export default function Attendance() {
  const { event, orgId } = useEventOutlet();
  const me = usePanelMe();
  const demo = Boolean(me.data?.is_demo);
  const summary = useAttendanceSummary(orgId, event.id, 15_000);
  const s = summary.data;
  const methods = Object.entries(s?.by_entry_method ?? {});
  return (
    <div className="flex flex-col gap-8">
      <Section title={pt("att.title")}>
        <div className="grid gap-4 lg:grid-cols-[2fr_3fr]">
          <LiveAttendance orgId={orgId} eventId={event.id} demo={demo} />
          {summary.isPending ? (
            <LoadingBlock rows={1} />
          ) : summary.isError ? (
            <ErrorState error={summary.error} onRetry={() => void summary.refetch()} />
          ) : s ? (
            <div className="grid grid-cols-2 gap-4">
              <KpiCard label={pt("att.notAttended")} value={s.not_attended} />
              <KpiCard label={pt("att.rejections")} value={s.rejections} />
              <KpiCard label={pt("att.unsynced")} value={s.tickets_unsynced} />
              <KpiCard label={pt("att.certificates")} value={s.certificates} />
            </div>
          ) : null}
        </div>
        {s?.last_scan_at ? (
          <p className="text-sm text-muted-foreground">
            {pt("att.lastScan", { jam: formatClock(s.last_scan_at) })}
          </p>
        ) : null}
        {methods.length > 0 ? (
          <div className="flex flex-col gap-2">
            <h3 className="font-bold">{pt("att.byMethod")}</h3>
            <ul className="flex flex-wrap gap-3">
              {methods.map(([method, n]) => (
                <li
                  key={method}
                  className="rounded-md border border-border bg-card px-3 py-2 text-sm"
                >
                  <span className="font-bold">{entryMethodLabel(method)}</span>{" "}
                  <span className="tabular-nums">{formatNumber(n)}</span>
                </li>
              ))}
            </ul>
          </div>
        ) : null}
      </Section>
      {event.status === "published" ? <ManualCheckin orgId={orgId} eventId={event.id} /> : null}
    </div>
  );
}
