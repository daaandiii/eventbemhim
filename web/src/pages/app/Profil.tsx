import {
  CheckCircleIcon,
  DownloadSimpleIcon,
  GoogleLogoIcon,
  type Icon,
  IdentificationCardIcon,
  ScalesIcon,
  ShieldCheckIcon,
  SignOutIcon,
  TrashIcon,
  UserIcon,
} from "@phosphor-icons/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router";
import { api, downloadWithAuth, errorMessage, unwrap } from "@/api/client";
import { qk, useMe } from "@/api/queries";
import type { Consent, Me } from "@/api/types";
import { logout, setUser } from "@/auth/store";
import { GoogleButton, InAppBrowserNotice, isInAppBrowser } from "@/components/GoogleButton";
import { Alert, ErrorState, LoadingBlock } from "@/components/States";
import { Button, buttonVariants } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Field, Input, PasswordInput } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { formatDateShort } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { AppPage } from "@/pages/app/AppPage";
import { at } from "@/pages/app/copy";
import { consentGateHref } from "@/pages/auth/returnTo";
import { useAuthConfig } from "@/pages/auth/turnstile";

/** Persetujuan yang bisa ditarik lewat API (adult_confirmation tidak, dan hanya ada di ekspor). */
type WithdrawablePurpose = "privacy_notice" | "promotion";
function isWithdrawable(purpose: string): purpose is WithdrawablePurpose {
  return purpose === "privacy_notice" || purpose === "promotion";
}

/** Profil: data diri, akun Google tertaut, hak atas data (unduh, hapus), persetujuan. */
export default function Profil() {
  usePageTitle(t("profile.title"));
  const { data: me, isPending, isError, error, refetch } = useMe();
  return (
    <AppPage title={t("profile.title")} meta={me ? <Identity me={me} /> : undefined}>
      {isPending ? (
        <LoadingBlock rows={3} />
      ) : isError || !me ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : (
        <>
          {me.privacy_consent_required || me.adult_confirmation_required ? (
            <Alert tone="warning" title={at("consentGate.lead")}>
              <Link
                to={consentGateHref("/app")}
                className={buttonVariants({ variant: "teal", size: "md", className: "mt-3" })}
              >
                {at("consentGate.title")}
              </Link>
            </Alert>
          ) : null}
          <PersonalData me={me} />
          <GoogleSection me={me} />
          <Consents me={me} />
          <DataRights me={me} />
          <section className="flex flex-col items-start gap-2">
            <LogoutAll />
          </section>
        </>
      )}
    </AppPage>
  );
}

/** Inisial dua kata pertama nama (avatar inisial, bukan foto). */
export function initials(name: string): string {
  return name
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((part) => part.charAt(0).toUpperCase())
    .join("");
}

/**
 * Identitas di pita teal: ubin putih berinisial (selaras ubin logo di header), nama putih,
 * email ink-muted (5,30:1). Avatar dekoratif; nama dan email tetap teks.
 */
function Identity({ me }: { me: Me }) {
  const letters = initials(me.full_name);
  return (
    <div className="flex min-w-0 items-center gap-3.5 pt-1">
      <span
        aria-hidden="true"
        className="inline-flex size-14 shrink-0 items-center justify-center rounded-2xl bg-card font-display text-xl font-extrabold text-primary-strong"
      >
        {letters || <UserIcon weight="bold" className="size-7" />}
      </span>
      <div className="min-w-0">
        <p className="text-lg leading-6 font-bold break-words text-primary-foreground">
          {me.full_name}
        </p>
        <p className="text-sm leading-5 break-all text-ink-muted">{me.email}</p>
      </div>
    </div>
  );
}

function Card({
  id,
  title,
  icon: IconCmp,
  children,
}: {
  id: string;
  title: string;
  icon: Icon;
  children: React.ReactNode;
}) {
  return (
    <section
      aria-labelledby={id}
      className="surface-default flex flex-col gap-5 rounded-3xl bg-card p-5 text-card-foreground shadow-card md:p-6"
    >
      <div className="flex items-center gap-3">
        <span
          aria-hidden="true"
          className="inline-flex size-10 shrink-0 items-center justify-center rounded-md bg-muted text-primary"
        >
          <IconCmp weight="bold" className="size-5" />
        </span>
        <h2
          id={id}
          className="font-display text-xl leading-7 font-extrabold tracking-[-0.015em] md:text-2xl md:leading-8"
        >
          {title}
        </h2>
      </div>
      {children}
    </section>
  );
}

