import {
  ArrowsClockwiseIcon,
  CertificateIcon,
  FilePdfIcon,
  type Icon,
  IdentificationCardIcon,
  LockIcon,
  UserMinusIcon,
  WarningCircleIcon,
} from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import { errorMessage } from "@/api/client";
import { Alert, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Checkbox } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import { previewCertificate } from "@/features/panel/api";
import { useCloseEventX, useCloseInfoX } from "@/features/panel/event/api";
import { problemCode, problemText } from "@/features/panel/event/errors";
import type { CloseInfo, OrgEvent } from "@/features/panel/types";
import { FormError } from "@/features/panel/ui";
import { formatDateTime, formatNumber } from "@/lib/idfmt";
import { cn } from "@/lib/utils";

type CloseRow = { key: string; text: string; icon: Icon; warn: boolean };

/**
 * Isi dialog tutup event yang informatif (tidak memblokir): N hadir, M absen, K nama, tiket.
 * Baris yang perlu dicek memakai latar kuning, ikon peringatan, dan teks tebal.
 */
export function CloseSummary({ info, onPreview }: { info: CloseInfo; onPreview?: () => void }) {
  const rows: CloseRow[] = [
    {
      key: "attended",
      text: pt("event.close.attended", { n: formatNumber(info.attended) }),
      icon: CertificateIcon,
      warn: false,
    },
    {
      key: "absent",
      text: pt("event.close.absent", { n: formatNumber(info.absent) }),
      icon: UserMinusIcon,
      warn: false,
    },
    {
      key: "names",
      text: pt("event.close.names", { n: formatNumber(info.names_to_check) }),
      icon: IdentificationCardIcon,
      warn: info.names_to_check > 0,
    },
    {
      key: "unsynced",
      text: pt("event.close.unsynced", { n: formatNumber(info.tickets_unsynced) }),
      icon: ArrowsClockwiseIcon,
      warn: info.tickets_unsynced > 0,
    },
  ];
  return (
    <div className="flex flex-col gap-4">
      <ul className="flex flex-col gap-2 text-base">
        {rows.map((row) => {
          const RowIcon = row.warn ? WarningCircleIcon : row.icon;
          return (
            <li
              key={row.key}
              className={cn(
                "flex items-center gap-3 rounded-2xl px-3 py-2.5",
                row.warn ? "bg-warning-subtle font-bold text-warning" : "bg-muted text-foreground",
              )}
            >
              <span
                aria-hidden="true"
                className={cn(
                  "inline-flex size-9 shrink-0 items-center justify-center rounded-md",
                  row.warn ? "bg-white/70" : "bg-card text-primary",
                )}
              >
                <RowIcon weight="bold" className="size-5" />
              </span>
              <span>{row.text}</span>
            </li>
          );
        })}
      </ul>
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
export async function openCertificatePreview(orgId: string, eventId: string) {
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

/**
 * Dialog tutup event (BL-31): GET close memberi can_close dan early_close. Sebelum mulai tombol
 * nonaktif; sebelum selesai wajib centang konfirmasi dan POST {confirm_early:true}. Galat 409
 * EVENT_NOT_STARTED / EARLY_CLOSE_CONFIRMATION_REQUIRED tampil di dialog lalu info dimuat ulang.
 * Backend lama tanpa can_close/early_close: dianggap boleh ditutup tanpa konfirmasi.
 */
export function CloseEventDialog({
  open,
  onOpenChange,
  orgId,
  event,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  orgId: string;
  event: OrgEvent;
}) {
  const info = useCloseInfoX(orgId, event.id, open);
  const close = useCloseEventX(orgId, event.id);
  const [ack, setAck] = useState(false);
  const [ackError, setAckError] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) {
      setAck(false);
      setAckError("");
      setError("");
    }
  }, [open]);

  const data = info.data;
  const canClose = data ? data.can_close !== false : false;
  const early = data?.early_close === true;
  const lead = data?.messages?.[0];

  const confirm = async () => {
    setError("");
    if (early && !ack) {
      setAckError(pt("event.close.early.required"));
      return;
    }
    try {
      await close.mutateAsync({ confirmEarly: early && ack });
      toast(pt("event.close.done"));
      onOpenChange(false);
    } catch (err) {
      const code = problemCode(err);
      setError(problemText(err));
      if (code === "EVENT_NOT_STARTED" || code === "EARLY_CLOSE_CONFIRMATION_REQUIRED") {
        void info.refetch();
      }
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={pt("event.close.title", { event: event.title })}
      description={
        data ? pt("event.close.auto", { waktu: formatDateTime(data.auto_close_at) }) : undefined
      }
      footer={
        <>
          <Button variant="secondary" onClick={() => onOpenChange(false)}>
            {t("btn.cancel")}
          </Button>
          <Button
            variant="destructive-solid"
            onClick={() => void confirm()}
            loading={close.isPending}
            loadingText={t("loading.processing")}
            disabled={!data || !canClose}
          >
            <LockIcon aria-hidden="true" />
            {pt("event.close.btn")}
          </Button>
        </>
      }
    >
      {info.isError ? (
        <ErrorState error={info.error} onRetry={() => void info.refetch()} />
      ) : !data ? (
        <LoadingBlock rows={1} />
      ) : (
        <div className="flex flex-col gap-4">
          {!canClose ? (
            <Alert tone="info" title={lead ?? pt("event.close.notStarted")}>
              {data.starts_at
                ? pt("event.close.startsAt", { waktu: formatDateTime(data.starts_at) })
                : null}
            </Alert>
          ) : early ? (
            <Alert tone="warning" title={pt("event.close.early.title")}>
              {lead ?? pt("event.close.early.fallback", { waktu: formatDateTime(data.ends_at) })}
            </Alert>
          ) : null}
          <CloseSummary
            info={data}
            onPreview={() => void openCertificatePreview(orgId, event.id)}
          />
          {early && canClose ? (
            <Checkbox
              label={pt("event.close.early.confirm")}
              checked={ack}
              error={ackError}
              onChange={(e) => {
                setAck(e.target.checked);
                if (e.target.checked) setAckError("");
              }}
            />
          ) : null}
          {error ? <FormError>{error}</FormError> : null}
        </div>
      )}
    </Dialog>
  );
}
