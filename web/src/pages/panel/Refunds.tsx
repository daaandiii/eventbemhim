import { ArrowUUpLeftIcon } from "@phosphor-icons/react";
import { useState } from "react";
import { errorMessage } from "@/api/client";
import { PageHeading } from "@/components/PageHeading";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import { useCompleteRefund, useRefunds } from "@/features/panel/api";
import { ToneBadge } from "@/features/panel/components";
import type { Refund } from "@/features/panel/types";
import { formatDateTime, formatRupiah } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { useOrgId } from "@/pages/panel/guard";

/** Pengembalian dana: daftar menunggu/selesai, tandai sudah dikembalikan + catatan wajib. */
export default function Refunds() {
  usePageTitle(pt("refund.title"));
  const orgId = useOrgId();
  const [status, setStatus] = useState<"pending" | "completed">("pending");
  const refunds = useRefunds(orgId, status);
  const complete = useCompleteRefund(orgId);
  const [target, setTarget] = useState<Refund | null>(null);
  const [note, setNote] = useState("");
  const [method, setMethod] = useState("");
  const [error, setError] = useState("");

  const open = (r: Refund) => {
    setTarget(r);
    setNote("");
    setMethod("");
    setError("");
  };

  const columns: Column<Refund>[] = [
    {
      key: "participant",
      header: pt("refund.col.participant"),
      primary: true,
      cell: (r) => <span className="font-bold">{r.participant_name}</span>,
    },
    { key: "event", header: pt("refund.col.event"), cell: (r) => r.event_title },
    {
      key: "amount",
      header: pt("refund.col.amount"),
      numeric: true,
      cell: (r) => formatRupiah(r.amount),
    },
    { key: "reason", header: pt("refund.col.reason"), cell: (r) => r.reason },
    {
      key: "status",
      header: pt("refund.col.status"),
      cell: (r) =>
        r.status === "completed" ? (
          <div className="flex flex-col gap-1">
            <ToneBadge tone="success" label={pt("refund.completed")} size="sm" />
            {r.completed_at ? (
              <span className="text-xs text-muted-foreground">
                {pt("refund.completedAt", { waktu: formatDateTime(r.completed_at) })}
              </span>
            ) : null}
            {r.note ? <span className="text-xs text-muted-foreground">{r.note}</span> : null}
          </div>
        ) : (
          <Button size="sm" variant="outline" onClick={() => open(r)}>
            {pt("refund.mark")}
          </Button>
        ),
    },
  ];

  return (
    <div className="flex flex-col gap-6">
      <PageHeading>{pt("refund.title")}</PageHeading>
      <div role="tablist" aria-label={pt("refund.title")} className="flex gap-2">
        {(["pending", "completed"] as const).map((s) => (
          <button
            key={s}
            type="button"
            role="tab"
            aria-selected={status === s}
            onClick={() => setStatus(s)}
            className={cn(
              "min-h-11 rounded-md border px-4 text-sm font-bold",
              status === s
                ? "border-primary bg-primary text-primary-foreground"
                : "border-input bg-card hover:bg-muted",
            )}
          >
            {s === "pending" ? pt("refund.pending") : pt("refund.completed")}
          </button>
        ))}
      </div>
      {refunds.isPending ? (
        <LoadingBlock rows={2} />
      ) : refunds.isError ? (
        <ErrorState error={refunds.error} onRetry={() => void refunds.refetch()} />
      ) : refunds.data.items.length === 0 ? (
        <EmptyState icon={ArrowUUpLeftIcon} body={pt("refund.empty")} />
      ) : (
        <DataTable
          caption={pt("refund.title")}
          columns={columns}
          rows={refunds.data.items}
          rowKey={(r) => r.id}
        />
      )}
      <ConfirmDialog
        open={target !== null}
        onOpenChange={(o) => (!o ? setTarget(null) : undefined)}
        title={pt("refund.mark.title")}
        description={
          target
            ? pt("refund.mark.body", {
                nama: target.participant_name,
                nominal: formatRupiah(target.amount),
              })
            : undefined
        }
        confirmLabel={pt("refund.mark")}
        loading={complete.isPending}
        onConfirm={async () => {
          if (!target) return;
          if (!note.trim()) {
            setError(pt("refund.noteRequired"));
            return;
          }
          try {
            await complete.mutateAsync({ id: target.id, note: note.trim(), method: method.trim() });
            toast(pt("refund.done"));
            setTarget(null);
          } catch (err) {
            setError(errorMessage(err));
          }
        }}
      >
        <div className="flex flex-col gap-4">
          <Field label={pt("refund.method")} optional help={pt("refund.methodHelp")}>
            {(p) => (
              <Input
                {...p}
                value={method}
                maxLength={60}
                onChange={(e) => setMethod(e.target.value)}
              />
            )}
          </Field>
          <Field label={pt("refund.note")} help={pt("refund.noteHelp")} error={error || undefined}>
            {(p) => (
              <Input
                {...p}
                value={note}
                maxLength={500}
                onChange={(e) => setNote(e.target.value)}
              />
            )}
          </Field>
        </div>
      </ConfirmDialog>
    </div>
  );
}
