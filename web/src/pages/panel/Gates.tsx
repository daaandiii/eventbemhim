import { DeviceMobileIcon, PlusIcon, ProhibitIcon } from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { errorMessage } from "@/api/client";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { ConfirmDialog, Dialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import { useCreateGate, useGates, useRevokeGate } from "@/features/panel/api";
import { DeviceStatusBadge, EnrollPanel, ScanFeed } from "@/features/panel/components";
import { RoleNotice } from "@/features/panel/RoleNotice";
import type { Device, DeviceCreated } from "@/features/panel/types";
import { FormError, Section, tableButtonClass } from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { datetimeLocalToIso, formatDateTime } from "@/lib/idfmt";
import { useEventOutlet } from "@/pages/panel/EventLayout";

function AddDeviceForm({
  pending,
  onSubmit,
  onCancel,
}: {
  pending: boolean;
  onSubmit: (input: { label: string; valid_from?: string; valid_until?: string }) => Promise<void>;
  onCancel: () => void;
}) {
  const [label, setLabel] = useState("");
  const [from, setFrom] = useState("");
  const [until, setUntil] = useState("");
  const [error, setError] = useState("");
  const [formError, setFormError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setFormError("");
    if (!label.trim() || label.trim().length > 60) {
      setError(pt("device.labelHelp"));
      return;
    }
    setError("");
    try {
      await onSubmit({
        label: label.trim(),
        valid_from: from ? datetimeLocalToIso(from) : undefined,
        valid_until: until ? datetimeLocalToIso(until) : undefined,
      });
    } catch (err) {
      setFormError(errorMessage(err));
    }
  };
  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-4">
      {formError ? <FormError>{formError}</FormError> : null}
      <Field label={pt("device.label")} help={pt("device.labelHelp")} error={error}>
        {(p) => (
          <Input {...p} value={label} maxLength={60} onChange={(e) => setLabel(e.target.value)} />
        )}
      </Field>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label={pt("device.validFrom")} optional help={pt("device.windowHelp")}>
          {(p) => (
            <Input
              {...p}
              type="datetime-local"
              value={from}
              onChange={(e) => setFrom(e.target.value)}
            />
          )}
        </Field>
        <Field label={pt("device.validUntil")} optional>
          {(p) => (
            <Input
              {...p}
              type="datetime-local"
              value={until}
              onChange={(e) => setUntil(e.target.value)}
            />
          )}
        </Field>
      </div>
      <div className="flex flex-col-reverse gap-3 pt-2 sm:flex-row sm:justify-end">
        <Button type="button" variant="secondary" onClick={onCancel}>
          {pt("common.back")}
        </Button>
        <Button type="submit" loading={pending}>
          {pt("device.add")}
        </Button>
      </div>
    </form>
  );
}

/** Gerbang & perangkat: buat perangkat (QR enroll + tautan + kode), daftar, cabut, pemindaian terbaru. */
export default function Gates() {
  const { event, orgId } = useEventOutlet();
  const gates = useGates(orgId, event.id);
  const create = useCreateGate(orgId, event.id);
  const revoke = useRevokeGate(orgId, event.id);
  const [adding, setAdding] = useState(false);
  const [created, setCreated] = useState<DeviceCreated | null>(null);
  const [target, setTarget] = useState<Device | null>(null);
  const canGate = useOrgRole(orgId).can("gate");
  const canAdd = event.status === "published";

  const columns: Column<Device>[] = [
    {
      key: "label",
      header: pt("device.col.label"),
      primary: true,
      cell: (d) => <span className="font-bold">{d.label}</span>,
    },
    {
      key: "status",
      header: pt("device.col.status"),
      cell: (d) => <DeviceStatusBadge status={d.status} />,
    },
    {
      key: "window",
      header: pt("device.col.window"),
      cell: (d) => `${formatDateTime(d.valid_from)} sampai ${formatDateTime(d.valid_until)}`,
    },
    {
      key: "seen",
      header: pt("device.col.lastSeen"),
      cell: (d) => (d.last_seen_at ? `${formatDateTime(d.last_seen_at)}` : pt("device.never")),
    },
    {
      key: "actions",
      header: pt("device.col.actions"),
      cell: (d) =>
        canGate && (d.status === "active" || d.status === "pending_enroll") ? (
          <Button
            variant="destructive"
            size="sm"
            className={tableButtonClass}
            onClick={() => setTarget(d)}
          >
            <ProhibitIcon aria-hidden="true" />
            {pt("device.revoke")}
          </Button>
        ) : (
          "-"
        ),
    },
  ];

  return (
    <div className="flex flex-col gap-8">
      <Section
        title={pt("gates.title")}
        actions={
          canGate ? (
            <Button onClick={() => setAdding(true)} disabled={!canAdd}>
              <PlusIcon aria-hidden="true" weight="bold" />
              {pt("device.add")}
            </Button>
          ) : undefined
        }
      >
        <RoleNotice orgId={orgId} action="gate" />
        {!canAdd ? <Alert tone="info" title={pt("device.notActive")} /> : null}
        {gates.isPending ? (
          <LoadingBlock rows={2} />
        ) : gates.isError ? (
          <ErrorState error={gates.error} onRetry={() => void gates.refetch()} />
        ) : gates.data.items.length === 0 ? (
          <EmptyState icon={DeviceMobileIcon} body={pt("device.empty")} />
        ) : (
          <DataTable
            caption={pt("gates.title")}
            columns={columns}
            rows={gates.data.items}
            rowKey={(d) => d.id}
          />
        )}
      </Section>

      <ScanFeed orgId={orgId} eventId={event.id} />

      <Dialog
        open={adding || created !== null}
        onOpenChange={(open) => {
          if (!open) {
            setAdding(false);
            setCreated(null);
          }
        }}
        title={
          created ? pt("device.enroll.title", { label: created.device.label }) : pt("device.add")
        }
        size="form"
      >
        {created ? (
          <EnrollPanel created={created} />
        ) : adding ? (
          <AddDeviceForm
            pending={create.isPending}
            onCancel={() => setAdding(false)}
            onSubmit={async (input) => {
              const res = await create.mutateAsync(input);
              setAdding(false);
              setCreated(res);
            }}
          />
        ) : null}
      </Dialog>

      <ConfirmDialog
        open={target !== null}
        onOpenChange={(open) => (!open ? setTarget(null) : undefined)}
        destructive
        title={pt("device.revoke.title", { label: target?.label ?? "" })}
        description={pt("device.revoke.body")}
        confirmLabel={pt("device.revoke")}
        loading={revoke.isPending}
        onConfirm={async () => {
          if (!target) return;
          try {
            await revoke.mutateAsync(target.id);
            toast(pt("device.revoked"));
            setTarget(null);
          } catch (err) {
            toast(errorMessage(err), "danger");
          }
        }}
      />
    </div>
  );
}
