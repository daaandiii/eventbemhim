import { CheckCircleIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { Link, Navigate, useNavigate, useSearchParams } from "react-router";
import { ApiError, api, errorMessage, unwrap } from "@/api/client";
import { setSession, useAuth } from "@/auth/store";
import { CopyButton } from "@/components/CopyButton";
import { GoogleButton, isInAppBrowser } from "@/components/GoogleButton";
import { Alert } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Field, Input, PasswordInput } from "@/components/ui/input";
import { type CopyKey, t } from "@/copy/id";
import { AuthCard, isEmail, safeNext } from "@/pages/auth/AuthCard";

const GOOGLE_ERRORS: Record<string, CopyKey> = {
  unverified: "err.google.unverified",
  email_unverified: "err.google.unverified",
  need_password: "err.google.needPassword",
  account_exists: "err.google.needPassword",
  cancelled: "err.google.cancelled",
  access_denied: "err.google.cancelled",
};

function loginErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.status === 401 || error.code === "INVALID_CREDENTIALS") return t("err.login");
    if (error.status === 429 || error.code === "LOGIN_LOCKED") return t("err.login.locked");
  }
  return errorMessage(error);
}

/** /login: email + kata sandi, Google (dinonaktifkan di in-app browser), tautan Privasi. */
export default function Login() {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const next = safeNext(params.get("next"));
  const { status } = useAuth();
  const inApp = typeof navigator !== "undefined" && isInAppBrowser(navigator.userAgent);
  const googleError = params.get("error");
  const [email, setEmail] = useState(params.get("email") ?? "");
  const [password, setPassword] = useState("");
  const [errors, setErrors] = useState<{ email?: string; password?: string }>({});

  const mutation = useMutation({
    mutationFn: () =>
      unwrap(api.POST("/api/v1/auth/login", { body: { email: email.trim(), password } })),
    onSuccess: (body) => {
      setSession(body);
      navigate(next, { replace: true });
    },
    onError: (error) => {
      if (
        error instanceof ApiError &&
        (error.code === "EMAIL_UNVERIFIED" || error.status === 403)
      ) {
        navigate(`/verifikasi-email?email=${encodeURIComponent(email.trim())}&resent=1`);
      }
    },
  });

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const nextErrors: typeof errors = {};
    if (!email.trim()) nextErrors.email = t("val.required", { label: t("auth.login.email") });
    else if (!isEmail(email)) nextErrors.email = t("val.email");
    if (!password) nextErrors.password = t("val.required", { label: t("auth.login.password") });
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length === 0) mutation.mutate();
  };

  // Sudah masuk (mis. tab lain baru login): langsung ke tujuan.
  if (status === "authenticated" && !mutation.isPending) {
    return <Navigate to={next} replace />;
  }

  return (
    <AuthCard title={t("auth.login.title")}>
      {params.get("verified") ? (
        <Alert tone="success" icon={CheckCircleIcon} title={t("auth.verify.success")} />
      ) : null}
      {params.get("reset") ? (
        <Alert tone="success" icon={CheckCircleIcon} title={t("auth.reset.success")} />
      ) : null}
      {googleError ? (
        <Alert tone="danger" title={t(GOOGLE_ERRORS[googleError] ?? "err.google.failed")} />
      ) : null}
      {inApp ? (
        <Alert tone="warning" title={t("auth.inApp.title")}>
          <p>{t("auth.inApp.body")}</p>
          <CopyButton
            className="mt-3"
            value={typeof window === "undefined" ? "" : window.location.href}
            label={t("auth.inApp.copy")}
            copiedLabel={t("btn.linkCopied")}
          />
        </Alert>
      ) : null}
      <GoogleButton returnTo={next} disabled={inApp} />
      <div className="flex items-center gap-3 text-sm text-muted-foreground">
        <span aria-hidden="true" className="h-px flex-1 bg-border" />
        {t("auth.or")}
        <span aria-hidden="true" className="h-px flex-1 bg-border" />
      </div>
      <form noValidate onSubmit={submit} className="flex flex-col gap-4">
        <Field label={t("auth.login.email")} error={errors.email}>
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
        <Field label={t("auth.login.password")} error={errors.password}>
          {(props) => (
            <PasswordInput
              {...props}
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          )}
        </Field>
        {mutation.isError ? (
          <p role="alert" className="flex items-start gap-2 text-sm text-destructive">
            <WarningCircleIcon
              aria-hidden="true"
              weight="bold"
              className="mt-0.5 size-4 shrink-0"
            />
            {loginErrorMessage(mutation.error)}
          </p>
        ) : null}
        <Button
          type="submit"
          block
          loading={mutation.isPending}
          loadingText={t("loading.processing")}
        >
          {t("auth.login.submit")}
        </Button>
      </form>
      <ul className="flex flex-col gap-1 text-sm">
        <li>
          <Link
            to="/lupa-password"
            className="inline-flex min-h-11 items-center font-bold text-primary underline underline-offset-[3px]"
          >
            {t("auth.login.forgot")}
          </Link>
        </li>
        <li>
          <Link
            to={`/register${params.get("next") ? `?next=${encodeURIComponent(next)}` : ""}`}
            className="inline-flex min-h-11 items-center font-bold text-primary underline underline-offset-[3px]"
          >
            {t("auth.login.noAccount")}
          </Link>
        </li>
        <li>
          <Link
            to="/privasi"
            className="inline-flex min-h-11 items-center font-bold text-primary underline underline-offset-[3px]"
          >
            {t("auth.login.privacy")}
          </Link>
        </li>
      </ul>
    </AuthCard>
  );
}
