import { ImageIcon, TrashIcon, UploadSimpleIcon } from "@phosphor-icons/react";
import { type ChangeEvent, useEffect, useId, useRef, useState } from "react";
import { ApiError } from "@/api/client";
import { Alert } from "@/components/States";
import { Button, buttonVariants } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import {
  POSTER_MAX_BYTES,
  POSTER_TYPES,
  useDeletePoster,
  usePosterUrl,
  useUploadPoster,
} from "@/features/panel/event/api";
import { problemText } from "@/features/panel/event/errors";
import type { OrgEventX } from "@/features/panel/event/types";
import { RoleNotice } from "@/features/panel/RoleNotice";
import { Card, FormError } from "@/features/panel/ui";
import { cn } from "@/lib/utils";

/** Ukuran berkas ringkas: "1,4 MB" / "320 KB". */
export function formatBytes(n: number): string {
  if (n >= 1024 * 1024) {
    return `${(n / (1024 * 1024)).toLocaleString("id-ID", { maximumFractionDigits: 1 })} MB`;
  }
  return `${Math.max(1, Math.round(n / 1024)).toLocaleString("id-ID")} KB`;
}

/** Cek klien sebelum unggah, pesan sama dengan server (poster.go). null = lolos. */
export function posterFileError(file: File): string | null {
  if (!(POSTER_TYPES as readonly string[]).includes(file.type)) return pt("event.poster.format");
  if (file.size > POSTER_MAX_BYTES) return pt("event.poster.tooBig");
  if (file.size === 0) return pt("event.poster.empty");
  return null;
}

function uploadErrorText(err: unknown): string {
  // 413 dari gateway tidak ber-JSON; pakai pesan yang sama dengan server.
  if (err instanceof ApiError && err.status === 413 && !err.code) return pt("event.poster.tooBig");
  return problemText(err);
}

/**
 * Poster event di panel (BL-68): pratinjau rendisi penuh lewat GET panel (bukan poster.url publik,
 * karena poster draf belum publik), unggah PUT JPEG/PNG <= 2 MB, hapus DELETE. Unggah tidak
 * mengubah versi event, jadi form yang sedang terbuka tetap valid.
 */
