import {
  CalendarBlankIcon,
  MapPinIcon,
  UsersThreeIcon,
  WarningCircleIcon,
} from "@phosphor-icons/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { ApiError, api, errorMessage, unwrap } from "@/api/client";
import { useEvent } from "@/api/queries";
import type { EventDetail as EventDetailType } from "@/api/types";
import { useAuth } from "@/auth/store";
import { isDemoEvent, TypographicCover } from "@/components/EventCard";
import { PageHeading } from "@/components/PageHeading";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { DemoChip } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Checkbox, Field, Input } from "@/components/ui/input";
import { config } from "@/config";
import { t } from "@/copy/id";
import { type EventCta, eventCta } from "@/features/journey/journey";
import { formatDateLong, formatDateTime, formatRupiah, formatTimeRange } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";

/** Deskripsi "Markdown terbatas" dirender sebagai paragraf teks biasa (tanpa HTML). */
function Prose({ text }: { text: string }) {
  return (
    <div className="flex max-w-[68ch] flex-col gap-4 text-lg">
      {text
        .split(/\n{2,}/)
        .map((para) => para.trim())
        .filter(Boolean)
        .map((para) => (
          <p key={para.slice(0, 32)}>{para}</p>
        ))}
    </div>
  );
}

export default function EventDetail() {
  const { slug = "" } = useParams();
  const { data: event, isPending, isError, error, refetch } = useEvent(slug);
  usePageTitle(event?.title ?? (isError ? t("event.notFound.title") : undefined));

  if (isPending) {
    return (
      <div className="mx-auto w-full max-w-[72rem] px-4 py-10 sm:px-6 lg:px-8">
        <LoadingBlock rows={3} />
      </div>
    );
  }
  if (isError || !event) {
    const notFound = error instanceof ApiError && error.status === 404;
    return (
      <div className="mx-auto flex w-full max-w-[40rem] flex-col gap-6 px-4 py-12 sm:px-6">
        <PageHeading>{notFound ? t("event.notFound.title") : t("err.title")}</PageHeading>
        {notFound ? (
          <EmptyState
            body={t("event.notFound.body")}
            action={
              <Button asChild variant="outline">
                <Link to="/events">{t("btn.seeEvents")}</Link>
              </Button>
            }
          />
        ) : (
          <ErrorState error={error} onRetry={() => void refetch()} />
        )}
      </div>
    );
  }
  return <EventDetailView event={event} />;
}

