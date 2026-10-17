import { ArrowClockwiseIcon, EnvelopeSimpleIcon } from "@phosphor-icons/react";
import { useEffect, useRef, useState } from "react";
import { ErrorState, Skeleton } from "@/components/States";
import { StatusBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import {
  type EmailLogItem,
  type EmailSummary,
  type TicketEmailResend,
  useRegistrationEmails,
  useResendTicketEmail,
} from "@/features/panel/participants/api";
import { emailStateBadge, pesertaErrorMessage } from "@/features/panel/participants/format";
import { RoleNotice } from "@/features/panel/RoleNotice";
import { Disclosure } from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { formatDateTime } from "@/lib/idfmt";

function SummaryRow({ label, summary }: { label: string; summary: EmailSummary }) {
  const badge = emailStateBadge(summary.state, summary.level);
  return (
    <div className="flex flex-col gap-1">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-[13px] leading-5 font-semibold text-muted-foreground">{label}</span>
        <StatusBadge tone={badge.tone} icon={badge.icon} label={summary.label} size="sm" />
      </div>
      {summary.hint ? <p className="text-sm text-muted-foreground">{summary.hint}</p> : null}
    </div>
  );
}

function LogItem({ item }: { item: EmailLogItem }) {
  const badge = emailStateBadge(item.status, item.level);
  return (
    <li className="flex flex-col gap-1 border-t border-border pt-3 first:border-t-0 first:pt-0">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-bold">{item.template_label}</span>
        <StatusBadge tone={badge.tone} icon={badge.icon} label={item.status_label} size="sm" />
        {item.resend ? (
          <StatusBadge
            tone="teal"
            icon={ArrowClockwiseIcon}
            label={pt("pp.email.resendTag")}
            size="sm"
          />
        ) : null}
      </div>
      <span className="text-sm text-muted-foreground">
        {pt("pp.email.createdAt", { waktu: formatDateTime(item.created_at) })}
        {item.sent_at ? `, ${pt("pp.email.sentAt", { waktu: formatDateTime(item.sent_at) })}` : ""}
        {item.to_masked ? (
          <>
            {". "}
            <span className="font-mono text-[13px] text-meta">
              {pt("pp.email.to", { alamat: item.to_masked })}
            </span>
          </>
        ) : null}
      </span>
      {item.hint ? <p className="text-sm text-foreground">{item.hint}</p> : null}
    </li>
  );
}

/**
 * Status email tiket dan sertifikat satu pendaftaran + tombol kirim ulang email tiket.
 * GET .../registrations/{id}/emails, POST .../emails/ticket/resend (202, 409, 429).
 */
export function RegistrationEmailStatus({
  orgId,
  registrationId,
}: {
  orgId: string;
  registrationId: string;
}) {
  const emails = useRegistrationEmails(orgId, registrationId);
  const resend = useResendTicketEmail(orgId, registrationId);
  const canResend = useOrgRole(orgId).can("announce");
  const [message, setMessage] = useState<{ tone: "ok" | "error"; text: string } | null>(null);
  const [lastResend, setLastResend] = useState<TicketEmailResend | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const { refetch } = emails;

  useEffect(() => () => clearTimeout(timer.current), []);

  const doResend = async () => {
    setMessage(null);
    try {
      const res = await resend.mutateAsync();
      setLastResend(res);
      toast(pt("pp.resend.done", { n: res.remaining_24h }));
      setMessage({
        tone: "ok",
        text: pt("pp.resend.doneInline", { used: res.used_24h, remaining: res.remaining_24h }),
      });
      // Status email baru muncul setelah worker memproses outbox: muat ulang sebentar lagi.
      clearTimeout(timer.current);
      timer.current = setTimeout(() => void refetch(), 4000);
    } catch (err) {
      setMessage({ tone: "error", text: pesertaErrorMessage(err) });
    }
  };

  if (emails.isPending) {
    return (
      <div className="flex flex-col gap-2" aria-busy="true">
        <span className="sr-only">{pt("pp.email.loading")}</span>
        <Skeleton className="h-7 w-48" />
        <Skeleton className="h-7 w-56" />
      </div>
    );
  }
  if (emails.isError) {
    return <ErrorState error={emails.error} onRetry={() => void emails.refetch()} />;
  }
  const data = emails.data;
  const info = data.ticket_resend;
  const erased = data.ticket.state === "erased";
  const used = lastResend?.used_24h ?? info.used_24h;

  return (
    <div className="flex flex-col gap-3">
      <h4 className="flex items-center gap-2 text-sm font-bold">
        <EnvelopeSimpleIcon aria-hidden="true" weight="bold" className="size-4 shrink-0" />
        {pt("pp.email.title")}
      </h4>
      <SummaryRow label={pt("pp.email.ticket")} summary={data.ticket} />
      <SummaryRow label={pt("pp.email.certificate")} summary={data.certificate} />

      {erased ? null : !canResend ? (
        <RoleNotice orgId={orgId} action="announce" />
      ) : (
        <div className="flex flex-col gap-2">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <Button
              variant="outline"
              size="sm"
              disabled={!info.allowed}
              loading={resend.isPending}
              onClick={() => void doResend()}
            >
              <ArrowClockwiseIcon aria-hidden="true" />
              {pt("pp.resend.button")}
            </Button>
            <span className="text-sm text-muted-foreground">
              {pt("pp.resend.usage", { used, limit: info.limit_24h })}
            </span>
          </div>
          {!info.allowed && info.reason ? (
            <p className="text-sm text-muted-foreground">
              {info.reason}
              {info.next_allowed_at
                ? ` ${pt("pp.resend.nextAt", { waktu: formatDateTime(info.next_allowed_at) })}`
                : ""}
            </p>
          ) : null}
        </div>
      )}
      <p
        aria-live="polite"
        className={
          message?.tone === "error"
            ? "text-sm font-bold text-destructive"
            : "text-sm font-semibold text-foreground"
        }
      >
        {message?.text ?? ""}
      </p>

      {erased ? (
        <p className="text-sm text-muted-foreground">{pt("pp.email.erased")}</p>
      ) : (
        <Disclosure summary={pt("pp.email.history", { n: data.items.length })}>
          {data.items.length === 0 ? (
            <p className="pt-2 text-sm text-muted-foreground">{pt("pp.email.historyEmpty")}</p>
          ) : (
            <ul className="flex flex-col gap-3 pt-2">
              {data.items.map((it) => (
                <LogItem
                  key={`${it.created_at}-${it.template}-${it.status}-${it.resend}`}
                  item={it}
                />
              ))}
            </ul>
          )}
        </Disclosure>
      )}
    </div>
  );
}
