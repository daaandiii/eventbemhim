import { CheckCircleIcon, EnvelopeSimpleIcon, InfoIcon } from "@phosphor-icons/react";
import { useMutation, useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Link, useParams } from "react-router";
import { ApiError, api, unwrap } from "@/api/client";
import type { components } from "@/api/schema";
import { Alert, ErrorState } from "@/components/States";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import { AuthCard, authLinkClass } from "@/pages/auth/AuthCard";

type UnsubscribeStatus = components["schemas"]["UnsubscribeStatus"];

/** Pola token di openapi (HMAC base64url 44 karakter); token lain tidak dikirim ke server. */
export const UNSUB_TOKEN_RE = /^[A-Za-z0-9_-]{44}$/;

const PATH = "/api/v1/email/unsubscribe/{token}" as const;

function isNotFound(err: unknown): boolean {
  return err instanceof ApiError && err.status === 404;
}

function isUnavailable(err: unknown): boolean {
  return err instanceof ApiError && (err.status === 503 || err.code === "UNSUBSCRIBE_UNAVAILABLE");
}

/**
 * /berhenti-langganan/:token (tautan di email promosi, notify.UnsubscribePagePath). GET hanya membaca
 * status (aman dari pemindai tautan email); consent baru ditarik setelah pengguna menekan tombol
 * (POST, idempoten). Tanpa login.
 */
export default function BerhentiLangganan() {
  const token = useParams().token ?? "";
  const validToken = UNSUB_TOKEN_RE.test(token);

  const status = useQuery({
    queryKey: ["unsubscribe", token],
    queryFn: () => unwrap(api.GET(PATH, { params: { path: { token } } })),
    enabled: validToken,
    retry: false,
    staleTime: Infinity,
  });
  const withdraw = useMutation({
    mutationFn: () => unwrap(api.POST(PATH, { params: { path: { token } } })),
  });

  const done: UnsubscribeStatus | undefined = withdraw.data;
  const current = done ?? status.data;
  const invalid = !validToken || isNotFound(status.error) || isNotFound(withdraw.error);

  const footer = (
    <div className="flex flex-wrap gap-x-6">
      <Link to="/app/profil" className={authLinkClass}>
        {pt("unsub.profile")}
      </Link>
      <Link to="/" className={authLinkClass}>
        {pt("unsub.home")}
      </Link>
    </div>
  );

  let content: ReactNode;
  if (invalid) {
    content = (
      <Alert tone="danger" title={pt("unsub.invalid.title")}>
        {pt("unsub.invalid.body")}
      </Alert>
    );
  } else if (status.isPending) {
    content = (
      <p role="status" className="text-base text-muted-foreground">
        {pt("unsub.loading")}
      </p>
    );
  } else if (status.isError) {
    content = isUnavailable(status.error) ? (
      <Alert tone="warning" title={pt("unsub.unavailable")} />
    ) : (
      <ErrorState error={status.error} onRetry={() => void status.refetch()} />
    );
  } else if (current && !current.subscribed) {
    content = done ? (
      <div role="status">
        <Alert tone="success" icon={CheckCircleIcon} title={pt("unsub.done.title")}>
          {pt("unsub.done.body", { email: current.email_masked })}
        </Alert>
      </div>
    ) : (
      <Alert tone="info" icon={InfoIcon} title={pt("unsub.already.title")}>
        {pt("unsub.already.body", { email: current.email_masked })}
      </Alert>
    );
  } else if (current) {
    content = (
      <>
        <p className="text-base text-foreground">
          {pt("unsub.lead", { email: current.email_masked })}
        </p>
        {withdraw.isError ? (
          isUnavailable(withdraw.error) ? (
            <Alert tone="warning" title={pt("unsub.unavailable")} />
          ) : (
            <ErrorState error={withdraw.error} />
          )
        ) : null}
        <Button
          variant="teal"
          block
          loading={withdraw.isPending}
          loadingText={t("loading.processing")}
          onClick={() => withdraw.mutate()}
        >
          {pt("unsub.btn")}
        </Button>
      </>
    );
  }

  return (
    <AuthCard title={pt("unsub.title")} icon={EnvelopeSimpleIcon} footer={footer}>
      {content}
    </AuthCard>
  );
}
