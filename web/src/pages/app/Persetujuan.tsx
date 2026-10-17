import { CheckCircleIcon, ShieldCheckIcon } from "@phosphor-icons/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";
import { ApiError, api, errorMessage, unwrap } from "@/api/client";
import { qk, useMe } from "@/api/queries";
import type { Me } from "@/api/types";
import { setUser, useAuth } from "@/auth/store";
import { Alert, ErrorState, LoadingBlock } from "@/components/States";
import { Button, buttonVariants } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { config } from "@/config";
import { t } from "@/copy/id";
import { usePageTitle } from "@/lib/usePageTitle";
import { AppPage } from "@/pages/app/AppPage";
import { at } from "@/pages/app/copy";
import { safeReturnTo } from "@/pages/auth/returnTo";

type FieldErrors = { privacy?: string; adult?: string };

const linkClass =
  "inline-flex min-h-11 items-center font-bold text-primary underline decoration-2 underline-offset-4 hover:text-primary-hover";

/**
 * Gerbang persetujuan privasi (BL-80): tampil bila Me.privacy_consent_required atau
 * adult_confirmation_required (mis. akun dari login Google pertama, atau versi pemberitahuan
 * baru). POST /api/v1/me/consents mengembalikan Me baru; cache Me dan sesi diperbarui lalu
 * pengguna kembali ke return_to yang sudah divalidasi.
 */
export default function Persetujuan() {
  usePageTitle(at("consentGate.title"));
  const { user } = useAuth();
  const query = useMe();
  // Data /me terbaru lebih dulu; sesi (TokenResponse.user) sebagai cadangan selama dimuat.
  const me = query.data ?? user;
  const [params] = useSearchParams();
  const returnTo = safeReturnTo(params.get("return_to"));

  let body: React.ReactNode;
  if (!me && query.isPending) body = <LoadingBlock rows={3} />;
  else if (!me) body = <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  else body = <ConsentBody me={me} returnTo={returnTo} refetch={query.refetch} />;

  return <AppPage title={at("consentGate.title")}>{body}</AppPage>;
}

