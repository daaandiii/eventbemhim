import { CheckCircleIcon } from "@phosphor-icons/react";
import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router";
import { api } from "@/api/client";
import { Alert } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { t } from "@/copy/id";
import { AuthCard, authLinkClass, isEmail } from "@/pages/auth/AuthCard";
import {
  authErrorMessage,
  TurnstileWidget,
  unwrapWithRetry,
  useAuthConfig,
  useRetryLock,
  useTurnstileToken,
} from "@/pages/auth/turnstile";

/** /lupa-password: minta kode atur ulang. Respons selalu generik (tidak membocorkan akun). */
export default function LupaPassword() {
  const [email, setEmail] = useState("");
  const [error, setError] = useState<string>();
  const [turnstileError, setTurnstileError] = useState<string>();
  const { config: authConfig } = useAuthConfig();
  const siteKey = authConfig.turnstile_site_key;
  const turnstile = useTurnstileToken();
  const lock = useRetryLock();
  const mutation = useMutation({
    mutationFn: () =>
      unwrapWithRetry(
        api.POST("/api/v1/auth/forgot-password", {
          body: {
            email: email.trim(),
            ...(siteKey && turnstile.token ? { turnstile_token: turnstile.token } : {}),
          },
        }),
      ),
    onError: (err) => lock.lockFrom(err),
    // Token Turnstile sekali pakai: reset setelah setiap respons.
    onSettled: () => {
      if (siteKey) turnstile.reset();
    },
  });

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!isEmail(email)) {
      setError(email.trim() ? t("val.email") : t("val.required", { label: t("auth.login.email") }));
      return;
    }
    setError(undefined);
    if (siteKey && !turnstile.token) {
      setTurnstileError(t("auth.turnstile.required"));
      return;
    }
    setTurnstileError(undefined);
    mutation.mutate();
  };

  return (
    <AuthCard
      title={t("auth.forgot.title")}
      footer={
        <Link to="/login" className={`${authLinkClass} text-sm`}>
          {t("btn.back")}
        </Link>
      }
    >
      {mutation.isSuccess ? (
        <>
          <Alert
            tone="success"
            icon={CheckCircleIcon}
            title={t("auth.forgot.sent", { email: email.trim() })}
          />
          <Button asChild block>
            <Link to={`/reset-password?email=${encodeURIComponent(email.trim())}`}>
              {t("btn.next")}
            </Link>
          </Button>
        </>
      ) : (
        <>
          <p className="text-base text-muted-foreground">{t("auth.forgot.body")}</p>
          <form noValidate onSubmit={submit} className="flex flex-col gap-4">
            <Field label={t("auth.login.email")} error={error}>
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
            <TurnstileWidget
              ref={turnstile.ref}
              siteKey={siteKey}
              error={turnstileError}
              onToken={(token) => {
                turnstile.setToken(token);
                if (token) setTurnstileError(undefined);
              }}
            />
            {mutation.isError ? (
              <Alert tone="danger" title={authErrorMessage(mutation.error)} />
            ) : null}
            <Button
              type="submit"
              block
              disabled={lock.locked}
              loading={mutation.isPending}
              loadingText={t("loading.processing")}
            >
              {lock.locked
                ? t("auth.rateLimited.button", { n: lock.minutesLeft })
                : t("auth.forgot.submit")}
            </Button>
          </form>
        </>
      )}
    </AuthCard>
  );
}