export function PosterCard({
  orgId,
  event,
  canManage = true,
}: {
  orgId: string;
  event: OrgEventX;
  /** false: peran tidak boleh mengubah poster (BL-60), hanya pratinjau + penjelasan. */
  canManage?: boolean;
}) {
  const poster = event.poster ?? null;
  const locked = event.status === "closed" || event.status === "cancelled";
  const current = usePosterUrl(orgId, event.id, poster);
  const upload = useUploadPoster(orgId, event.id);
  const remove = useDeletePoster(orgId, event.id);
  const inputId = useId();
  const helpId = `${inputId}-help`;
  const inputRef = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [localUrl, setLocalUrl] = useState("");
  const [error, setError] = useState("");
  const [confirming, setConfirming] = useState(false);
  const busy = upload.isPending || remove.isPending;

  useEffect(() => () => (localUrl ? URL.revokeObjectURL(localUrl) : undefined), [localUrl]);
  const currentUrl = current.data;
  useEffect(() => () => (currentUrl ? URL.revokeObjectURL(currentUrl) : undefined), [currentUrl]);

  const clearSelection = () => {
    setFile(null);
    setLocalUrl("");
    if (inputRef.current) inputRef.current.value = "";
  };

  const onPick = (e: ChangeEvent<HTMLInputElement>) => {
    const picked = e.target.files?.[0];
    setError("");
    if (!picked) return;
    const problem = posterFileError(picked);
    if (problem) {
      clearSelection();
      setError(problem);
      return;
    }
    setFile(picked);
    setLocalUrl(URL.createObjectURL(picked));
  };

  const doUpload = async () => {
    if (!file) return;
    setError("");
    try {
      await upload.mutateAsync(file);
      toast(pt("event.poster.uploaded"));
      clearSelection();
    } catch (err) {
      setError(uploadErrorText(err));
    }
  };

  const doDelete = async () => {
    setError("");
    try {
      await remove.mutateAsync();
      toast(pt("event.poster.removed"));
      setConfirming(false);
    } catch (err) {
      setConfirming(false);
      setError(problemText(err));
    }
  };

  const ratio = poster ? `${poster.width} / ${poster.height}` : "4 / 5";

  return (
    <Card title={pt("event.poster.title")}>
      <div className="flex flex-col gap-4 md:flex-row md:items-start" aria-busy={busy || undefined}>
        <div className="w-full max-w-xs shrink-0">
          {localUrl ? (
            <img
              src={localUrl}
              alt={pt("event.poster.selectedAlt")}
              className="h-auto max-h-[420px] w-auto max-w-full rounded-2xl bg-muted object-contain"
            />
          ) : poster ? (
            current.isError ? (
              <p className="rounded-2xl bg-muted p-4 text-sm text-muted-foreground">
                {pt("event.poster.loadFailed")}
              </p>
            ) : currentUrl ? (
              <img
                src={currentUrl}
                width={poster.width}
                height={poster.height}
                alt={pt("event.poster.alt", { event: event.title })}
                className="h-auto max-h-[420px] w-auto max-w-full rounded-2xl bg-muted object-contain"
              />
            ) : (
              <div
                aria-hidden="true"
                className="w-full rounded-2xl bg-muted"
                style={{ aspectRatio: ratio }}
              />
            )
          ) : (
            <div
              className="flex w-full flex-col items-center justify-center gap-2 rounded-2xl bg-muted p-6 text-center text-sm text-muted-foreground"
              style={{ aspectRatio: ratio }}
            >
              <ImageIcon aria-hidden="true" weight="bold" className="size-8 text-primary" />
              {pt("event.poster.none")}
            </div>
          )}
          {poster && !localUrl ? (
            <p className="mt-2 text-[13px] text-muted-foreground">
              {pt("event.poster.dims", {
                w: poster.width,
                h: poster.height,
                ukuran: formatBytes(poster.size_bytes),
              })}
            </p>
          ) : null}
        </div>

        <div className="flex min-w-0 flex-1 flex-col gap-3">
          {locked ? (
            <Alert tone="info" title={pt("event.poster.locked")} />
          ) : !canManage ? (
            <RoleNotice orgId={orgId} action="manageEvent" />
          ) : (
            <>
              <p id={helpId} className="max-w-[60ch] text-sm text-muted-foreground">
                {pt("event.poster.help")}
              </p>
              <div className="flex flex-wrap items-center gap-2">
                <input
                  ref={inputRef}
                  id={inputId}
                  type="file"
                  accept="image/jpeg,image/png"
                  aria-describedby={helpId}
                  onChange={onPick}
                  disabled={busy}
                  className="peer sr-only"
                />
                <label
                  htmlFor={inputId}
                  className={cn(
                    buttonVariants({ variant: "outline" }),
                    "cursor-pointer peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ring peer-disabled:cursor-not-allowed peer-disabled:opacity-60",
                  )}
                >
                  <ImageIcon aria-hidden="true" />
                  {poster ? pt("event.poster.replaceChoose") : pt("event.poster.choose")}
                </label>
                {file ? (
                  <>
                    <Button
                      variant="teal"
                      onClick={() => void doUpload()}
                      loading={upload.isPending}
                      loadingText={pt("event.poster.uploading")}
                    >
                      <UploadSimpleIcon aria-hidden="true" />
                      {pt("event.poster.upload")}
                    </Button>
                    <Button variant="ghost" onClick={clearSelection} disabled={busy}>
                      {pt("event.poster.cancelSelect")}
                    </Button>
                  </>
                ) : null}
              </div>
              {file ? (
                <p className="text-sm break-all" aria-live="polite">
                  {pt("event.poster.selected", { nama: file.name, ukuran: formatBytes(file.size) })}
                </p>
              ) : null}
            </>
          )}
          {error ? <FormError>{error}</FormError> : null}
          {poster && canManage ? (
            <Button
              variant="destructive"
              className="w-fit"
              onClick={() => setConfirming(true)}
              disabled={busy}
            >
              <TrashIcon aria-hidden="true" />
              {pt("event.poster.remove")}
            </Button>
          ) : null}
        </div>
      </div>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        destructive
        title={pt("event.poster.remove.title")}
        description={pt("event.poster.remove.body")}
        confirmLabel={pt("event.poster.remove")}
        loading={remove.isPending}
        onConfirm={() => void doDelete()}
      />
    </Card>
  );
}