function ConsentBody({
  me,
  returnTo,
  refetch,
}: {
  me: Me;
  returnTo: string;
  refetch: () => Promise<{ data?: Me }>;
}) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [privacy, setPrivacy] = useState(false);
  const [adult, setAdult] = useState(false);
  const [promo, setPromo] = useState(false);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [notice, setNotice] = useState<string | null>(null);
  // Server bisa meminta konfirmasi usia walau Me lama belum menandainya.
  const [forceAdult, setForceAdult] = useState(false);

  const version = me.active_privacy_notice_version ?? null;
  const required = Boolean(me.privacy_consent_required || me.adult_confirmation_required);
  const askAdult = Boolean(me.adult_confirmation_required) || forceAdult;
  const promoGranted = me.consents.some((c) => c.purpose === "promotion" && c.status === "granted");

  const applyMe = (next: Me) => {
    queryClient.setQueryData(qk.me, next);
    setUser(next);
  };

  const mutation = useMutation({
    mutationFn: (v: string) =>
      unwrap(
        api.POST("/api/v1/me/consents", {
          body: {
            privacy_notice_version: v,
            adult_confirmed: askAdult ? adult : undefined,
            promotion_consent: promoGranted ? undefined : promo,
          },
        }),
      ),
    onSuccess: (next) => {
      applyMe(next);
      toast(at("consentGate.done"));
      navigate(returnTo, { replace: true });
    },
    onError: async (error) => {
      if (!(error instanceof ApiError)) return;
      switch (error.code) {
        case "NOTICE_OUTDATED": {
          // Versi berganti: muat ulang Me, minta persetujuan ulang untuk versi terbaru.
          setPrivacy(false);
          const fresh = await refetch();
          if (fresh.data) {
            setUser(fresh.data);
            setNotice(
              at("consentGate.outdated", {
                versi: fresh.data.active_privacy_notice_version ?? "",
              }),
            );
          }
          break;
        }
        case "CONSENT_REQUIRED":
          setErrors({ privacy: t("consent.error.required") });
          focusField("persetujuan-privasi");
          break;
        case "ADULT_CONFIRMATION_REQUIRED":
          setForceAdult(true);
          setErrors({ adult: at("consentGate.errAdult") });
          focusField("persetujuan-usia");
          break;
      }
    },
  });

  if (!required) {
    return (
      <section className="surface-default flex flex-col items-start gap-4 rounded-3xl bg-card p-5 text-card-foreground shadow-card md:p-6">
        <p className="flex items-center gap-3 text-base font-semibold">
          <CheckCircleIcon
            aria-hidden="true"
            weight="bold"
            className="size-5 shrink-0 text-success"
          />
          {at("consentGate.notRequired")}
        </p>
        <Link to={returnTo} className={buttonVariants({ variant: "primary", size: "md" })}>
          {at("consentGate.continue")}
        </Link>
      </section>
    );
  }

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const next: FieldErrors = {};
    if (!privacy) next.privacy = t("consent.error.required");
    if (askAdult && !adult) next.adult = at("consentGate.errAdult");
    setErrors(next);
    if (next.privacy) return focusField("persetujuan-privasi");
    if (next.adult) return focusField("persetujuan-usia");
    if (!version) return;
    setNotice(null);
    mutation.mutate(version);
  };

  const failure =
    mutation.error instanceof ApiError &&
    ["NOTICE_OUTDATED", "CONSENT_REQUIRED", "ADULT_CONFIRMATION_REQUIRED"].includes(
      mutation.error.code ?? "",
    )
      ? null
      : mutation.error instanceof ApiError && mutation.error.code === "NOTICE_VERSION_UNKNOWN"
        ? at("consentGate.unknown")
        : mutation.error
          ? errorMessage(mutation.error)
          : null;

  return (
    <section
      aria-labelledby="ringkasan-privasi"
      className="surface-default flex flex-col gap-6 rounded-3xl bg-card p-5 text-card-foreground shadow-card md:p-6"
    >
      <p className="text-base">{at("consentGate.lead")}</p>
      <div className="flex flex-col gap-3 rounded-2xl bg-muted p-4">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <ShieldCheckIcon aria-hidden="true" weight="bold" className="size-5 text-primary" />
          <h2 id="ringkasan-privasi" className="font-display text-lg leading-7 font-extrabold">
            {at("consentGate.summaryTitle")}
          </h2>
          {version ? (
            <span className="text-sm font-semibold text-muted-foreground">
              {at("consentGate.version", { versi: version })}
            </span>
          ) : null}
        </div>
        <ul className="flex list-disc flex-col gap-2 pl-5 text-sm leading-6">
          <li>{at("consentGate.summary1", { pengendali: config.pdpControllerName })}</li>
          <li>{at("consentGate.summary2")}</li>
          <li>{at("consentGate.summary3")}</li>
        </ul>
        <Link to="/privasi" className={`${linkClass} self-start text-sm`}>
          {at("consentGate.readFull")}
        </Link>
      </div>

      {version ? null : <Alert tone="warning" title={at("consentGate.unknown")} />}
      {notice ? (
        <div role="status">
          <Alert tone="info" title={notice} />
        </div>
      ) : null}

      {version ? (
        <form noValidate onSubmit={submit} className="flex flex-col gap-4">
          <fieldset className="flex flex-col gap-1">
            <legend className="mb-1 text-base font-bold">{at("consentGate.legend")}</legend>
            <Checkbox
              id="persetujuan-privasi"
              checked={privacy}
              required
              onChange={(e) => setPrivacy(e.target.checked)}
              error={errors.privacy}
              label={at("consentGate.privacy", { versi: version })}
            />
            {askAdult ? (
              <Checkbox
                id="persetujuan-usia"
                checked={adult}
                required
                onChange={(e) => setAdult(e.target.checked)}
                error={errors.adult}
                label={t("consent.age")}
              />
            ) : null}
            {promoGranted ? null : (
              <Checkbox
                id="persetujuan-promosi"
                checked={promo}
                onChange={(e) => setPromo(e.target.checked)}
                label={t("consent.promo", { penyelenggara: t("consent.promoOrgDefault") })}
              />
            )}
          </fieldset>
          {failure ? <Alert tone="danger" title={failure} /> : null}
          <Button
            type="submit"
            block="mobile"
            className="sm:self-start"
            loading={mutation.isPending}
            loadingText={t("loading.processing")}
          >
            {at("consentGate.submit")}
          </Button>
        </form>
      ) : null}

      <p className="border-t border-border pt-4 text-sm text-muted-foreground">
        {at("consentGate.profileNote")}{" "}
        <Link to="/app/profil" className={linkClass}>
          {at("consentGate.profileLink")}
        </Link>
      </p>
    </section>
  );
}

function focusField(id: string): void {
  requestAnimationFrame(() => document.getElementById(id)?.focus());
}