function PersonalData({ me }: { me: Me }) {
  const queryClient = useQueryClient();
  const [name, setName] = useState(me.full_name);
  const [npm, setNpm] = useState(me.npm ?? "");
  const [errors, setErrors] = useState<{ name?: string; npm?: string }>({});
  useEffect(() => {
    setName(me.full_name);
    setNpm(me.npm ?? "");
  }, [me.full_name, me.npm]);
  const mutation = useMutation({
    mutationFn: () =>
      unwrap(
        api.PATCH("/api/v1/me", { body: { full_name: name.trim(), npm: npm.trim() || null } }),
      ),
    onSuccess: (updated) => {
      queryClient.setQueryData(qk.me, updated);
      setUser(updated);
      toast(t("toast.saved"));
    },
  });
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const next: typeof errors = {};
    if (name.trim().length < 2) next.name = t("val.required", { label: t("profile.name") });
    if (npm.trim() && !/^\d+$/.test(npm.trim())) next.npm = t("val.npm");
    setErrors(next);
    if (Object.keys(next).length === 0) mutation.mutate();
  };
  return (
    <Card id="data-diri" title={t("profile.data")} icon={IdentificationCardIcon}>
      <form noValidate onSubmit={submit} className="flex flex-col gap-4">
        <Field label={t("profile.name")} help={t("auth.register.nameHelp")} error={errors.name}>
          {(props) => (
            <Input
              {...props}
              autoComplete="name"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          )}
        </Field>
        <Field label={t("profile.email")}>
          {(props) => <Input {...props} type="email" value={me.email} readOnly />}
        </Field>
        <Field label={t("profile.npm")} help={t("profile.npmHelp")} error={errors.npm}>
          {(props) => (
            <Input
              {...props}
              inputMode="numeric"
              value={npm}
              onChange={(e) => setNpm(e.target.value)}
            />
          )}
        </Field>
        {mutation.isError ? <Alert tone="danger" title={errorMessage(mutation.error)} /> : null}
        <Button
          type="submit"
          block="mobile"
          className="sm:self-start"
          loading={mutation.isPending}
          loadingText={t("btn.saving")}
        >
          {t("btn.save")}
        </Button>
      </form>
    </Card>
  );
}

function GoogleSection({ me }: { me: Me }) {
  const { config } = useAuthConfig();
  const inApp = typeof navigator !== "undefined" && isInAppBrowser(navigator.userAgent);
  // Server tanpa OAuth Google: bagian tautkan disembunyikan (status tertaut tetap ditampilkan).
  if (config.google_enabled === false && !me.google_linked) return null;
  return (
    <Card id="google" title={t("profile.google")} icon={GoogleLogoIcon}>
      {me.google_linked ? (
        <p className="flex items-center gap-3 rounded-2xl bg-accent px-4 py-3 text-base font-semibold text-accent-foreground">
          <CheckCircleIcon aria-hidden="true" weight="bold" className="size-5 shrink-0" />
          {t("profile.googleLinkedShort")}
        </p>
      ) : (
        <>
          <p className="text-base text-muted-foreground">{t("profile.googleNotLinked")}</p>
          {me.has_password === false ? (
            <p className="text-sm text-muted-foreground">{t("profile.googleNeedPassword")}</p>
          ) : (
            <>
              {inApp ? <InAppBrowserNotice context="link" /> : null}
              <div className="max-w-xs">
                <GoogleButton returnTo="/app/profil" disabled={inApp} />
              </div>
            </>
          )}
        </>
      )}
    </Card>
  );
}

function ConsentRow({ consent }: { consent: Consent & { purpose: WithdrawablePurpose } }) {
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const purpose =
    consent.purpose === "privacy_notice"
      ? t("consents.purpose.privacy_notice")
      : t("consents.purpose.promotion");
  const mutation = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/api/v1/me/consents/{purpose}/withdraw", {
          params: { path: { purpose: consent.purpose } },
        }),
      ),
    onSuccess: async () => {
      setOpen(false);
      toast(t("toast.saved"));
      await queryClient.invalidateQueries({ queryKey: qk.me });
    },
  });
  const granted = consent.status === "granted";
  return (
    <li className="flex flex-col gap-3 border-t border-border pt-4 first:border-t-0 first:pt-0 sm:flex-row sm:items-center sm:justify-between">
      <div className="min-w-0">
        <p className="font-bold first-letter:uppercase">{purpose}</p>
        <p className="text-sm text-muted-foreground">
          {granted
            ? t("consents.granted", {
                tanggal: formatDateShort(consent.granted_at),
                versi: consent.notice_version,
              })
            : t("consents.withdrawn", {
                tanggal: consent.withdrawn_at ? formatDateShort(consent.withdrawn_at) : "",
              })}
        </p>
      </div>
      {granted ? (
        <Button
          variant="secondary"
          size="md"
          className="self-start sm:self-auto"
          onClick={() => setOpen(true)}
        >
          {t("consents.withdraw")}
        </Button>
      ) : null}
      {mutation.isError ? <Alert tone="danger" title={errorMessage(mutation.error)} /> : null}
      <ConfirmDialog
        open={open}
        onOpenChange={setOpen}
        title={t("consents.withdraw.title", { tujuan: purpose })}
        description={t("consents.withdraw.body")}
        confirmLabel={t("consents.withdraw")}
        loading={mutation.isPending}
        onConfirm={() => mutation.mutate()}
      />
    </li>
  );
}

