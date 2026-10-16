import { CheckCircleIcon } from "@phosphor-icons/react";
import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router";
import { api, errorMessage, unwrap } from "@/api/client";
import { Alert } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { t } from "@/copy/id";
import { AuthCard, isEmail } from "@/pages/auth/AuthCard";

/** /lupa-password: minta kode atur ulang. Respons selalu generik (tidak membocorkan akun). */
export default function LupaPassword() {
  const [email, setEmail] = useState("");
  const [error, setError] = useState<string>();
  const mutation = useMutation({
    mutationFn: () =>
      unwrap(api.POST("/api/v1/auth/forgot-password", { body: { email: email.trim() } })),
  });

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!isEmail(email)) {
      setError(email.trim() ? t("val.email") : t("val.required", { label: t("auth.login.email") }));
      return;
    }
    setError(undefined);
    mutation.mutate();
  };

  return (
    <AuthCard title={t("auth.forgot.title")}>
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
            {mutation.isError ? <Alert tone="danger" title={errorMessage(mutation.error)} /> : null}
            <Button
              type="submit"
              block
              loading={mutation.isPending}
              loadingText={t("loading.processing")}
            >
              {t("auth.forgot.submit")}
            </Button>
          </form>
        </>
      )}
      <Link
        to="/login"
        className="inline-flex min-h-11 items-center text-sm font-bold text-primary underline underline-offset-[3px]"
      >
        {t("btn.back")}
      </Link>
    </AuthCard>
  );
}