function EventDetailView({ event }: { event: EventDetailType }) {
  const { status } = useAuth();
  const navigate = useNavigate();
  const [registerOpen, setRegisterOpen] = useState(false);
  const cta = eventCta(event, { authenticated: status === "authenticated", formatDateTime });

  const onCta = () => {
    const a = cta.action;
    switch (a.type) {
      case "login":
        navigate(`/login?next=${encodeURIComponent(`/events/${event.slug}`)}`);
        break;
      case "register":
        setRegisterOpen(true);
        break;
      case "registration":
        navigate(`/app/pendaftaran/${a.registrationId}`);
        break;
      case "ticket":
        navigate(`/app/tiket?pendaftaran=${a.registrationId}`);
        break;
      case "certificate":
        navigate("/app/sertifikat");
        break;
      case "none":
        break;
    }
  };

  const price = event.is_free ? t("event.free") : formatRupiah(event.price_idr);

  return (
    <div className="mx-auto w-full max-w-[72rem] px-4 pt-6 pb-36 sm:px-6 lg:grid lg:grid-cols-12 lg:gap-8 lg:px-8 lg:pb-16">
      <article className="flex flex-col gap-6 lg:col-span-8">
        <div className="relative overflow-hidden rounded-lg border border-border">
          <TypographicCover title={event.title} startsAt={event.starts_at} large />
          {isDemoEvent(event) ? <DemoChip className="absolute top-3 right-3" /> : null}
        </div>
        <PageHeading>{event.title}</PageHeading>
        {event.summary ? (
          <p className="max-w-[68ch] text-lg text-muted-foreground">{event.summary}</p>
        ) : null}
        {/* Satu lapis div per grup dt/dd langsung di bawah dl (aturan axe dlitem); ikon aria-hidden di kolom 1. */}
        <dl className="grid gap-4 sm:grid-cols-2">
          <div className="grid grid-cols-[1.5rem_1fr] content-start gap-x-3">
            <CalendarBlankIcon
              aria-hidden="true"
              className="row-span-2 mt-0.5 size-6 text-muted-foreground"
            />
            <dt className="col-start-2 text-sm font-bold text-muted-foreground">
              {t("event.when")}
            </dt>
            <dd className="col-start-2">
              {formatDateLong(event.starts_at)}
              <br />
              {formatTimeRange(event.starts_at, event.ends_at)}
            </dd>
          </div>
          {event.venue ? (
            <div className="grid grid-cols-[1.5rem_1fr] content-start gap-x-3">
              <MapPinIcon
                aria-hidden="true"
                className="row-span-2 mt-0.5 size-6 text-muted-foreground"
              />
              <dt className="col-start-2 text-sm font-bold text-muted-foreground">
                {t("event.where")}
              </dt>
              <dd className="col-start-2">{event.venue}</dd>
            </div>
          ) : null}
          <div className="grid grid-cols-[1.5rem_1fr] content-start gap-x-3">
            <UsersThreeIcon
              aria-hidden="true"
              className="row-span-2 mt-0.5 size-6 text-muted-foreground"
            />
            <dt className="col-start-2 text-sm font-bold text-muted-foreground">
              {t("event.org")}
            </dt>
            <dd className="col-start-2">{event.org.name}</dd>
          </div>
          <div className="grid grid-cols-[1.5rem_1fr] content-start gap-x-3">
            <dt className="col-start-2 text-sm font-bold text-muted-foreground">
              {t("event.price")}
            </dt>
            <dd className="col-start-2 font-bold tabular-nums">{price}</dd>
            <dd className="col-start-2 text-sm text-muted-foreground">
              {t("event.quota", { n: event.capacity })},{" "}
              {t("event.seatsLeft", { n: Math.max(0, event.seats_available) })}
            </dd>
          </div>
        </dl>
        {event.description ? (
          <section aria-labelledby="tentang" className="flex flex-col gap-3">
            <h2 id="tentang" className="font-display text-2xl font-bold">
              {t("event.about")}
            </h2>
            <Prose text={event.description} />
          </section>
        ) : null}
        {event.registration_closes_at ? (
          <p className="text-sm text-muted-foreground">
            {t("event.regCloses", { tanggal_jam: formatDateTime(event.registration_closes_at) })}
          </p>
        ) : null}
      </article>

      <aside className="hidden lg:col-span-4 lg:block">
        <div className="sticky top-24 flex flex-col gap-3 rounded-lg border border-border bg-card p-6">
          <p className="font-display text-[32px] leading-9 font-extrabold tabular-nums">{price}</p>
          <CtaBlock cta={cta} onClick={onCta} />
        </div>
      </aside>

      <div className="fixed inset-x-0 bottom-0 z-40 border-t border-border bg-card px-4 pt-3 pb-[calc(12px+env(safe-area-inset-bottom))] shadow-(--shadow-1) lg:hidden">
        <div className="mx-auto flex max-w-[72rem] items-center gap-4">
          <p className="shrink-0 text-base font-bold tabular-nums">{price}</p>
          <div className="flex-1">
            <CtaBlock cta={cta} onClick={onCta} compact />
          </div>
        </div>
      </div>

      {registerOpen ? (
        <RegisterDialog event={event} open={registerOpen} onOpenChange={setRegisterOpen} />
      ) : null}
    </div>
  );
}

function CtaBlock({
  cta,
  onClick,
  compact = false,
}: {
  cta: EventCta;
  onClick: () => void;
  compact?: boolean;
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <Button
        size="lg"
        block
        onClick={cta.enabled ? onClick : undefined}
        aria-disabled={cta.enabled ? undefined : true}
        className={compact ? "h-12" : undefined}
      >
        {cta.label}
      </Button>
      {cta.help ? <p className="text-sm text-muted-foreground">{cta.help}</p> : null}
    </div>
  );
}

