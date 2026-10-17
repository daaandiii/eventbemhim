import { ArrowSquareOutIcon, CheckCircleIcon, WarningIcon } from "@phosphor-icons/react";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { useAuth } from "@/auth/store";
import { Alert } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Checkbox, ErrorSummary, Field, Input } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { config, TERMS_VERSION } from "@/config";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import { regStatusLabel } from "@/features/panel/format";
import { useWalkin, type WalkinInput, type WalkinResult } from "@/features/panel/participants/api";
import { pesertaErrorMessage } from "@/features/panel/participants/format";
import {
  type ManualMethod,
  ManualMethodPicker,
  ManualPaymentSummary,
  ManualProofFields,
  validateManualPayment,
} from "@/features/panel/participants/ManualPaymentDialog";
import type { OrgEvent } from "@/features/panel/types";
import { FormError, textLinkClass } from "@/features/panel/ui";
import { formatRupiah } from "@/lib/idfmt";
import { panelPath } from "@/pages/panel/guard";

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const NPM_RE = /^[0-9A-Za-z.-]{4,20}$/;

type WalkinForm = {
  email: string;
  npm: string;
  fullName: string;
  certName: string;
  adult: boolean;
  privacy: boolean;
  terms: boolean;
  method: ManualMethod;
  proof: string;
  note: string;
};

type WalkinErrors = Partial<Record<keyof WalkinForm, string>>;

const EMPTY: WalkinForm = {
  email: "",
  npm: "",
  fullName: "",
  certName: "",
  adult: false,
  privacy: false,
  terms: false,
  method: "cash",
  proof: "",
  note: "",
};

/** Validasi lokal selaras normalizeWalkin backend; aturan akun/kuota tetap diputuskan server. */
export function validateWalkin(
  f: WalkinForm,
  ev: { is_free: boolean; requires_npm: boolean; allow_minors: boolean },
): WalkinErrors {
  const e: WalkinErrors = {};
  const email = f.email.trim();
  const npm = f.npm.trim();
  if (!email && !npm) e.email = pt("pp.walkin.val.identity");
  else if (email && (email.length > 254 || !EMAIL_RE.test(email)))
    e.email = pt("pp.walkin.val.email");
  // NPM wajib (requires_npm) hanya ditolak server bila akun belum menyimpan NPM
  // (NPM_REQUIRED), jadi klien tidak memblokir isian NPM kosong.
  if (npm && !NPM_RE.test(npm)) e.npm = pt("pp.walkin.val.npm");
  const name = f.fullName.trim();
  if (name && (name.length < 2 || name.length > 120)) e.fullName = pt("pp.walkin.val.fullName");
  const cert = f.certName.trim();
  if (cert && (cert.length < 3 || cert.length > 80)) e.certName = pt("pp.walkin.val.certName");
  // Konfirmasi usia tidak diblokir di klien: jalur konfirmasi pendaftaran online (200)
  // tidak memerlukannya, dan server menjawab ADULT_CONFIRMATION_REQUIRED bila perlu.
  if (!f.privacy) e.privacy = pt("pp.walkin.val.privacy");
  if (!ev.is_free) Object.assign(e, validateManualPayment({ proof: f.proof, note: f.note }));
  return e;
}

/** Badan permintaan WalkinCreate dari isian form (field kosong tidak dikirim). */
export function walkinBody(f: WalkinForm, isFree: boolean, noticeVersion: string): WalkinInput {
  const body: WalkinInput = { privacy_notice_version: noticeVersion };
  const email = f.email.trim();
  const npm = f.npm.trim();
  const name = f.fullName.trim().split(/\s+/).join(" ");
  const cert = f.certName.trim().split(/\s+/).join(" ");
  if (email) body.email = email;
  if (npm) body.npm = npm;
  if (name) body.full_name = name;
  if (cert) body.certificate_name = cert;
  if (f.adult) body.adult_confirmed = true;
  if (f.terms) body.terms_version = TERMS_VERSION;
  if (!isFree) {
    body.payment = {
      method: f.method,
      proof: f.proof.trim().split(/\s+/).join(" "),
      note: f.note.trim(),
    };
  }
  return body;
}

function accountMessage(account: string): string {
  switch (account) {
    case "existing":
      return pt("pp.walkin.result.existing");
    case "guest_created":
      return pt("pp.walkin.result.guest_created");
    case "guest_existing":
      return pt("pp.walkin.result.guest_existing");
    default:
      return pt("pp.walkin.result.unknown");
  }
}

