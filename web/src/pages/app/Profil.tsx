import { CheckCircleIcon, DownloadSimpleIcon, TrashIcon } from "@phosphor-icons/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useNavigate } from "react-router";
import { api, downloadWithAuth, errorMessage, unwrap } from "@/api/client";
import { qk, useMe } from "@/api/queries";
import type { Consent, Me } from "@/api/types";
import { logout, setUser } from "@/auth/store";
import { GoogleButton } from "@/components/GoogleButton";
import { PageHeading } from "@/components/PageHeading";
import { Alert, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Field, Input, PasswordInput } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { formatDateShort } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";

/** Profil: data diri, akun Google tertaut, hak atas data (unduh, hapus), persetujuan. */
export default function Profil() {
  usePageTitle(t("profile.title"));
  const { data: me, isPending, isError, error, refetch } = useMe();
  return (
    <div className="flex flex-col gap-8">
      <PageHeading>{t("profile.title")}</PageHeading>
      {isPending ? (
        <LoadingBlock rows={3} />
      ) : isError || !me ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : (
        <>
          <PersonalData me={me} />
          <GoogleSection me={me} />
          <Consents me={me} />
          <DataRights me={me} />
          <section className="flex flex-col gap-2">
            <LogoutAll />
          </section>
        </>
      )}
    </div>
  );
}

function Card({ id, title, children }: { id: string; title: string; children: React.ReactNode }) {
  return (
    <section
      aria-labelledby={id}
      className="flex flex-col gap-4 rounded-lg border border-border bg-card p-4 md:p-6"
    >
      <h2 id={id} className="font-display text-2xl font-bold">
        {title}
      </h2>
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
    <Card id="data-diri" title={t("profile.data")}>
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
          className="w-fit"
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
  return (
    <Card id="google" title={t("profile.google")}>
      {me.google_linked ? (
        <p className="flex items-center gap-2 text-base">
          <CheckCircleIcon aria-hidden="true" weight="bold" className="size-5 text-success" />
          {t("profile.googleLinkedShort")}
        </p>
      ) : (
        <>
          <p className="text-base text-muted-foreground">{t("profile.googleNotLinked")}</p>
          {me.has_password === false ? (
            <p className="text-sm text-muted-foreground">{t("profile.googleNeedPassword")}</p>
          ) : (
            <div className="max-w-xs">
              <GoogleButton returnTo="/app/profil" />
            </div>
          )}
        </>
      )}
    </Card>
  );
}

function ConsentRow({ consent }: { consent: Consent }) {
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
    <li className="flex flex-col gap-2 border-t border-border pt-3 first:border-t-0 first:pt-0 sm:flex-row sm:items-center sm:justify-between">
      <div>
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
        <Button variant="outline" size="md" onClick={() => setOpen(true)}>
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
  return (
    <Card id="persetujuan" title={t("consents.title")}>
      {me.consents.length === 0 ? (
        <p className="text-base text-muted-foreground">{t("consents.empty")}</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {me.consents.map((c) => (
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
    <Card id="hak-data" title={t("rights.title")}>
      <div className="flex flex-col gap-2">
        <p className="text-base text-muted-foreground">{t("rights.exportBody")}</p>
        {exportError ? <Alert tone="danger" title={errorMessage(exportError)} /> : null}
        <Button
          variant="outline"
          className="w-fit"
          onClick={doExport}
          loading={exporting}
          loadingText={t("btn.downloading")}
        >
          <DownloadSimpleIcon aria-hidden="true" />
          {t("rights.export")}
        </Button>
      </div>
      <div className="flex flex-col gap-2 border-t border-border pt-4">
        <p className="text-base text-muted-foreground">{t("rights.erase.relogin")}</p>
        <Button
          variant="outline"
          className="w-fit text-destructive"
          onClick={() => setEraseOpen(true)}
        >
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
      variant="ghost"
      className="w-fit"
      loading={mutation.isPending}
      onClick={() => mutation.mutate()}
    >
      {t("auth.logoutAll")}
    </Button>
  );
}
