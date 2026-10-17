import { useMutation } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useLocation, useNavigate, useSearchParams } from "react-router";
import { ApiError, api, errorMessage, unwrap } from "@/api/client";
import { Alert } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { OTPInput } from "@/components/ui/otp-input";
import { toast } from "@/components/ui/toast";
import { config } from "@/config";
import { t } from "@/copy/id";
import { formatClock } from "@/lib/idfmt";
import { AuthCard, isEmail } from "@/pages/auth/AuthCard";
import { authErrorMessage, unwrapWithRetry, useRetryLock } from "@/pages/auth/turnstile";

/** Kode verifikasi berlaku 10 menit (MICROCOPY §20.1). */
const OTP_TTL_MS = 10 * 60_000;

export function otpErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    switch (error.code) {
      case "OTP_EXPIRED":
        return t("err.otp.expired");
      case "OTP_TOO_MANY":
      case "TOO_MANY_ATTEMPTS":
        return t("err.otp.tooMany");
      case "OTP_WRONG":
      case "OTP_INVALID":
        return error.problem.detail || t("err.otp.wrongGeneric");
    }
  }
  return errorMessage(error);
}

/** Hitung mundur kirim ulang (detik). */
export function useCountdown(initial: number): [number, (s: number) => void] {
  const [left, setLeft] = useState(initial);
  useEffect(() => {
    if (left <= 0) return;
    const handle = setTimeout(() => setLeft((s) => s - 1), 1000);
    return () => clearTimeout(handle);
  }, [left]);
  return [left, setLeft];
}

/** /verifikasi-email: satu input OTP, jam berlaku absolut, kirim ulang dengan hitung mundur. */
export default function VerifikasiEmail() {
  const navigate = useNavigate();
  const location = useLocation();
  const [params] = useSearchParams();
  const initialEmail = params.get("email") ?? "";
  const sentAt = (location.state as { sentAt?: number } | null)?.sentAt ?? Date.now();
  const [email, setEmail] = useState(initialEmail);
  const [code, setCode] = useState("");
  const [expiresAt, setExpiresAt] = useState(sentAt + OTP_TTL_MS);
  const [codeError, setCodeError] = useState<string>();
  const [resendLeft, setResendLeft] = useCountdown(config.otpResendSeconds);
  // 429 RATE_LIMITED (batas per jaringan per jam): kunci tombol sampai Retry-After habis.
  // Server mengabaikan turnstile_token di rute ini, jadi widget tidak dimuat di sini.
  const lock = useRetryLock();

  const verify = useMutation({
    mutationFn: () =>
      unwrap(api.POST("/api/v1/auth/verify-email", { body: { email: email.trim(), code } })),
    onSuccess: () =>
      navigate(`/login?verified=1&email=${encodeURIComponent(email.trim())}`, { replace: true }),
    onError: (err) => setCodeError(otpErrorMessage(err)),
  });
  const resend = useMutation({
    mutationFn: () =>
      unwrapWithRetry(
        api.POST("/api/v1/auth/resend-verification", { body: { email: email.trim() } }),
      ),
    onError: (err) => lock.lockFrom(err),
    onSuccess: () => {
      setExpiresAt(Date.now() + OTP_TTL_MS);
      setResendLeft(config.otpResendSeconds);
      toast(t("toast.codeSent", { email: email.trim() }), "info");
    },
  });

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!/^\d{6}$/.test(code)) {
      setCodeError(t("val.otp"));
      return;
    }
    setCodeError(undefined);
    verify.mutate();
  };

  return (
    <AuthCard title={t("auth.verify.title")}>
      {params.get("resent") ? <Alert tone="info" title={t("err.login.unverified")} /> : null}
      {initialEmail ? (
        <p className="text-base text-muted-foreground">
          {t("auth.verify.body", { email: initialEmail })}
        </p>
      ) : null}
      <form noValidate onSubmit={submit} className="flex flex-col gap-4">
        {!initialEmail ? (
          <Field label={t("auth.login.email")}>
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
        ) : null}
        <Field
          label={t("auth.verify.code")}
          help={t("auth.verify.expiry", { jam: formatClock(expiresAt) })}
          error={codeError}
        >
          {(props) => <OTPInput {...props} value={code} onChange={setCode} />}
        </Field>
        <Button
          type="submit"
          block
          loading={verify.isPending}
          loadingText={t("loading.processing")}
        >
          {t("auth.verify.submit")}
        </Button>
      </form>
      {resend.isError ? <Alert tone="danger" title={authErrorMessage(resend.error)} /> : null}
      <Button
        variant="outline"
        block
        disabled={resendLeft > 0 || lock.locked || !isEmail(email)}
        loading={resend.isPending}
        onClick={() => resend.mutate()}
      >
        {lock.locked
          ? t("auth.rateLimited.button", { n: lock.minutesLeft })
          : resendLeft > 0
            ? t("auth.verify.resendIn", { detik: resendLeft })
            : t("auth.verify.resend")}
      </Button>
    </AuthCard>
  );
}
