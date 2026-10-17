import { ArrowUUpLeftIcon, CheckCircleIcon, CheckIcon } from "@phosphor-icons/react";
import { useState } from "react";
import { errorMessage } from "@/api/client";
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
import { PageHeader, segmentClass, segmentTrackClass, tableButtonClass } from "@/features/panel/ui";
import { formatDateTime, formatRupiah } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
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
      cell: (r) => (
        <span className="font-bold whitespace-nowrap">
          {formatRupiah(r.amount, { zeroAsFree: false })}
        </span>
      ),
    },
    { key: "reason", header: pt("refund.col.reason"), cell: (r) => r.reason },
    {
      key: "status",
      header: pt("refund.col.status"),
      cell: (r) =>
        r.status === "completed" ? (
          <div className="flex flex-col items-start gap-1">
            {/* Selesai = status akhir, gaya netral bergaris putus (kontrak arah B). */}
            <ToneBadge
              tone="neutral"
              label={pt("refund.completed")}
              icon={CheckCircleIcon}
              size="sm"
            />
            {r.completed_at ? (
              <span className="text-xs text-muted-foreground">
                {pt("refund.completedAt", { waktu: formatDateTime(r.completed_at) })}
              </span>
            ) : null}
            {r.note ? <span className="text-xs text-muted-foreground">{r.note}</span> : null}
          </div>
        ) : (
          <Button size="sm" variant="outline" className={tableButtonClass} onClick={() => open(r)}>
            <CheckIcon aria-hidden="true" />
            {pt("refund.mark")}
          </Button>
        ),
    },
  ];

  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={pt("refund.title")} />
      <div className="-mx-4 -my-1 overflow-x-auto px-4 py-1 sm:-mx-1 sm:px-1">
        <div role="tablist" aria-label={pt("refund.title")} className={segmentTrackClass}>
          {(["pending", "completed"] as const).map((s) => (
            <button
              key={s}
              type="button"
              role="tab"
              aria-selected={status === s}
              onClick={() => setStatus(s)}
              className={segmentClass(status === s)}
            >
              {s === "pending" ? pt("refund.pending") : pt("refund.completed")}
            </button>
          ))}
        </div>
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
                nominal: formatRupiah(target.amount, { zeroAsFree: false }),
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