function WalkinResultView({
  result,
  confirmedPending,
  orgId,
  onAgain,
  onClose,
}: {
  result: WalkinResult;
  confirmedPending: boolean;
  orgId: string;
  onAgain: () => void;
  onClose: () => void;
}) {
  const headingRef = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    headingRef.current?.focus();
  }, []);
  const regStatus = result.registration?.status;
  return (
    <div className="flex flex-col gap-4">
      <h3
        ref={headingRef}
        tabIndex={-1}
        className="flex items-center gap-2 font-display text-lg font-bold outline-none"
      >
        <CheckCircleIcon aria-hidden="true" weight="bold" className="size-5 text-primary" />
        {pt("pp.walkin.result.title")}
      </h3>
      <Alert tone={result.account === "guest_created" ? "info" : "success"} icon={CheckCircleIcon}>
        {confirmedPending
          ? pt("pp.walkin.result.confirmedPending")
          : accountMessage(result.account)}
      </Alert>
      <dl className="grid gap-x-5 gap-y-3 text-sm sm:grid-cols-2">
        <div>
          <dt className="text-[13px] font-semibold text-muted-foreground">
            {pt("pp.walkin.result.name")}
          </dt>
          <dd className="mt-0.5 font-semibold">{result.participant_name}</dd>
        </div>
        <div>
          <dt className="text-[13px] font-semibold text-muted-foreground">
            {pt("pp.walkin.result.email")}
          </dt>
          <dd className="mt-0.5 font-mono text-[13px] text-meta">{result.email_masked}</dd>
        </div>
        {regStatus ? (
          <div>
            <dt className="text-[13px] font-semibold text-muted-foreground">
              {pt("p360.registration")}
            </dt>
            <dd className="mt-0.5 font-semibold">{regStatusLabel(regStatus)}</dd>
          </div>
        ) : null}
      </dl>
      {result.payment ? <ManualPaymentSummary result={result.payment} /> : null}
      {result.warning && result.warning !== result.payment?.warning ? (
        <Alert tone="warning" icon={WarningIcon}>
          {result.warning}
        </Alert>
      ) : null}
      <div className="flex flex-col gap-1">
        <p className="text-sm font-bold">{pt("pp.walkin.result.next")}</p>
        <p className="text-sm text-muted-foreground">{pt("pp.walkin.result.nextBody")}</p>
        <Link to={panelPath(orgId, `peserta/${result.user_id}`)} className={textLinkClass}>
          {pt("pp.walkin.result.open360")}
        </Link>
      </div>
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button variant="secondary" onClick={onClose}>
          {t("btn.close")}
        </Button>
        <Button onClick={onAgain}>{pt("pp.walkin.result.again")}</Button>
      </div>
    </div>
  );
}

/**
 * Dialog "Daftarkan peserta di tempat": POST /orgs/{orgId}/events/{eventId}/walkins.
 * 201 = terdaftar baru, 200 = pendaftaran online yang menunggu bayar dikonfirmasi.
 */
