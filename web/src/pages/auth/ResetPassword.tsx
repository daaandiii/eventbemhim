import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate, useSearchParams } from "react-router";
import { api, unwrap } from "@/api/client";
import { Alert } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Field, Input, PasswordInput } from "@/components/ui/input";
import { OTPInput } from "@/components/ui/otp-input";
import { config } from "@/config";
import { t } from "@/copy/id";
import { AuthCard, isEmail } from "@/pages/auth/AuthCard";
import { otpErrorMessage } from "@/pages/auth/VerifikasiEmail";

type Errors = Partial<Record<"email" | "code" | "password", string>>;

/** /reset-password: email + kode dari email + kata sandi baru. */
export default function ResetPassword() {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [email, setEmail] = useState(params.get("email") ?? "");
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [errors, setErrors] = useState<Errors>({});

  const mutation = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/api/v1/auth/reset-password", {
          body: { email: email.trim(), code, new_password: password },
        }),
      ),
    onSuccess: () => navigate("/login?reset=1", { replace: true }),
  });

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const next: Errors = {};
    if (!isEmail(email))
      next.email = email.trim()
        ? t("val.email")
        : t("val.required", { label: t("auth.login.email") });
    if (!/^\d{6}$/.test(code)) next.code = t("val.otp");
    if (password.length < config.passwordMin)
      next.password = t("val.passwordMin", { min: config.passwordMin });
    setErrors(next);
    if (Object.keys(next).length === 0) mutation.mutate();
  };

  return (
    <AuthCard title={t("auth.reset.title")}>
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
        <Field label={t("auth.reset.code")} error={errors.code}>
          {(props) => <OTPInput {...props} value={code} onChange={setCode} />}
        </Field>
        <Field
          label={t("auth.reset.newPassword")}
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
        {mutation.isError ? <Alert tone="danger" title={otpErrorMessage(mutation.error)} /> : null}
        <Button type="submit" block loading={mutation.isPending} loadingText={t("btn.saving")}>
          {t("auth.reset.submit")}
        </Button>
      </form>
    </AuthCard>
  );
}
