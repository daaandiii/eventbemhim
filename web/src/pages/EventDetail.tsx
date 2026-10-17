import {
  ArrowRightIcon,
  CalendarBlankIcon,
  CheckCircleIcon,
  ClockCountdownIcon,
  FlagIcon,
  type Icon,
  MapPinIcon,
  ProhibitIcon,
  TicketIcon,
  UsersThreeIcon,
  WarningCircleIcon,
  WarningIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { ApiError, api, errorMessage, unwrap } from "@/api/client";
import { useEvent } from "@/api/queries";
import type { EventDetail as EventDetailType } from "@/api/types";
import { useAuth } from "@/auth/store";
import { ct } from "@/components/copy";
import { DateTile, type DateTileTone, eventPhase, isDemoEvent } from "@/components/EventCard";
import { PageHeading } from "@/components/PageHeading";
import { Perforation } from "@/components/Perforation";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { DemoChip, StatusBadge } from "@/components/StatusBadge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Checkbox, Field, Input } from "@/components/ui/input";
import { config } from "@/config";
import { t } from "@/copy/id";
import { type EventCta, eventCta } from "@/features/journey/journey";
import { formatDateLong, formatDateTime, formatRupiah, formatTimeRange } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { RingPattern } from "@/pages/Beranda";

const shell = "mx-auto w-full max-w-[72rem] px-4 sm:px-6 lg:px-8";

/** Pita judul teal arah B (menyambung header): tautan kembali ke daftar, lalu isi halaman. */
function Band({ children }: { children: ReactNode }) {
  return (
    <section className="surface-inverse relative overflow-hidden bg-primary text-primary-foreground">
      <RingPattern corner className="lg:size-56 xl:size-72" />
      <div className={cn(shell, "relative pt-3 pb-10 md:pt-4 md:pb-14")}>
        <Link
          to="/events"
          className="-ml-2 inline-flex min-h-11 items-center gap-2 rounded-full px-2 text-sm font-bold text-white transition-colors hover:bg-white/12"
        >
          {/* Panah kanan yang diputar: ikon yang sudah ada di bundel, bukan ikon baru. */}
          <ArrowRightIcon aria-hidden="true" weight="bold" className="size-4 shrink-0 rotate-180" />
          {t("events.title")}
        </Link>
        {children}
      </div>
    </section>
  );
}

/** Deskripsi "Markdown terbatas" dirender sebagai paragraf teks biasa (tanpa HTML). */
function Prose({ text }: { text: string }) {
  return (
    <div className="flex max-w-[68ch] flex-col gap-4 text-lg leading-relaxed">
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
      <div className="pb-16">
        <Band>
          <div aria-hidden="true" className="mt-4 flex items-start gap-5 md:gap-7">
            <span className="block h-[118px] w-[86px] shrink-0 rounded-lg bg-white/15 md:h-[136px] md:w-[104px]" />
            <span className="mt-12 block h-10 w-2/3 max-w-[28rem] rounded-full bg-white/15" />
          </div>
        </Band>
        <div className={cn(shell, "pt-8 md:pt-10")}>
          <LoadingBlock rows={3} />
        </div>
      </div>
    );
  }
  if (isError || !event) {
    const notFound = error instanceof ApiError && error.status === 404;
    return (
      <div className="pb-16">
        <Band>
          <PageHeading className="mt-4 text-white">
            {notFound ? t("event.notFound.title") : t("err.title")}
          </PageHeading>
        </Band>
        <div className={cn(shell, "max-w-[44rem] pt-8 md:pt-10")}>
          {notFound ? (
            <EmptyState
              icon={CalendarBlankIcon}
              body={t("event.notFound.body")}
              action={
                <Link to="/events" className={buttonVariants({ variant: "secondary" })}>
                  {t("btn.seeEvents")}
                </Link>
              }
            />
          ) : (
            <ErrorState error={error} onRetry={() => void refetch()} />
          )}
        </div>
      </div>
    );
  }
  return <EventDetailView event={event} />;
}

