import { MagnifyingGlassIcon, ShieldCheckIcon, UsersThreeIcon } from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { Link } from "react-router";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { JourneyBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { pt } from "@/copy/panel";
import { useParticipants } from "@/features/panel/api";
import { regStatusLabel } from "@/features/panel/format";
import type { ParticipantRow, RegStatus } from "@/features/panel/types";
import { fieldLabelClass, Section, selectClass, tableLinkClass } from "@/features/panel/ui";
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

/** Tabel peserta event: email dimasking, filter status, cari, tautan view 360. */
export default function Participants() {
  const { event, orgId } = useEventOutlet();
  const [status, setStatus] = useState<RegStatus | "">("");
  const [draft, setDraft] = useState("");
  const [q, setQ] = useState("");
  const list = useParticipants(orgId, event.id, status, q);
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];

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
      header: pt("p360.open"),
      cell: (r) => (
        <Link to={panelPath(orgId, `peserta/${r.user_id}`)} className={tableLinkClass}>
          {pt("p360.open")}
        </Link>
      ),
    },
  ];

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setQ(draft.trim());
  };

  return (
    <Section title={pt("participants.title")}>
      <div className="flex flex-col gap-3 rounded-3xl bg-card p-4 shadow-card md:flex-row md:items-end md:p-5">
        <label className={cn(fieldLabelClass, "md:w-64")}>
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
        <form onSubmit={submit} className="flex flex-1 flex-col gap-2 sm:flex-row">
          <label className="sr-only" htmlFor="participant-search">
            {pt("participants.search")}
          </label>
          <div className="relative min-w-0 flex-1">
            <MagnifyingGlassIcon
              aria-hidden="true"
              weight="bold"
              className="pointer-events-none absolute top-1/2 left-4 size-5 -translate-y-1/2 text-muted-foreground"
            />
            <Input
              id="participant-search"
              type="search"
              placeholder={pt("participants.search")}
              value={draft}
              maxLength={100}
              onChange={(e) => setDraft(e.target.value)}
              className="pl-11"
            />
          </div>
          <Button type="submit" variant="secondary" block="mobile">
            {pt("audit.apply")}
          </Button>
        </form>
      </div>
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
              className="w-fit"
              loading={list.isFetchingNextPage}
              onClick={() => void list.fetchNextPage()}
            >
              {pt("participants.loadMore")}
            </Button>
          ) : null}
        </>
      )}
    </Section>
  );
}