function Consents({ me }: { me: Me }) {
  // Hanya persetujuan yang bisa ditarik; purpose lain (mis. adult_confirmation) tidak ditampilkan.
  const rows = me.consents.filter((c): c is Consent & { purpose: WithdrawablePurpose } =>
    isWithdrawable(c.purpose),
  );
  return (
    <Card id="persetujuan" title={t("consents.title")} icon={ShieldCheckIcon}>
      {rows.length === 0 ? (
        <p className="text-base text-muted-foreground">{t("consents.empty")}</p>
      ) : (
        <ul className="flex flex-col gap-4">
          {rows.map((c) => (
            <ConsentRow key={c.purpose} consent={c} />
          ))}
        </ul>
      )}
    </Card>
  );
}

function DataRights({ me }: { me: Me }) {
  const navigate = useNavigate();
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState<unknown>(null);
  const [eraseOpen, setEraseOpen] = useState(false);
  const [confirmText, setConfirmText] = useState("");
  const [password, setPassword] = useState("");

  const erase = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/api/v1/me/erase", {
          body: { confirm: "HAPUS", password: me.has_password ? password : undefined },
        }),
      ),
    onSuccess: async () => {
      setEraseOpen(false);
      toast(t("rights.erase.done"));
      await logout();
      navigate("/", { replace: true });
    },
  });

  const doExport = async () => {
    setExporting(true);
    setExportError(null);
    try {
      await downloadWithAuth("/api/v1/me/export", "data-saya-eventbemhim.json");
    } catch (err) {
      setExportError(err);
    } finally {
      setExporting(false);
    }
  };

  return (
    <Card id="hak-data" title={t("rights.title")} icon={ScalesIcon}>
      <div className="flex flex-col items-start gap-3">
        <p className="text-base text-muted-foreground">{t("rights.exportBody")}</p>
        {exportError ? (
          <Alert tone="danger" title={errorMessage(exportError)} className="w-full" />
        ) : null}
        <Button
          variant="secondary"
          onClick={doExport}
          loading={exporting}
          loadingText={t("btn.downloading")}
        >
          <DownloadSimpleIcon aria-hidden="true" />
          {t("rights.export")}
        </Button>
      </div>
      <div className="flex flex-col items-start gap-3 border-t border-border pt-5">
        <p className="text-base text-muted-foreground">{t("rights.erase.relogin")}</p>
        {/* Aksi berisiko: teks rust bergaris; konfirmasi akhir rust padat di dialog. */}
        <Button variant="destructive" onClick={() => setEraseOpen(true)}>
          <TrashIcon aria-hidden="true" />
          {t("rights.erase")}
        </Button>
      </div>
      <ConfirmDialog
        destructive
        open={eraseOpen}
        onOpenChange={(open) => {
          setEraseOpen(open);
          if (!open) {
            setConfirmText("");
            setPassword("");
            erase.reset();
          }
        }}
        title={t("rights.erase.title")}
        description={t("rights.erase.body")}
        confirmLabel={t("rights.erase.ok")}
        loading={erase.isPending}
        confirmDisabled={confirmText !== "HAPUS" || (Boolean(me.has_password) && !password)}
        onConfirm={() => erase.mutate()}
      >
        <div className="flex flex-col gap-3">
          <Field label={t("rights.erase.confirmLabel")}>
            {(props) => (
              <Input
                {...props}
                autoComplete="off"
                value={confirmText}
                onChange={(e) => setConfirmText(e.target.value)}
              />
            )}
          </Field>
          {me.has_password ? (
            <Field label={t("rights.erase.password")} help={t("rights.erase.relogin")}>
              {(props) => (
                <PasswordInput
                  {...props}
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                />
              )}
            </Field>
          ) : null}
          {erase.isError ? <Alert tone="danger" title={errorMessage(erase.error)} /> : null}
        </div>
      </ConfirmDialog>
    </Card>
  );
}

function LogoutAll() {
  const navigate = useNavigate();
  const mutation = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/auth/logout-all")),
    onSettled: async () => {
      await logout();
      navigate("/login", { replace: true });
    },
  });
  return (
    <Button
      variant="secondary"
      loading={mutation.isPending}
      loadingText={t("auth.logoutAll")}
      onClick={() => mutation.mutate()}
    >
      <SignOutIcon aria-hidden="true" />
      {t("auth.logoutAll")}
    </Button>
  );
}