/** Satu baris rincian: dt berisi ubin ikon (dekoratif) dan label, dd di bawahnya. */
function InfoItem({
  icon: IconCmp,
  label,
  children,
}: {
  icon: Icon;
  label: string;
  children: ReactNode;
}) {
  return (
    <div className="relative min-h-11 pl-[3.75rem]">
      <dt className="text-sm font-bold text-muted-foreground">
        <span
          aria-hidden="true"
          className="absolute top-0 left-0 inline-flex size-11 items-center justify-center rounded-[14px] bg-muted text-primary"
        >
          <IconCmp weight="bold" className="size-[22px]" />
        </span>
        {label}
      </dt>
      {children}
    </div>
  );
}

/** Chip kuota: penuh (netral), sedikit (kuning + ikon peringatan), atau masih banyak (tint teal). */
function SeatsBadge({ seats }: { seats: number }) {
  if (seats <= 0) {
    return <StatusBadge tone="neutral" icon={ProhibitIcon} label={t("cta.full")} />;
  }
  const few = seats <= 10;
  return (
    <StatusBadge
      tone={few ? "warning" : "info"}
      icon={few ? WarningIcon : UsersThreeIcon}
      label={t("event.seatsLeft", { n: seats })}
    />
  );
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
  const phase = eventPhase(event);
  const cancelled = event.status === "cancelled";
  const ended = !cancelled && (event.status === "closed" || phase === "ended");
  const live = !cancelled && !ended && phase === "live";
  const tileTone: DateTileTone = cancelled || ended ? "neutral" : live ? "spark" : "card";
  const demo = isDemoEvent(event);
  const hasChips = cancelled || ended || live || demo;

  return (
    <article className="lg:pb-16">
      <Band>
        <div className="mt-4 lg:grid lg:grid-cols-12 lg:gap-8">
          <div className="flex flex-col gap-5 sm:flex-row sm:items-start md:gap-7 lg:col-span-8">
            <DateTile startsAt={event.starts_at} tone={tileTone} large />
            <div className="min-w-0 flex-1">
              {hasChips ? (
                <div className="mb-3 flex flex-wrap items-center gap-2">
                  {live ? <StatusBadge tone="live" label={ct("card.live")} /> : null}
                  {cancelled ? (
                    <StatusBadge
                      tone="neutral"
                      icon={XCircleIcon}
                      label={t("cta.eventCancelled")}
                    />
                  ) : null}
                  {ended ? (
                    <StatusBadge tone="neutral" icon={CheckCircleIcon} label={ct("card.ended")} />
                  ) : null}
                  {demo ? <DemoChip inverse /> : null}
                </div>
              ) : null}
              <PageHeading className="text-white">{event.title}</PageHeading>
              {event.summary ? (
                <p className="mt-3 max-w-[60ch] text-lg leading-relaxed text-ink-muted">
                  {event.summary}
                </p>
              ) : null}
            </div>
          </div>
        </div>
      </Band>

      <div className={cn(shell, "pt-8 md:pt-10 lg:grid lg:grid-cols-12 lg:gap-8")}>
        <div className="flex flex-col gap-8 lg:col-span-8">
          <div className="rounded-3xl bg-card p-5 text-card-foreground shadow-card md:p-7">
            {/* Satu div per grup dt/dd langsung di bawah dl (aturan axe dlitem); ikon ada di dalam dt. */}
            <dl className="grid gap-x-8 gap-y-6 sm:grid-cols-2">
              <InfoItem icon={CalendarBlankIcon} label={t("event.when")}>
                <dd className="mt-0.5 font-semibold">{formatDateLong(event.starts_at)}</dd>
                <dd className="text-meta">{formatTimeRange(event.starts_at, event.ends_at)}</dd>
              </InfoItem>
              {event.venue ? (
                <InfoItem icon={MapPinIcon} label={t("event.where")}>
                  <dd className="mt-0.5 font-semibold">{event.venue}</dd>
                </InfoItem>
              ) : null}
              <InfoItem icon={FlagIcon} label={t("event.org")}>
                <dd className="mt-0.5 font-semibold">{event.org.name}</dd>
              </InfoItem>
              <InfoItem icon={TicketIcon} label={t("event.price")}>
                <dd className="mt-0.5 font-bold tabular-nums">{price}</dd>
                <dd className="text-sm text-meta">
                  {t("event.quota", { n: event.capacity })},{" "}
                  {t("event.seatsLeft", { n: Math.max(0, event.seats_available) })}
                </dd>
              </InfoItem>
            </dl>
            {event.registration_closes_at ? (
              <p className="mt-6 flex items-start gap-2.5 border-t border-border pt-4 text-sm text-muted-foreground">
                <ClockCountdownIcon
                  aria-hidden="true"
                  weight="bold"
                  className="mt-0.5 size-4 shrink-0 text-primary"
                />
                {t("event.regCloses", {
                  tanggal_jam: formatDateTime(event.registration_closes_at),
                })}
              </p>
            ) : null}
          </div>
          {event.description ? (
            <section aria-labelledby="tentang" className="flex flex-col gap-4">
              <h2
                id="tentang"
                className="font-display text-[26px] leading-tight font-extrabold tracking-[-0.02em]"
              >
                {t("event.about")}
              </h2>
              <Prose text={event.description} />
            </section>
          ) : null}
        </div>

        <aside className="hidden lg:col-span-4 lg:block">
          {/* Kartu tiket menumpang pita teal lalu menempel saat digulir. */}
          <div className="sticky top-6 -mt-36 overflow-hidden rounded-3xl bg-card text-card-foreground shadow-raised">
            <div className="flex flex-col gap-3 px-6 pt-6 pb-5">
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <p className="text-xs font-semibold text-muted-foreground">{ct("card.price")}</p>
                  <p className="font-display text-[34px] leading-[1.1] font-extrabold tracking-[-0.02em] tabular-nums">
                    {price}
                  </p>
                </div>
                <span
                  aria-hidden="true"
                  className="inline-flex size-12 shrink-0 items-center justify-center rounded-2xl bg-spark text-spark-foreground"
                >
                  <TicketIcon weight="bold" className="size-6" />
                </span>
              </div>
              {cancelled || ended ? null : <SeatsBadge seats={event.seats_available} />}
              <p className="text-sm text-muted-foreground">
                {t("event.quota", { n: event.capacity })}
              </p>
            </div>
            <Perforation />
            <div className="px-6 pt-3 pb-6">
              <CtaBlock cta={cta} onClick={onCta} />
            </div>
          </div>
        </aside>
      </div>

      {/* Sticky (bukan fixed): menempel di bawah layar selama artikel terlihat, lalu berhenti di
          ujung artikel sehingga footer (catatan pengendali data) tidak pernah tertutup. */}
      <div className="sticky bottom-0 z-40 mt-10 rounded-t-3xl bg-card px-4 pt-3 pb-[calc(12px+env(safe-area-inset-bottom))] text-card-foreground shadow-[0_-12px_32px_rgb(15_42_34/0.12)] lg:hidden">
        <div className="mx-auto flex max-w-[72rem] items-center gap-4">
          <div className="shrink-0">
            <p className="text-xs font-semibold text-muted-foreground">{ct("card.price")}</p>
            <p className="font-display text-[22px] leading-tight font-extrabold tracking-[-0.015em] tabular-nums">
              {price}
            </p>
          </div>
          <div className="min-w-0 flex-1">
            <CtaBlock cta={cta} onClick={onCta} compact />
          </div>
        </div>
      </div>

      {registerOpen ? (
        <RegisterDialog event={event} open={registerOpen} onOpenChange={setRegisterOpen} />
      ) : null}
    </article>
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
      {/* Label CTA boleh turun baris di layar sempit (320px) alih-alih meluap dari tombol. */}
      <Button
        size={compact ? "md" : "lg"}
        block
        onClick={cta.enabled ? onClick : undefined}
        aria-disabled={cta.enabled ? undefined : true}
        className={cn(
          "h-auto text-center leading-tight whitespace-normal",
          compact ? "min-h-12 px-4 py-2.5" : "min-h-14 py-3",
        )}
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
        <div className="flex flex-col rounded-2xl bg-background px-4 py-2">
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
            className="font-bold text-primary underline decoration-2 underline-offset-4 hover:text-primary-hover"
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
          <Button variant="secondary" onClick={() => onOpenChange(false)}>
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