type RegisterErrors = Partial<Record<"consent" | "age" | "npm" | "form", string>>;

/** Form persetujuan PDP sebelum mendaftar (PLAN §8.4, MICROCOPY §14). Checkbox tidak tercentang. */
function RegisterDialog({
  event,
  open,
  onOpenChange,
}: {
  event: EventDetailType;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [consent, setConsent] = useState(false);
  const [age, setAge] = useState(false);
  const [promo, setPromo] = useState(false);
  const { user } = useAuth();
  const [npm, setNpm] = useState(user?.npm ?? "");
  const [errors, setErrors] = useState<RegisterErrors>({});

  const mutation = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/api/v1/events/{eventId}/registrations", {
          params: { path: { eventId: event.id } },
          body: {
            adult_confirmed: age,
            privacy_notice_version: config.privacyNotice.version,
            promotion_consent: promo,
            npm: event.requires_npm ? npm : undefined,
          },
        }),
      ),
    onSuccess: async (reg) => {
      await queryClient.invalidateQueries({ queryKey: ["me"] });
      await queryClient.invalidateQueries({ queryKey: ["event", event.slug] });
      onOpenChange(false);
      navigate(`/app/pendaftaran/${reg.id}`);
    },
    onError: (err) => setErrors({ form: errorMessage(err) }),
  });

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const next: RegisterErrors = {};
    if (!consent) next.consent = t("consent.error.required");
    if (!age) next.age = t("consent.error.age");
    if (event.requires_npm) {
      if (!npm.trim()) next.npm = t("val.required", { label: t("consent.npmLabel") });
      else if (!/^\d+$/.test(npm.trim())) next.npm = t("val.npm");
    }
    setErrors(next);
    if (Object.keys(next).length === 0) mutation.mutate();
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title={t("consent.title")} size="form">
      <form noValidate onSubmit={submit} className="flex flex-col gap-4">
        <p className="text-base text-muted-foreground">
          {t("consent.body", {
            PDP_CONTROLLER_NAME: config.pdpControllerName,
            npm: event.requires_npm ? ", NPM" : "",
            hp: "",
          })}
        </p>
        {event.requires_npm ? (
          <Field label={t("consent.npmLabel")} help={t("profile.npmHelp")} error={errors.npm}>
            {(props) => (
              <Input
                {...props}
                inputMode="numeric"
                autoComplete="off"
                value={npm}
                onChange={(e) => setNpm(e.target.value)}
              />
            )}
          </Field>
        ) : null}
        <div className="flex flex-col">
          <Checkbox
            checked={consent}
            onChange={(e) => setConsent(e.target.checked)}
            error={errors.consent}
            label={t("consent.required", {
              versi: config.privacyNotice.version,
              tanggal: formatDateLong(`${config.privacyNotice.date}T00:00:00+07:00`),
            })}
          />
          <Checkbox
            checked={age}
            onChange={(e) => setAge(e.target.checked)}
            error={errors.age}
            label={t("consent.age")}
          />
          <Checkbox
            checked={promo}
            onChange={(e) => setPromo(e.target.checked)}
            label={t("consent.promo", { penyelenggara: event.org.name })}
          />
        </div>
        <p className="text-sm text-muted-foreground">
          {t("consent.note")}{" "}
          <Link
            to="/privasi"
            target="_blank"
            className="font-bold text-primary underline underline-offset-[3px]"
          >
            {t("consent.link")}
          </Link>
        </p>
        {errors.form ? (
          <p role="alert" className="flex items-start gap-2 text-sm text-destructive">
            <WarningCircleIcon
              aria-hidden="true"
              weight="bold"
              className="mt-0.5 size-4 shrink-0"
            />
            {errors.form}
          </p>
        ) : null}
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t("btn.cancel")}
          </Button>
          <Button type="submit" loading={mutation.isPending} loadingText={t("loading.processing")}>
            {event.is_free ? t("consent.submitFree") : t("consent.submitPaid")}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
