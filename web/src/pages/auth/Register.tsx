import { useMutation } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { Link, useNavigate } from "react-router";
import { api } from "@/api/client";
import { Alert } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Checkbox, ErrorSummary, Field, Input, PasswordInput } from "@/components/ui/input";
import { config } from "@/config";
import { t } from "@/copy/id";
import { formatDateLong } from "@/lib/idfmt";
import { AuthCard, authLinkClass, isEmail } from "@/pages/auth/AuthCard";
import {
  authErrorMessage,
  TurnstileWidget,
  unwrapWithRetry,
  useAuthConfig,
  useRetryLock,
  useTurnstileToken,
} from "@/pages/auth/turnstile";

type Errors = Partial<
  Record<"name" | "email" | "password" | "consent" | "age" | "turnstile", string>
>;

/** /register: buat akun dengan persetujuan PDP terpisah, tidak tercentang (PLAN §8.4). */
export default function Register() {
  const navigate = useNavigate();
  const summaryRef = useRef<HTMLDivElement>(null);
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [consent, setConsent] = useState(false);
  const [age, setAge] = useState(false);
  const [promo, setPromo] = useState(false);
  const [errors, setErrors] = useState<Errors>({});
  const { config: authConfig } = useAuthConfig();
  const siteKey = authConfig.turnstile_site_key;
  const turnstile = useTurnstileToken();
  const lock = useRetryLock();

  const mutation = useMutation({
    mutationFn: () =>
      unwrapWithRetry(
        api.POST("/api/v1/auth/register", {
          body: {
            full_name: name.trim(),
            email: email.trim(),
            password,
            adult_confirmed: age,
            privacy_notice_version: config.privacyNotice.version,
            promotion_consent: promo,
            ...(siteKey && turnstile.token ? { turnstile_token: turnstile.token } : {}),
          },
        }),
      ),
    onSuccess: () => {
      navigate(`/verifikasi-email?email=${encodeURIComponent(email.trim())}`, {
        state: { sentAt: Date.now() },
      });
    },
    onError: (error) => lock.lockFrom(error),
    // Token Turnstile sekali pakai: reset setelah setiap respons.
    onSettled: () => {
      if (siteKey) turnstile.reset();
    },
  });

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const next: Errors = {};
    if (name.trim().length < 2) next.name = t("val.required", { label: t("auth.register.name") });
    if (!email.trim()) next.email = t("val.required", { label: t("auth.register.email") });
    else if (!isEmail(email)) next.email = t("val.email");
    if (password.length < config.passwordMin)
      next.password = t("val.passwordMin", { min: config.passwordMin });
    if (!consent) next.consent = t("consent.error.required");
    if (!age) next.age = t("consent.error.age");
    if (siteKey && !turnstile.token) next.turnstile = t("auth.turnstile.required");
    setErrors(next);
    if (Object.keys(next).length > 0) {
      requestAnimationFrame(() => summaryRef.current?.focus());
      return;
    }
    mutation.mutate();
  };

  const summary = (
    [
      ["reg-name", errors.name],
      ["reg-email", errors.email],
      ["reg-password", errors.password],
      ["reg-consent", errors.consent],
      ["reg-age", errors.age],
      ["reg-turnstile", errors.turnstile],
    ] as const
  )
    .filter(([, message]) => Boolean(message))
    .map(([id, message]) => ({ id, message: message as string }));

  return (
    <AuthCard
      title={t("auth.register.title")}
      footer={
        <Link to="/login" className={`${authLinkClass} text-sm`}>
          {t("auth.register.hasAccount")}
        </Link>
      }
    >
      <ErrorSummary ref={summaryRef} errors={summary} />
      <form noValidate onSubmit={submit} className="flex flex-col gap-4">
        <Field
          id="reg-name"
          label={t("auth.register.name")}
          help={t("auth.register.nameHelp")}
          error={errors.name}
        >
          {(props) => (
            <Input
              {...props}
              autoComplete="name"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          )}
        </Field>
        <Field id="reg-email" label={t("auth.register.email")} error={errors.email}>
          {(props) => (
            <Input
              {...props}
              type="email"
              autoComplete="email"
              placeholder="nama@email.com"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          )}
        </Field>
        <Field
          id="reg-password"
          label={t("auth.register.password")}
          help={t("auth.register.passwordHelp", { min: config.passwordMin })}
          error={errors.password}
        >
          {(props) => (
            <PasswordInput
              {...props}
              autoComplete="new-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          )}
        </Field>
        <fieldset className="flex flex-col gap-1 rounded-2xl border-2 border-border p-4">
          <legend className="px-1.5 text-sm font-bold">{t("consent.title")}</legend>
          <p className="text-sm text-muted-foreground">
            {t("consent.body", { PDP_CONTROLLER_NAME: config.pdpControllerName, npm: "", hp: "" })}
          </p>
          <Checkbox
            id="reg-consent"
            checked={consent}
            onChange={(e) => setConsent(e.target.checked)}
            error={errors.consent}
            label={t("consent.required", {
              versi: config.privacyNotice.version,
              tanggal: formatDateLong(`${config.privacyNotice.date}T00:00:00+07:00`),
            })}
          />
          <Checkbox
            id="reg-age"
            checked={age}
            onChange={(e) => setAge(e.target.checked)}
            error={errors.age}
            label={t("consent.age")}
          />
          <Checkbox
            checked={promo}
            onChange={(e) => setPromo(e.target.checked)}
            label={t("consent.promo", { penyelenggara: t("consent.promoOrgDefault") })}
          />
          <p className="text-sm text-muted-foreground">
            {t("consent.note")}{" "}
            <Link
              to="/privasi"
              className="font-bold text-primary underline decoration-2 underline-offset-4 hover:text-primary-hover"
            >
              {t("consent.link")}
            </Link>
          </p>
        </fieldset>
        <div id="reg-turnstile" tabIndex={-1} className="empty:hidden">
          <TurnstileWidget
            ref={turnstile.ref}
            siteKey={siteKey}
            error={errors.turnstile}
            onToken={(token) => {
              turnstile.setToken(token);
              if (token) setErrors((prev) => ({ ...prev, turnstile: undefined }));
            }}
          />
        </div>
        {mutation.isError ? <Alert tone="danger" title={authErrorMessage(mutation.error)} /> : null}
        <Button
          type="submit"
          block
          disabled={lock.locked}
          loading={mutation.isPending}
          loadingText={t("loading.processing")}
        >
          {lock.locked
            ? t("auth.rateLimited.button", { n: lock.minutesLeft })
            : t("auth.register.submit")}
        </Button>
      </form>
    </AuthCard>
  );
}
