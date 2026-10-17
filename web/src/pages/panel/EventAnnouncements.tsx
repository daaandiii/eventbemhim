import { EyeIcon, PaperPlaneTiltIcon } from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { ApiError } from "@/api/client";
import { ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import {
  useAnnouncements,
  usePreviewAnnouncement,
  useSendAnnouncement,
} from "@/features/panel/announcements/api";
import {
  AnnouncementHistory,
  PreviewPanel,
  QuotaCard,
} from "@/features/panel/announcements/components";
import {
  type AnnouncementErrors,
  type AnnouncementInput,
  type AnnouncementPreview,
  AUDIENCES,
  type Audience,
  audienceLabel,
  BODY_MAX,
  inputKey,
  normalizeSubject,
  remaining,
  SUBJECT_MAX,
  sendErrorText,
  validateAnnouncement,
} from "@/features/panel/announcements/logic";
import { RoleNotice } from "@/features/panel/RoleNotice";
import { Card, FormError } from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { formatNumber } from "@/lib/idfmt";
import { useEventOutlet } from "@/pages/panel/EventLayout";

const audienceHelp: Record<Audience, Parameters<typeof pt>[0]> = {
  confirmed: "ann.audience.confirmed.help",
  attended: "ann.audience.attended.help",
  promotion: "ann.audience.promotion.help",
};

const textareaClass =
  "w-full min-w-0 rounded-md border border-input bg-card px-4 py-3 text-base text-foreground focus-visible:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring aria-invalid:border-2 aria-invalid:border-destructive";

/**
 * Tab Pengumuman event (BL-59): tulis subjek + teks polos, pilih penerima, pratinjau dari server
 * (jumlah penerima dan contoh email), konfirmasi kirim, kuota 24 jam, dan riwayat beserta status.
 * Tombol kirim hanya aktif bila pratinjau terakhir cocok dengan isian dan diizinkan server.
 */
export default function EventAnnouncements() {
  const { event, orgId } = useEventOutlet();
  const list = useAnnouncements(orgId, event.id);
  const preview = usePreviewAnnouncement(orgId, event.id);
  const send = useSendAnnouncement(orgId, event.id);
  const canAnnounce = useOrgRole(orgId).can("announce");

  const [audience, setAudience] = useState<Audience>("confirmed");
  const [subject, setSubject] = useState("");
  const [body, setBody] = useState("");
  const [errors, setErrors] = useState<AnnouncementErrors>({});
  const [formError, setFormError] = useState("");
  const [result, setResult] = useState<{ key: string; data: AnnouncementPreview } | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [sendError, setSendError] = useState("");

  const input: AnnouncementInput = { audience, subject, body };
  const currentKey = inputKey(input);
  const stale = result !== null && result.key !== currentKey;
  const canSend = result !== null && !stale && result.data.allowed;

  const runPreview = async (e?: FormEvent) => {
    e?.preventDefault();
    setFormError("");
    setSendError("");
    const v = validateAnnouncement(subject, body);
    setErrors(v);
    if (v.subject || v.body) {
      document.getElementById(v.subject ? "ann-subject" : "ann-body")?.focus();
      return;
    }
    try {
      const data = await preview.mutateAsync(input);
      setResult({ key: currentKey, data });
    } catch (err) {
      setResult(null);
      if (err instanceof ApiError && err.code === "INVALID_ANNOUNCEMENT") {
        setFormError(err.problem.detail || pt("ann.val.body"));
      } else {
        setFormError(sendErrorText(err));
      }
    }
  };

  const confirmSend = async () => {
    setSendError("");
    try {
      const created = await send.mutateAsync(input);
      toast(pt("ann.sent", { n: formatNumber(created.recipient_count) }));
      setConfirmOpen(false);
      setSubject("");
      setBody("");
      setResult(null);
      setErrors({});
    } catch (err) {
      setConfirmOpen(false);
      setResult(null);
      const fresh = await list.refetch().catch(() => null);
      setSendError(sendErrorText(err, fresh?.data?.limits.next_allowed_at));
    }
  };

  const limits = list.data?.limits;

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-2">
        <h2 className="font-display text-xl leading-7 font-extrabold tracking-[-0.015em] md:text-[22px]">
          {pt("ann.title")}
        </h2>
        <p className="max-w-[68ch] text-base text-muted-foreground">{pt("ann.lead")}</p>
      </div>

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem] lg:items-start">
        {!canAnnounce ? (
          <RoleNotice orgId={orgId} action="announce" />
        ) : (
          <Card title={pt("ann.compose.title")} className="min-w-0">
            <form noValidate onSubmit={(e) => void runPreview(e)} className="flex flex-col gap-5">
              <fieldset className="flex min-w-0 flex-col gap-2">
                <legend className="mb-1.5 text-sm font-bold text-foreground">
                  {pt("ann.audience.legend")}
                </legend>
                {AUDIENCES.map((value) => (
                  <label
                    key={value}
                    className="flex min-h-11 cursor-pointer items-start gap-3 rounded-2xl border border-border p-3 has-checked:border-primary has-checked:bg-accent"
                  >
                    <input
                      type="radio"
                      name="ann-audience"
                      value={value}
                      checked={audience === value}
                      onChange={() => setAudience(value)}
                      className="mt-1 size-5 shrink-0 accent-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                    />
                    <span className="flex min-w-0 flex-col">
                      <span className="font-bold">{audienceLabel(value)}</span>
                      <span className="text-sm text-muted-foreground">
                        {pt(audienceHelp[value])}
                      </span>
                    </span>
                  </label>
                ))}
              </fieldset>

              <Field
                id="ann-subject"
                label={pt("ann.subject")}
                help={pt("ann.subject.help", {
                  n: formatNumber(remaining(normalizeSubject(subject), SUBJECT_MAX)),
                })}
                error={errors.subject}
              >
                {(p) => (
                  <Input
                    {...p}
                    value={subject}
                    maxLength={SUBJECT_MAX + 20}
                    autoComplete="off"
                    onChange={(e) => setSubject(e.target.value)}
                  />
                )}
              </Field>

              <Field
                id="ann-body"
                label={pt("ann.body")}
                help={pt("ann.body.help", { n: formatNumber(remaining(body, BODY_MAX)) })}
                error={errors.body}
              >
                {(p) => (
                  <textarea
                    {...p}
                    value={body}
                    rows={8}
                    maxLength={BODY_MAX + 200}
                    onChange={(e) => setBody(e.target.value)}
                    className={textareaClass}
                  />
                )}
              </Field>

              {formError ? <FormError>{formError}</FormError> : null}

              <p role="status" className="sr-only">
                {result && !stale
                  ? pt("ann.preview.recipients", { n: formatNumber(result.data.recipient_count) })
                  : ""}
              </p>

              {result ? <PreviewPanel preview={result.data} stale={stale} /> : null}

              {sendError ? <FormError>{sendError}</FormError> : null}

              <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap">
                <Button
                  type="submit"
                  variant="outline"
                  block="mobile"
                  loading={preview.isPending}
                  loadingText={pt("ann.preview.loading")}
                >
                  <EyeIcon aria-hidden="true" />
                  {pt("ann.preview.btn")}
                </Button>
                <Button
                  type="button"
                  block="mobile"
                  disabled={!canSend}
                  aria-describedby={result ? undefined : "ann-send-hint"}
                  onClick={() => setConfirmOpen(true)}
                >
                  <PaperPlaneTiltIcon aria-hidden="true" />
                  {pt("ann.send.btn")}
                </Button>
              </div>
              {!result ? (
                <p id="ann-send-hint" className="text-sm text-muted-foreground">
                  {pt("ann.send.needPreview")}
                </p>
              ) : null}
            </form>
          </Card>
        )}

        <div className="flex min-w-0 flex-col gap-6">
          {list.isPending ? (
            <LoadingBlock rows={1} />
          ) : list.isError ? null : limits ? (
            <QuotaCard limits={limits} audience={audience} />
          ) : null}
        </div>
      </div>

      {list.isPending ? (
        <LoadingBlock rows={2} />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => void list.refetch()} />
      ) : (
        <AnnouncementHistory items={list.data.items} />
      )}

      {result ? (
        <ConfirmDialog
          open={confirmOpen}
          onOpenChange={setConfirmOpen}
          title={pt("ann.confirm.title", { n: formatNumber(result.data.recipient_count) })}
          description={pt("ann.confirm.body")}
          confirmLabel={pt("ann.confirm.btn")}
          onConfirm={() => void confirmSend()}
          loading={send.isPending}
        >
          <ul className="flex flex-col gap-1 rounded-2xl bg-muted px-4 py-3 text-sm text-foreground">
            <li>{pt("ann.confirm.audience", { audiens: audienceLabel(result.data.audience) })}</li>
            <li className="break-words">
              {pt("ann.confirm.subject", { subjek: result.data.subject })}
            </li>
          </ul>
        </ConfirmDialog>
      ) : null}
    </div>
  );
}
