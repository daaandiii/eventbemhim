import { CalendarIcon, PlusIcon } from "@phosphor-icons/react";
import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import { useCreateEvent, useOrgEvents } from "@/features/panel/api";
import { EventStatusBadge } from "@/features/panel/components";
import { EventForm } from "@/features/panel/EventForm";
import { useOrgContact } from "@/features/panel/event/api";
import { eventWarnings } from "@/features/panel/event/warnings";
import { RoleNotice } from "@/features/panel/RoleNotice";
import type { EventStatus, OrgEvent } from "@/features/panel/types";
import { fieldLabelClass, PageHeader, selectClass, tableLinkClass } from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { formatDateTime, formatNumber, formatRupiah } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { panelPath, useOrgId } from "@/pages/panel/guard";

const STATUSES: (EventStatus | "")[] = ["", "draft", "published", "closed", "cancelled"];

/** Daftar event org + buat event (draf). */
export default function Events() {
  usePageTitle(pt("events.title"));
  const orgId = useOrgId();
  const navigate = useNavigate();
  const [status, setStatus] = useState<EventStatus | "">("");
  const [creating, setCreating] = useState(false);
  const events = useOrgEvents(orgId, status);
  const create = useCreateEvent(orgId);
  const orgContact = useOrgContact(creating ? orgId : "");
  const canManage = useOrgRole(orgId).can("manageEvent");

  const columns: Column<OrgEvent>[] = [
    {
      key: "title",
      header: pt("events.col.title"),
      primary: true,
      cell: (e) => (
        <Link to={panelPath(orgId, `events/${e.id}`)} className={tableLinkClass}>
          {e.title}
        </Link>
      ),
    },
    {
      key: "schedule",
      header: pt("events.col.schedule"),
      cell: (e) => `${formatDateTime(e.starts_at)}`,
    },
    {
      key: "status",
      header: pt("events.col.status"),
      cell: (e) => <EventStatusBadge status={e.status} />,
    },
    {
      key: "seats",
      header: pt("events.col.seats"),
      numeric: true,
      cell: (e) => `${formatNumber(e.seats_taken)}/${formatNumber(e.capacity)}`,
    },
    {
      key: "price",
      header: pt("events.col.price"),
      numeric: true,
      cell: (e) => (e.price_idr === 0 ? pt("common.free") : formatRupiah(e.price_idr)),
    },
  ];

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={pt("events.title")}
        actions={
          canManage ? (
            <Button onClick={() => setCreating(true)}>
              <PlusIcon aria-hidden="true" weight="bold" />
              {pt("events.new")}
            </Button>
          ) : undefined
        }
      />
      <RoleNotice orgId={orgId} action="manageEvent" />
      <label className={cn(fieldLabelClass, "max-w-xs")}>
        {pt("events.filter")}
        <select
          value={status}
          onChange={(e) => setStatus(e.target.value as EventStatus | "")}
          className={selectClass}
        >
          {STATUSES.map((s) => (
            <option key={s || "all"} value={s}>
              {s ? pt(`event.status.${s}`) : pt("events.filter.all")}
            </option>
          ))}
        </select>
      </label>
      {events.isPending ? (
        <LoadingBlock rows={3} />
      ) : events.isError ? (
        <ErrorState error={events.error} onRetry={() => void events.refetch()} />
      ) : events.data.items.length === 0 ? (
        <EmptyState icon={CalendarIcon} body={pt("events.empty")} />
      ) : (
        <DataTable
          caption={pt("events.title")}
          columns={columns}
          rows={events.data.items}
          rowKey={(e) => e.id}
        />
      )}
      <Dialog open={creating} onOpenChange={setCreating} title={pt("events.new")} size="form">
        {creating ? (
          <EventForm
            submitLabel={pt("event.form.saveDraft")}
            pending={create.isPending}
            onCancel={() => setCreating(false)}
            orgContact={orgContact.data}
            orgContactLoading={orgContact.isPending && orgContact.fetchStatus !== "idle"}
            onSubmit={async (input) => {
              const created = await create.mutateAsync(input);
              toast(pt("event.created"));
              setCreating(false);
              // Peringatan non-blokir (mis. harga di bawah Rp10.000) tampil di ringkasan event.
              navigate(panelPath(orgId, `events/${created.id}`), {
                state: { warnings: eventWarnings(created) },
              });
            }}
          />
        ) : null}
      </Dialog>
    </div>
  );
}
