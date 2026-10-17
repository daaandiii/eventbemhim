import {
  BracketsCurlyIcon,
  FileCsvIcon,
  HandCoinsIcon,
  MagnifyingGlassIcon,
  PrinterIcon,
  ShieldCheckIcon,
  UsersThreeIcon,
} from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { Link } from "react-router";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { JourneyBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import { regStatusLabel } from "@/features/panel/format";
import {
  type AttendanceFilter,
  downloadParticipantExport,
  exportQuery,
  useParticipantList,
} from "@/features/panel/participants/api";
import { exportErrorMessage } from "@/features/panel/participants/format";
import { ManualPaymentDialog } from "@/features/panel/participants/ManualPaymentDialog";
import { PrintAttendance } from "@/features/panel/participants/PrintAttendance";
import { RoleNotice } from "@/features/panel/RoleNotice";
import type { ParticipantRow, RegStatus } from "@/features/panel/types";
import {
  Card,
  FormError,
  fieldLabelClass,
  Section,
  selectClass,
  tableButtonClass,
  tableLinkClass,
} from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { formatDateTime } from "@/lib/idfmt";
import { cn } from "@/lib/utils";
import { useEventOutlet } from "@/pages/panel/EventLayout";
import { panelPath } from "@/pages/panel/guard";

const STATUSES: (RegStatus | "")[] = [
  "",
  "pending_payment",
  "confirmed",
  "expired",
  "cancelled",
  "refunded",
];

const ATTENDANCE: { value: AttendanceFilter; key: "all" | "present" | "none" }[] = [
  { value: "", key: "all" },
  { value: "present", key: "present" },
  { value: "none", key: "none" },
];

/**
 * Tabel peserta event: email dimasking, filter status dan kehadiran, cari nama/email/kode tiket,
 * ekspor CSV/JSON, cetak daftar hadir, pembayaran manual untuk pendaftaran menunggu bayar.
 */
export default function Participants() {
  const { event, orgId } = useEventOutlet();
  const [status, setStatus] = useState<RegStatus | "">("");
  const [attendance, setAttendance] = useState<AttendanceFilter>("");
  const [draft, setDraft] = useState("");
  const [q, setQ] = useState("");
  const [exporting, setExporting] = useState<"" | "csv" | "json">("");
  const [exportError, setExportError] = useState("");
  const [printing, setPrinting] = useState(false);
  const [manualFor, setManualFor] = useState<ParticipantRow | null>(null);
  const list = useParticipantList(orgId, event.id, { status, attendance, q });
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];
  const paid = !event.is_free;
  const role = useOrgRole(orgId);
  const canExport = role.can("exportParticipants");
  const canManual = role.can("finance");

  const columns: Column<ParticipantRow>[] = [
    {
      key: "name",
      header: pt("participants.col.name"),
      primary: true,
      cell: (r) => <span className="font-bold">{r.full_name}</span>,
    },
    {
      key: "email",
      header: pt("participants.col.email"),
      cell: (r) => <span className="font-mono text-[13px] text-meta">{r.email_masked}</span>,
    },
    { key: "status", header: pt("participants.filter"), cell: (r) => regStatusLabel(r.status) },
    {
      key: "journey",
      header: pt("participants.col.journey"),
      cell: (r) => <JourneyBadge journey={r.journey} size="sm" />,
    },
    {
      key: "checkin",
      header: pt("participants.col.checkin"),
      cell: (r) => (r.checked_in_at ? `${formatDateTime(r.checked_in_at)}` : "-"),
    },
    {
      key: "p360",
      header: pt("pp.col.action"),
      cell: (r) => (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <Link to={panelPath(orgId, `peserta/${r.user_id}`)} className={tableLinkClass}>
            {pt("p360.open")}
          </Link>
          {paid && canManual && r.status === "pending_payment" ? (
            <Button
              variant="outline"
              size="sm"
              className={tableButtonClass}
              onClick={() => setManualFor(r)}
              aria-label={`${pt("pp.manual.open")}: ${r.full_name}`}
            >
              <HandCoinsIcon aria-hidden="true" />
              {pt("pp.manual.open")}
            </Button>
          ) : null}
        </div>
      ),
    },
  ];

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setQ(draft.trim());
  };

  const doExport = async (format: "csv" | "json") => {
    setExportError("");
    setExporting(format);
    try {
      await downloadParticipantExport(
        orgId,
        event.id,
        event.slug,
        format,
        exportQuery(status, attendance),
      );
      toast(pt("pp.export.done"));
    } catch (err) {
      setExportError(exportErrorMessage(err));
    } finally {
      setExporting("");
    }
  };

  const attended = exportQuery("", attendance).attended as "true" | "false" | undefined;

  return (
    <Section title={pt("participants.title")}>
      <div className="flex flex-col gap-3 rounded-3xl bg-card p-4 shadow-card md:p-5">
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-[16rem_14rem_1fr] lg:items-start">
          <label className={fieldLabelClass}>
            {pt("participants.filter")}
            <select
              value={status}
              onChange={(e) => setStatus(e.target.value as RegStatus | "")}
              className={selectClass}
            >
              {STATUSES.map((s) => (
                <option key={s || "all"} value={s}>
                  {s ? regStatusLabel(s) : pt("events.filter.all")}
                </option>
              ))}
            </select>
          </label>
          <label className={fieldLabelClass}>
            {pt("pp.attendance.label")}
            <select
              value={attendance}
              onChange={(e) => setAttendance(e.target.value as AttendanceFilter)}
              className={selectClass}
            >
              {ATTENDANCE.map((a) => (
                <option key={a.key} value={a.value}>
                  {pt(`pp.attendance.${a.key}`)}
                </option>
              ))}
            </select>
          </label>
          <form onSubmit={submit} className="flex flex-col gap-1.5 sm:col-span-2 lg:col-span-1">
            <label className="text-sm font-bold text-foreground" htmlFor="participant-search">
              {pt("pp.search.label")}
            </label>
            <div className="flex flex-col gap-2 sm:flex-row">
              <div className="relative min-w-0 flex-1">
                <MagnifyingGlassIcon
                  aria-hidden="true"
                  weight="bold"
                  className="pointer-events-none absolute top-1/2 left-4 size-5 -translate-y-1/2 text-muted-foreground"
                />
                <Input
                  id="participant-search"
                  type="search"
                  placeholder={pt("pp.search.placeholder")}
                  aria-describedby="participant-search-help"
                  value={draft}
                  maxLength={100}
                  onChange={(e) => setDraft(e.target.value)}
                  className="pl-11"
                />
              </div>
              <Button type="submit" variant="secondary" block="mobile">
                {pt("audit.apply")}
              </Button>
            </div>
            <p id="participant-search-help" className="text-sm font-normal text-muted-foreground">
              {pt("pp.search.help")}
            </p>
          </form>
        </div>
      </div>

      <Card title={pt("pp.export.title")} as="h3">
        <p className="max-w-[68ch] text-sm text-muted-foreground">{pt("pp.export.body")}</p>
        {exportError ? <FormError>{exportError}</FormError> : null}
        <RoleNotice orgId={orgId} action="exportParticipants" />
        {canExport ? (
          <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap">
            <Button
              variant="secondary"
              size="sm"
              loading={exporting === "csv"}
              disabled={exporting !== ""}
              onClick={() => void doExport("csv")}
            >
              <FileCsvIcon aria-hidden="true" />
              {pt("pp.export.csv")}
            </Button>
            <Button
              variant="secondary"
              size="sm"
              loading={exporting === "json"}
              disabled={exporting !== ""}
              onClick={() => void doExport("json")}
            >
              <BracketsCurlyIcon aria-hidden="true" />
              {pt("pp.export.json")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              aria-expanded={printing}
              onClick={() => setPrinting((v) => !v)}
            >
              <PrinterIcon aria-hidden="true" />
              {pt("pp.export.print")}
            </Button>
          </div>
        ) : null}
        {canExport ? <p className="text-sm text-muted-foreground">{pt("pp.export.hint")}</p> : null}
      </Card>

      {printing && canExport ? (
        <PrintAttendance
          orgId={orgId}
          eventId={event.id}
          attended={attended}
          onClose={() => setPrinting(false)}
        />
      ) : null}

      <p className="flex items-center gap-2 text-sm text-muted-foreground">
        <ShieldCheckIcon aria-hidden="true" weight="bold" className="size-4 shrink-0" />
        {pt("participants.emailMasked")}
      </p>
      {list.isPending ? (
        <LoadingBlock rows={3} />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => void list.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState icon={UsersThreeIcon} body={pt("participants.empty")} />
      ) : (
        <>
          <DataTable
            caption={pt("participants.title")}
            columns={columns}
            rows={rows}
            rowKey={(r) => r.registration_id}
          />
          {list.hasNextPage ? (
            <Button
              variant="secondary"
              className={cn("w-fit")}
              loading={list.isFetchingNextPage}
              onClick={() => void list.fetchNextPage()}
            >
              {pt("participants.loadMore")}
            </Button>
          ) : null}
        </>
      )}
      {manualFor ? (
        <ManualPaymentDialog
          open={Boolean(manualFor)}
          onOpenChange={(o) => {
            if (!o) setManualFor(null);
          }}
          orgId={orgId}
          eventId={event.id}
          registrationId={manualFor.registration_id}
          participantName={manualFor.full_name}
        />
      ) : null}
    </Section>
  );
}