export function WalkinDialog({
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
  const walkin = useWalkin(orgId, event.id);
  const { user } = useAuth();
  // Versi dari server (Me) agar pembaruan pemberitahuan tidak menunggu deploy ulang web.
  const noticeVersion = user?.active_privacy_notice_version || config.privacyNotice.version;
  const [form, setForm] = useState<WalkinForm>(EMPTY);
  const [errors, setErrors] = useState<WalkinErrors>({});
  const [formError, setFormError] = useState("");
  const [result, setResult] = useState<{ data: WalkinResult; confirmedPending: boolean } | null>(
    null,
  );
  const summaryRef = useRef<HTMLDivElement>(null);
  const formErrorRef = useRef<HTMLDivElement>(null);
  const { reset } = walkin;
  const evRules = {
    is_free: event.is_free,
    requires_npm: event.requires_npm,
    allow_minors: event.allow_minors,
  };

  const resetAll = () => {
    setForm(EMPTY);
    setErrors({});
    setFormError("");
    setResult(null);
    reset();
  };

  // biome-ignore lint/correctness/useExhaustiveDependencies: reset hanya saat dialog dibuka
  useEffect(() => {
    if (open) resetAll();
  }, [open]);

  const set = <K extends keyof WalkinForm>(key: K, value: WalkinForm[K]) =>
    setForm((f) => ({ ...f, [key]: value }));

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setFormError("");
    const v = validateWalkin(form, evRules);
    setErrors(v);
    if (Object.keys(v).length > 0) {
      requestAnimationFrame(() => summaryRef.current?.focus());
      return;
    }
    try {
      const res = await walkin.mutateAsync(walkinBody(form, event.is_free, noticeVersion));
      setResult({ data: res.result, confirmedPending: res.confirmedPending });
      toast(pt("pp.walkin.done"));
    } catch (err) {
      setFormError(pesertaErrorMessage(err));
      requestAnimationFrame(() => formErrorRef.current?.focus());
    }
  };

  const ids = {
    email: "walkin-email",
    npm: "walkin-npm",
    fullName: "walkin-name",
    certName: "walkin-cert",
    adult: "walkin-adult",
    privacy: "walkin-privacy",
    proof: "walkin-proof",
    note: "walkin-note",
  } as const;
  const summary = (Object.keys(ids) as (keyof typeof ids)[])
    .filter((k) => errors[k])
    .map((k) => ({ id: ids[k], message: errors[k] as string }));

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="form"
      title={pt("pp.walkin.title")}
      description={result ? event.title : pt("pp.walkin.intro")}
    >
      {result ? (
        <WalkinResultView
          result={result.data}
          confirmedPending={result.confirmedPending}
          orgId={orgId}
          onAgain={resetAll}
          onClose={() => onOpenChange(false)}
        />
      ) : (
        <form onSubmit={submit} noValidate className="flex flex-col gap-4">
          <ErrorSummary ref={summaryRef} errors={summary} />
          {formError ? (
            <div ref={formErrorRef} tabIndex={-1} className="outline-none">
              <FormError>{formError}</FormError>
            </div>
          ) : null}
          <Field
            id={ids.email}
            label={pt("pp.walkin.email")}
            help={pt("pp.walkin.emailHelp")}
            error={errors.email}
          >
            {(p) => (
              <Input
                {...p}
                type="email"
                inputMode="email"
                autoComplete="off"
                maxLength={254}
                value={form.email}
                onChange={(e) => set("email", e.target.value)}
              />
            )}
          </Field>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              id={ids.npm}
              label={pt("pp.walkin.npm")}
              optional={!event.requires_npm}
              help={event.requires_npm ? pt("pp.walkin.npmRequired") : pt("pp.walkin.npmHelp")}
              error={errors.npm}
            >
              {(p) => (
                <Input
                  {...p}
                  autoComplete="off"
                  maxLength={20}
                  value={form.npm}
                  onChange={(e) => set("npm", e.target.value)}
                />
              )}
            </Field>
            <Field
              id={ids.fullName}
              label={pt("pp.walkin.fullName")}
              optional
              help={pt("pp.walkin.fullNameHelp")}
              error={errors.fullName}
            >
              {(p) => (
                <Input
                  {...p}
                  autoComplete="off"
                  maxLength={120}
                  value={form.fullName}
                  onChange={(e) => set("fullName", e.target.value)}
                />
              )}
            </Field>
          </div>
          <Field
            id={ids.certName}
            label={pt("pp.walkin.certName")}
            optional
            help={pt("pp.walkin.certNameHelp")}
            error={errors.certName}
          >
            {(p) => (
              <Input
                {...p}
                autoComplete="off"
                maxLength={80}
                value={form.certName}
                onChange={(e) => set("certName", e.target.value)}
              />
            )}
          </Field>

          {event.is_free ? null : (
            <fieldset className="flex flex-col gap-4 rounded-2xl bg-muted p-4">
              <legend className="sr-only">
                {pt("pp.walkin.paymentTitle", { harga: formatRupiah(event.price_idr) })}
              </legend>
              <div aria-hidden="true" className="flex flex-col gap-1">
                <p className="text-base font-bold">
                  {pt("pp.walkin.paymentTitle", { harga: formatRupiah(event.price_idr) })}
                </p>
                <p className="text-sm text-muted-foreground">{pt("pp.walkin.paymentBody")}</p>
              </div>
              <ManualMethodPicker
                value={form.method}
                onChange={(m) => set("method", m)}
                name="walkin-method"
              />
              <ManualProofFields
                proof={form.proof}
                note={form.note}
                onProof={(v) => set("proof", v)}
                onNote={(v) => set("note", v)}
                errors={{ proof: errors.proof, note: errors.note }}
                ids={{ proof: ids.proof, note: ids.note }}
              />
            </fieldset>
          )}

          <div className="flex flex-col gap-1">
            {event.allow_minors ? null : (
              <Checkbox
                id={ids.adult}
                label={pt("pp.walkin.adult")}
                checked={form.adult}
                error={errors.adult}
                onChange={(e) => set("adult", e.target.checked)}
              />
            )}
            <Checkbox
              id={ids.privacy}
              label={pt("pp.walkin.privacy", { versi: noticeVersion })}
              checked={form.privacy}
              error={errors.privacy}
              onChange={(e) => set("privacy", e.target.checked)}
            />
            <a href="/privasi" target="_blank" rel="noopener" className={textLinkClass}>
              <ArrowSquareOutIcon aria-hidden="true" weight="bold" className="size-4" />
              {pt("pp.walkin.privacyLink")}
            </a>
            <Checkbox
              label={pt("pp.walkin.terms", { versi: TERMS_VERSION })}
              checked={form.terms}
              onChange={(e) => set("terms", e.target.checked)}
            />
          </div>

          <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
            <Button type="button" variant="secondary" onClick={() => onOpenChange(false)}>
              {t("btn.cancel")}
            </Button>
            <Button type="submit" loading={walkin.isPending}>
              {pt("pp.walkin.submit")}
            </Button>
          </div>
        </form>
      )}
    </Dialog>
  );
}
