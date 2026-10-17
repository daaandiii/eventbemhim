import {
  ArrowLeftIcon,
  ArrowSquareOutIcon,
  BankIcon,
  CalendarBlankIcon,
  ClockCountdownIcon,
  DotsThreeCircleIcon,
  FlagIcon,
  type Icon,
  MagnifyingGlassIcon,
  QrCodeIcon,
  ReceiptIcon,
  StorefrontIcon,
  WalletIcon,
} from "@phosphor-icons/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { QRCodeSVG } from "qrcode.react";
import { useEffect, useRef, useState } from "react";
import { Link, useParams } from "react-router";
import { ApiError, api, errorMessage, idempotencyKey, unwrap } from "@/api/client";
import { qk, useChannels, useRegistration } from "@/api/queries";
import type { Payment, PaymentChannel, Registration } from "@/api/types";
import { CopyButton } from "@/components/CopyButton";
import { JourneyStatusCard } from "@/components/JourneyStepper";
import { Perforation } from "@/components/Perforation";
import { SandboxBanner } from "@/components/SandboxBanner";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { StatusBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Checkbox, Field, Input } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { TERMS_VERSION } from "@/config";
import { type CopyKey, t } from "@/copy/id";
import {
  type ChannelGroupKey,
  channelFee,
  channelGroup,
  groupChannels,
  methodGroup,
} from "@/features/checkout/channels";
import {
  instructionView,
  paymentDisplay,
  rememberPaymentExtras,
} from "@/features/checkout/paymentExtras";
import { NewTabLink, RefundCards } from "@/features/checkout/RefundCards";
import {
  type CheckoutErrorView,
  checkoutErrorView,
  isUnderReview,
  phoneError,
  receiptAvailable,
  receiptHref,
  registrationUnderReview,
} from "@/features/checkout/rules";
import { journeyView } from "@/features/journey/journey";
import { formatClock, formatDateTime, formatRupiah, groupVa, minutesUntil } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { AppPage } from "@/pages/app/AppPage";
import { JourneyCard } from "@/pages/app/JourneyCard";
import { ctaHref } from "@/pages/app/Ringkasan";

const ACTIVE_PAYMENT = new Set<Payment["status"]>(["CREATING", "UNPAID"]);

function activePayment(reg: Registration): Payment | null {
  const p = reg.payment;
  if (!p || !ACTIVE_PAYMENT.has(p.status) || p.superseded_at) return null;
  if (p.expires_at && new Date(p.expires_at).getTime() <= Date.now()) return null;
  return p;
}

/** Tautan kembali di pita teal (ink-muted 5,30:1, cincin fokus putih dari surface-inverse). */
function BackLink() {
  return (
    <Link
      to="/app"
      className="-ml-2 inline-flex min-h-11 w-fit items-center gap-2 rounded-full px-2 text-sm font-bold text-ink-muted transition-colors hover:bg-white/12 hover:text-primary-foreground"
    >
      <ArrowLeftIcon aria-hidden="true" weight="bold" className="size-4" />
      {t("app.title")}
    </Link>
  );
}

/** Tanggal-jam dan penyelenggara di bawah judul event (teks, bukan hanya ikon). */
function EventMeta({ reg }: { reg: Registration }) {
  return (
    <ul className="flex flex-wrap gap-x-5 gap-y-1.5 text-[15px] leading-6 font-semibold text-ink-muted">
      <li className="flex items-center gap-2">
        <CalendarBlankIcon aria-hidden="true" weight="bold" className="size-[18px] shrink-0" />
        {formatDateTime(reg.event.starts_at)}
      </li>
      {reg.event.org_name ? (
        <li className="flex min-w-0 items-center gap-2">
          <FlagIcon aria-hidden="true" weight="bold" className="size-[18px] shrink-0" />
          <span className="min-w-0 break-words">{reg.event.org_name}</span>
        </li>
      ) : null}
    </ul>
  );
}

/** /app/pendaftaran/:id (return_url Tripay): stepper + kartu status + checkout + aksi. */
export default function Pendaftaran() {
  const { id = "" } = useParams();
  const { data: reg, isPending, isError, error, refetch, dataUpdatedAt } = useRegistration(id);
  usePageTitle(reg ? t("reg.title", { event: reg.event.title }) : t("nav.app.registrations"));
  useJourneyToasts(reg);

  if (isPending) {
    return (
      <AppPage eyebrow={<BackLink />}>
        <LoadingBlock rows={3} />
      </AppPage>
    );
  }
  if (isError || !reg) {
    const notFound = error instanceof ApiError && error.status === 404;
    return (
      <AppPage title={t("nav.app.registrations")} eyebrow={notFound ? undefined : <BackLink />}>
        {notFound ? (
          <EmptyState
            body={t("err.404.body")}
            action={
              <Button asChild variant="outline">
                <Link to="/app">{t("btn.back")}</Link>
              </Button>
            }
          />
        ) : (
          <ErrorState error={error} onRetry={() => void refetch()} />
        )}
      </AppPage>
    );
  }

  const view = journeyView(reg.journey, { registration: reg, eventStartsAt: reg.event.starts_at });
  const payment = activePayment(reg);
  const awaiting = reg.journey.code === "awaiting_payment";
  // Pembayaran sedang ditinjau panitia (BL-58): tanpa ajakan bayar, ganti metode, atau batal.
  // Juga flag tingkat pendaftaran bila attempt lain (bukan reg.payment) yang ditahan.
  const underReview = registrationUnderReview(reg);

  return (
    <AppPage title={reg.event.title} eyebrow={<BackLink />} meta={<EventMeta reg={reg} />}>
      <JourneyCard reg={reg} headingLevel="h2" />
      {/* Saat ditinjau, kartu tinjauan menggantikan kartu status journey (yang masih mengajak
          memilih metode atau membayar) agar peserta tidak membayar dua kali. */}
      {underReview ? (
        <ReviewCard payment={isUnderReview(reg.payment) ? (reg.payment ?? null) : null} />
      ) : (
        <JourneyStatusCard
          view={view}
          updatedAt={dataUpdatedAt}
          action={
            view.cta && !awaiting ? (
              <Button asChild block="mobile">
                <Link to={ctaHref(reg, view.cta.kind)}>{view.cta.label}</Link>
              </Button>
            ) : undefined
          }
        />
      )}
      {awaiting && !underReview ? (
        <>
          <CheckoutSandboxBanner amount={reg.amount_idr} />
          <Checkout reg={reg} payment={payment} />
        </>
      ) : null}
      {receiptAvailable(reg.payment) ? (
        <ReceiptCard paymentId={reg.payment.id} refunded={reg.payment.status === "REFUND"} />
      ) : null}
      <RefundCards reg={reg} />
      {underReview ? null : <CancelRegistration reg={reg} hasActivePayment={Boolean(payment)} />}
    </AppPage>
  );
}

/** Toast saat journey berubah: pembayaran diterima, tiket terbit. */
function useJourneyToasts(reg: Registration | undefined) {
  const last = useRef<string | undefined>(undefined);
  useEffect(() => {
    const code = reg?.journey.code;
    if (!code) return;
    if (last.current === "awaiting_payment" && code === "ticket_pending")
      toast(t("toast.paymentReceived"));
    if (last.current && last.current !== "ticket_issued" && code === "ticket_issued")
      toast(t("toast.ticketReady"));
    last.current = code;
  }, [reg?.journey.code]);
}

/**
 * Banner sandbox checkout (BL-11): payment_mode dari daftar kanal bila sudah ada di cache,
 * selain itu dari GET /payments/mode. Tidak tampil saat memuat atau galat.
 */
function CheckoutSandboxBanner({ amount }: { amount: number }) {
  const { data } = useChannels(amount, false);
  return <SandboxBanner variant="checkout" mode={data?.payment_mode} />;
}

function Checkout({ reg, payment }: { reg: Registration; payment: Payment | null }) {
  const [changing, setChanging] = useState(false);
  // Batas kode bayar tercapai (PAYMENT_ATTEMPTS_EXCEEDED/WINDOW_ENDED): "Ganti metode" disembunyikan.
  const [limitReached, setLimitReached] = useState(false);
  if (payment && !changing) {
    return (
      <PaymentCard
        reg={reg}
        payment={payment}
        canChange={!limitReached}
        onChange={() => setChanging(true)}
      />
    );
  }
  return (
    <ChannelPicker
      reg={reg}
      onCreated={() => setChanging(false)}
      onLimitReached={() => setLimitReached(true)}
      limitReached={limitReached}
      onBack={payment ? () => setChanging(false) : undefined}
    />
  );
}

/** Keadaan "Pembayaran sedang diperiksa panitia" (flag under_review); tanpa ajakan bayar lagi. */
function ReviewCard({ payment }: { payment: Payment | null }) {
  return (
    <section
      aria-labelledby="diperiksa"
      className={cn(cardClass, "flex flex-col gap-4 p-5 md:p-6")}
    >
      <div className="flex flex-col gap-2">
        <h2 id="diperiksa" className={cardTitleClass}>
          {t("checkout.review.title")}
        </h2>
        <StatusBadge tone="warning" icon={MagnifyingGlassIcon} label={t("checkout.review.badge")} />
      </div>
      <p className="text-base leading-6">{t("checkout.review.body")}</p>
      <p className="text-base leading-6 text-muted-foreground">{t("checkout.review.next")}</p>
      {/* Referensi hanya bila reg.payment memang yang ditahan; flag tingkat pendaftaran tidak
          menyebut attempt mana, jadi referensi attempt UNPAID lain tidak ditampilkan. */}
      {payment ? (
        <div className="flex flex-col gap-1.5">
          <p className="text-sm font-bold text-muted-foreground">{t("pay.detail.reference")}</p>
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl bg-muted px-4 py-2.5">
            <span className="min-w-0 font-mono text-sm break-all">{payment.merchant_ref}</span>
            <CopyButton size="sm" value={payment.merchant_ref} />
          </div>
        </div>
      ) : null}
    </section>
  );
}

/** Tautan kuitansi untuk pembayaran yang pernah lunas (PAID/REFUND). */
function ReceiptCard({ paymentId, refunded }: { paymentId: string; refunded: boolean }) {
  return (
    <section
      aria-labelledby="bukti-bayar"
      className={cn(
        cardClass,
        "flex flex-col gap-3 p-5 sm:flex-row sm:items-center sm:justify-between md:p-6",
      )}
    >
      <div className="flex flex-col gap-1">
        <h2 id="bukti-bayar" className="font-display text-lg leading-7 font-bold md:text-xl">
          {t("checkout.receipt.heading")}
        </h2>
        <p className="text-sm text-muted-foreground">
          {t(refunded ? "checkout.receipt.bodyRefund" : "checkout.receipt.body")}
        </p>
      </div>
      <Button asChild variant="secondary" block="mobile">
        <Link to={receiptHref(paymentId)}>
          <ReceiptIcon aria-hidden="true" weight="bold" />
          {t("checkout.receipt.link")}
        </Link>
      </Button>
    </section>
  );
}

/** Alert galat checkout dengan langkah lanjut; diumumkan pembaca layar (role alert). */
function CheckoutError({ view, onBack }: { view: CheckoutErrorView; onBack?: () => void }) {
  return (
    <div role="alert" className="flex flex-col gap-3">
      <Alert tone={view.underReview ? "warning" : "danger"} title={view.message}>
        {view.next ? <p>{view.next}</p> : null}
      </Alert>
      {view.reload || (view.limitReached && onBack) ? (
        <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap">
          {view.reload ? (
            <Button variant="secondary" block="mobile" onClick={() => window.location.reload()}>
              {t("checkout.reload")}
            </Button>
          ) : null}
          {view.limitReached && onBack ? (
            <Button variant="secondary" block="mobile" onClick={onBack}>
              {t("checkout.backToActive")}
            </Button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

/** Ikon grup kanal (dekoratif; nama grup tetap tertulis di legend). */
const GROUP_ICON: Record<ChannelGroupKey, Icon> = {
  qris: QrCodeIcon,
  va: BankIcon,
  ewallet: WalletIcon,
  retail: StorefrontIcon,
  other: DotsThreeCircleIcon,
};

/** Nama grup di legend, urutan grup dari CHANNEL_GROUP_ORDER (Gerai ritel lalu Lainnya terakhir). */
const GROUP_LABEL: Record<ChannelGroupKey, CopyKey> = {
  qris: "pay.group.qris",
  va: "pay.group.va",
  ewallet: "pay.group.ewallet",
  retail: "pay.group.retail",
  other: "pay.group.other",
};

const cardClass =
  "surface-default rounded-3xl bg-card text-card-foreground shadow-card overflow-hidden";
const cardTitleClass =
  "font-display text-xl leading-7 font-extrabold tracking-[-0.015em] md:text-2xl md:leading-8";

function ChannelPicker({
  reg,
  onCreated,
  onLimitReached,
  limitReached,
  onBack,
}: {
  reg: Registration;
  onCreated: () => void;
  onLimitReached: () => void;
  /** Batas kode bayar tercapai: tanpa kode aktif, "Lanjutkan" disembunyikan (langkah lanjut = batal). */
  limitReached: boolean;
  /** Ada kode bayar aktif yang bisa dibuka lagi (dipakai saat batas kode bayar tercapai). */
  onBack?: () => void;
}) {
  const queryClient = useQueryClient();
  const { data, isPending, isError, error, refetch } = useChannels(reg.amount_idr);
  const [selected, setSelected] = useState<PaymentChannel | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [phone, setPhone] = useState("");
  const [phoneErr, setPhoneErr] = useState<string | undefined>();
  const [agreed, setAgreed] = useState(false);
  const [termsErr, setTermsErr] = useState<string | undefined>();
  const [failure, setFailure] = useState<CheckoutErrorView | null>(null);
  const phoneRef = useRef<HTMLInputElement>(null);
  const termsRef = useRef<HTMLInputElement>(null);
  const key = useRef<string>(idempotencyKey());
  // Isian HP hanya dari flag kontrak requires_phone (BL-02), bukan tebakan grup e-wallet.
  const needsPhone = selected?.requires_phone === true;

  const mutation = useMutation({
    mutationFn: (channel: PaymentChannel) =>
      unwrap(
        api.POST("/api/v1/registrations/{registrationId}/payments", {
          params: { path: { registrationId: reg.id }, header: { "Idempotency-Key": key.current } },
          body: {
            method: channel.code,
            terms_version: TERMS_VERSION,
            customer_phone: channel.requires_phone === true ? phone.trim() : undefined,
          },
        }),
      ),
    onMutate: () => setFailure(null),
    onSuccess: async (payment) => {
      setConfirmOpen(false);
      key.current = idempotencyKey();
      // Instruksi Tripay dan nama kanal hanya ada di respons POST; simpan untuk tampilan detail.
      rememberPaymentExtras(payment.id, {
        instructions: payment.instructions,
        method_name: payment.method_name ?? selected?.name,
      });
      await queryClient.invalidateQueries({ queryKey: qk.registration(reg.id) });
      onCreated();
      const redirect =
        payment.pay_url ?? (selected?.type === "redirect" ? payment.checkout_url : null);
      if (redirect) window.location.assign(redirect);
    },
    onError: (err) => {
      // BL-63: kunci idempotensi baru setelah SETIAP galat agar percobaan ulang tidak 409.
      key.current = idempotencyKey();
      setConfirmOpen(false);
      const view = checkoutErrorView(err);
      if (view.field === "phone") {
        setPhoneErr(view.message);
        requestAnimationFrame(() => phoneRef.current?.focus());
        return;
      }
      setFailure(view);
      if (view.limitReached) onLimitReached();
      if (view.underReview)
        void queryClient.invalidateQueries({ queryKey: qk.registration(reg.id) });
    },
  });

  if (isPending) return <LoadingBlock rows={2} />;
  if (isError) return <ErrorState error={error} onRetry={() => void refetch()} />;
  const groups = groupChannels(data?.items ?? [], reg.amount_idr);
  if (groups.length === 0) return <Alert tone="warning" title={t("pay.channelsEmpty")} />;

  // Biaya dari fee_customer_idr server (sudah dijepit fee minimum/maksimum kanal).
  const fee = selected ? channelFee(selected, reg.amount_idr) : 0;
  const total = reg.amount_idr + fee;
  const selectedGroup = selected ? channelGroup(selected) : null;
  const expiryJam = selected
    ? formatClock(Date.now() + (selected.expiry_minutes ?? 120) * 60_000)
    : "";

  const proceed = () => {
    if (!selected) return;
    let firstInvalid: HTMLInputElement | null = null;
    const phoneKey = needsPhone ? phoneError(phone) : null;
    setPhoneErr(phoneKey ? t(phoneKey) : undefined);
    if (phoneKey) firstInvalid = phoneRef.current;
    if (!agreed) {
      setTermsErr(t("checkout.terms.required"));
      firstInvalid = firstInvalid ?? termsRef.current;
    }
    if (firstInvalid) {
      firstInvalid.focus();
      return;
    }
    setConfirmOpen(true);
  };

  return (
    <section
      aria-labelledby="pilih-metode"
      className={cn(cardClass, "flex flex-col gap-5 p-5 md:p-6")}
    >
      <h2 id="pilih-metode" className={cardTitleClass}>
        {t("pay.choose.title")}
      </h2>
      {groups.map((group) => {
        const GroupIcon = GROUP_ICON[group.key];
        return (
          <fieldset key={group.key} className="flex min-w-0 flex-col gap-2">
            <legend className="mb-2 flex items-center gap-2 text-sm leading-5 font-bold text-meta">
              <GroupIcon aria-hidden="true" weight="bold" className="size-[18px] text-primary" />
              {t(GROUP_LABEL[group.key])}
            </legend>
            {group.items.map((channel) => {
              const checked = selected?.code === channel.code;
              return (
                <label
                  key={channel.code}
                  className={cn(
                    "flex min-h-14 cursor-pointer items-center gap-3 rounded-2xl border-2 px-4 py-2.5 transition-colors duration-150",
                    // Cincin fokus pindah dari radio 20px ke seluruh pilihan agar mudah terlihat.
                    "has-[input:focus-visible]:outline-2 has-[input:focus-visible]:outline-offset-2 has-[input:focus-visible]:outline-ring",
                    checked
                      ? "border-primary bg-accent"
                      : "border-border bg-card hover:border-input",
                  )}
                >
                  <input
                    type="radio"
                    name="metode"
                    value={channel.code}
                    checked={checked}
                    onChange={() => {
                      setSelected(channel);
                      setPhoneErr(undefined);
                      setFailure(null);
                    }}
                    className="size-5 shrink-0 accent-primary focus-visible:outline-hidden"
                  />
                  {channel.icon_url ? (
                    <img
                      src={channel.icon_url}
                      alt=""
                      className="h-6 w-12 shrink-0 object-contain"
                      loading="lazy"
                    />
                  ) : null}
                  <span className="min-w-0 flex-1 font-bold break-words">{channel.name}</span>
                  <span className="shrink-0 text-sm text-muted-foreground tabular-nums">
                    +{formatRupiah(channelFee(channel, reg.amount_idr), { zeroAsFree: false })}
                  </span>
                </label>
              );
            })}
          </fieldset>
        );
      })}
      {selected ? (
        <dl className="flex flex-col gap-2 border-t border-border pt-5 text-base">
          <div className="flex items-baseline justify-between gap-4">
            <dt className="text-meta">{t("pay.ticketPrice")}</dt>
            <dd className="font-semibold tabular-nums">
              {formatRupiah(reg.amount_idr, { zeroAsFree: false })}
            </dd>
          </div>
          <div className="flex items-baseline justify-between gap-4">
            <dt className="text-meta">{t("pay.fee")}</dt>
            <dd className="font-semibold tabular-nums">
              {formatRupiah(fee, { zeroAsFree: false })}
            </dd>
          </div>
          {/* Total bayar = momen kunci: panel ink, angka lime Bricolage (lime hanya di atas ink). */}
          <div className="surface-inverse mt-2 flex flex-wrap items-center justify-between gap-x-4 gap-y-1 rounded-2xl bg-ink px-5 py-4 text-ink-foreground">
            <dt className="text-base font-bold text-ink-muted">{t("pay.total")}</dt>
            <dd className="font-display text-[32px] leading-9 font-extrabold tracking-[-0.02em] text-spark tabular-nums">
              {formatRupiah(total, { zeroAsFree: false })}
            </dd>
          </div>
        </dl>
      ) : null}
      {/* Catatan biaya layanan hanya bila kanal terpilih memang berbiaya (kontrak fee_customer_idr). */}
      {!selected || fee > 0 ? (
        <p className="text-sm text-muted-foreground">{t("pay.feeNote")}</p>
      ) : null}
      {selectedGroup === "retail" ? (
        <p className="text-sm text-muted-foreground">{t("pay.retail.cashierFee")}</p>
      ) : null}
      {needsPhone ? (
        <Field label={t("checkout.phone.label")} help={t("checkout.phone.help")} error={phoneErr}>
          {(props) => (
            <Input
              {...props}
              ref={phoneRef}
              type="tel"
              autoComplete="tel"
              inputMode="tel"
              value={phone}
              onChange={(e) => {
                setPhone(e.target.value);
                if (phoneErr) setPhoneErr(undefined);
              }}
            />
          )}
        </Field>
      ) : null}
      <div className="flex flex-col gap-1 rounded-2xl bg-background px-4 py-2">
        <Checkbox
          ref={termsRef}
          checked={agreed}
          onChange={(e) => {
            setAgreed(e.target.checked);
            if (e.target.checked) setTermsErr(undefined);
          }}
          error={termsErr}
          label={
            <>
              {t("checkout.terms.before")}
              <a
                href="/syarat"
                target="_blank"
                rel="noopener noreferrer"
                className="font-bold text-primary underline decoration-2 underline-offset-4 hover:text-primary-hover"
              >
                {t("checkout.terms.link")} <span className="sr-only">{t("checkout.newTab")}</span>
              </a>
              {t("checkout.terms.after")}
            </>
          }
        />
        <p className="pb-1 text-sm text-muted-foreground">
          {t("checkout.terms.policy")}{" "}
          <NewTabLink to="/kebijakan-refund">{t("checkout.terms.policyLink")}</NewTabLink>
        </p>
      </div>
      {failure ? <CheckoutError view={failure} onBack={onBack} /> : null}
      {/* Setelah batas tercapai tanpa kode aktif, setiap percobaan akan 409 lagi: tombol
          disembunyikan, alert tetap tampil, dan tombol batal di bawah jadi langkah lanjut. */}
      {limitReached && !onBack ? null : (
        <Button size="lg" block="mobile" disabled={!selected} onClick={proceed}>
          {t("pay.continue")}
        </Button>
      )}
      {selected ? (
        <ConfirmDialog
          open={confirmOpen}
          onOpenChange={setConfirmOpen}
          title={t("pay.confirm.title")}
          description={t("pay.confirm.body", {
            total: formatRupiah(total, { zeroAsFree: false }),
            metode: selected.name,
            jam: expiryJam,
          })}
          confirmLabel={t("pay.confirm.ok")}
          cancelLabel={t("pay.confirm.change")}
          loading={mutation.isPending}
          onConfirm={() => mutation.mutate(selected)}
        >
          <SandboxBanner variant="checkout" mode={data?.payment_mode} />
        </ConfirmDialog>
      ) : null}
    </section>
  );
}

function useThrottle(seconds: number): [number, () => void] {
  const [left, setLeft] = useState(0);
  useEffect(() => {
    if (left <= 0) return;
    const handle = setTimeout(() => setLeft((s) => s - 1), 1000);
    return () => clearTimeout(handle);
  }, [left]);
  return [left, () => setLeft(seconds)];
}

/** Sudut bidik teal di luar zona tenang QRIS (dekoratif), sama dengan kartu tiket. */
function QrCorners() {
  const base = "pointer-events-none absolute size-7 border-primary";
  return (
    <>
      <span
        aria-hidden="true"
        className={cn(base, "top-0 left-0 rounded-tl-xl border-t-[3px] border-l-[3px]")}
      />
      <span
        aria-hidden="true"
        className={cn(base, "top-0 right-0 rounded-tr-xl border-t-[3px] border-r-[3px]")}
      />
      <span
        aria-hidden="true"
        className={cn(base, "bottom-0 left-0 rounded-bl-xl border-b-[3px] border-l-[3px]")}
      />
      <span
        aria-hidden="true"
        className={cn(base, "right-0 bottom-0 rounded-br-xl border-r-[3px] border-b-[3px]")}
      />
    </>
  );
}

function PaymentCard({
  reg,
  payment,
  canChange,
  onChange,
}: {
  reg: Registration;
  payment: Payment;
  /** false setelah batas kode bayar tercapai (BL-64): tombol "Ganti metode" disembunyikan. */
  canChange: boolean;
  onChange: () => void;
}) {
  const queryClient = useQueryClient();
  const [left, startThrottle] = useThrottle(30);
  const [changeOpen, setChangeOpen] = useState(false);
  const [, force] = useState(0);
  useEffect(() => {
    const handle = setInterval(() => force((n) => n + 1), 60_000);
    return () => clearInterval(handle);
  }, []);

  const check = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/api/v1/payments/{paymentId}/check", {
          params: { path: { paymentId: payment.id } },
        }),
      ),
    onSuccess: (checked) => {
      rememberPaymentExtras(payment.id, {
        instructions: checked.instructions,
        method_name: checked.method_name,
      });
    },
    onSettled: () => {
      startThrottle();
      void queryClient.invalidateQueries({ queryKey: qk.registration(reg.id) });
    },
  });

  // Hanya membaca cache pemilih kanal (tanpa request); tanpa cache grup diturunkan dari kode metode.
  const { data: channelList } = useChannels(reg.amount_idr, false);
  // VA memakai "Nomor Virtual Account"; gerai ritel dan kanal lain memakai "Kode pembayaran".
  const isVa = methodGroup(payment.method, channelList?.items) === "va";
  const display = paymentDisplay(payment);
  const instructions = instructionView(display.instructions, payment.pay_code);
  const jam = payment.expires_at ? formatClock(payment.expires_at) : "";
  const tripayUrl = payment.checkout_url ?? payment.pay_url;
  // BL-65: saat attempt masih CREATING biaya layanan belum diketahui, total_idr baru harga tiket.
  const totalPending = payment.total_pending === true;
  const fee = typeof payment.fee_customer_idr === "number" ? payment.fee_customer_idr : 0;
  const qrisAlt = t("pay.detail.qrisAlt", {
    total: formatRupiah(payment.total_idr, { zeroAsFree: false }),
  });

  return (
    <section aria-labelledby="bayar" className={cardClass}>
      <div className="flex flex-col gap-4 p-5 md:p-6">
        <h2 id="bayar" className={cardTitleClass}>
          {t("pay.detail.title")}
        </h2>
        {/* Total bayar = momen kunci: panel ink, angka lime Bricolage (lime hanya di atas ink). */}
        <div className="surface-inverse flex flex-col gap-1 rounded-2xl bg-ink px-5 py-4 text-ink-foreground">
          <p className="text-sm font-bold text-ink-muted">{t("pay.total")}</p>
          {totalPending ? (
            <p
              className="font-display text-2xl leading-9 font-extrabold text-spark"
              aria-live="polite"
            >
              {t("checkout.totalPending")}
            </p>
          ) : (
            <p className="font-display text-[32px] leading-9 font-extrabold tracking-[-0.02em] text-spark tabular-nums md:text-4xl md:leading-10">
              {formatRupiah(payment.total_idr, { zeroAsFree: false })}
            </p>
          )}
          <p className="text-base font-semibold">{display.methodName}</p>
        </div>
        {totalPending ? (
          <p className="text-sm text-muted-foreground">{t("checkout.totalPendingHelp")}</p>
        ) : fee > 0 ? (
          <dl className="flex flex-col gap-1 text-sm">
            <div className="flex items-baseline justify-between gap-4">
              <dt className="text-meta">{t("pay.ticketPrice")}</dt>
              <dd className="font-semibold tabular-nums">
                {formatRupiah(payment.amount_idr, { zeroAsFree: false })}
              </dd>
            </div>
            <div className="flex items-baseline justify-between gap-4">
              <dt className="text-meta">{t("pay.fee")}</dt>
              <dd className="font-semibold tabular-nums">
                {formatRupiah(fee, { zeroAsFree: false })}
              </dd>
            </div>
          </dl>
        ) : null}
        {payment.expires_at ? (
          <p className="flex items-start gap-2.5 rounded-2xl bg-warning-subtle px-4 py-3 text-base text-warning">
            <ClockCountdownIcon
              aria-hidden="true"
              weight="bold"
              className="mt-0.5 size-5 shrink-0"
            />
            <span>
              <span className="font-bold">{t("pay.detail.validUntil", { jam })}</span>
              {", "}
              {t("pay.detail.remaining", { n: minutesUntil(payment.expires_at) })}
            </span>
          </p>
        ) : null}
      </div>
      <Perforation />
      <div className="flex flex-col gap-5 px-5 pt-3 pb-5 md:px-6 md:pb-6">
        {payment.qr_string ? (
          <div className="flex justify-center">
            <div
              role="img"
              aria-label={qrisAlt}
              className="relative w-fit rounded-md bg-qr-light p-3"
            >
              <QrCorners />
              <QRCodeSVG
                value={payment.qr_string}
                level="M"
                marginSize={4}
                size={256}
                className="relative block h-auto w-[min(256px,68vw)] min-w-[220px]"
                aria-hidden="true"
              />
            </div>
          </div>
        ) : payment.qr_url ? (
          <img
            src={payment.qr_url}
            alt={qrisAlt}
            className="mx-auto w-60 rounded-md bg-qr-light p-2"
          />
        ) : null}
        {payment.pay_code ? (
          <div className="flex flex-col gap-2">
            <p className="text-sm font-bold text-muted-foreground">
              {isVa ? t("pay.detail.vaNumber") : t("pay.detail.payCode")}
            </p>
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl bg-muted px-4 py-3">
              {/* Nomor VA dan kode bayar gerai: mono per 4 karakter. 19px di HP agar 16 karakter
                  tetap satu baris mulai 360px; 22px di layar lebih lebar. */}
              <p className="font-mono text-[19px] leading-8 font-bold tracking-[0.06em] select-all min-[400px]:text-[22px] min-[400px]:tracking-[0.12em]">
                {groupVa(payment.pay_code)}
              </p>
              <CopyButton
                size="sm"
                value={payment.pay_code}
                label={isVa ? t("btn.copyNumber") : t("btn.copyCode")}
              />
            </div>
          </div>
        ) : null}
        {instructions.length ? (
          <div className="flex flex-col gap-3">
            <h3 className="font-display text-lg leading-7 font-bold md:text-xl">
              {t("pay.detail.howTo")}
            </h3>
            {instructions.map((ins) => (
              <div key={ins.key} className="rounded-2xl border border-border p-4">
                <p className="font-bold">{ins.title}</p>
                <ol className="mt-2 list-decimal space-y-1.5 pl-6 text-base marker:font-bold marker:text-primary">
                  {ins.steps.map((step) => (
                    <li key={step.key} className="pl-1">
                      {step.text}
                    </li>
                  ))}
                </ol>
              </div>
            ))}
          </div>
        ) : null}
        <p className="text-sm text-muted-foreground">
          {t("pay.detail.reference")}:{" "}
          <span className="font-mono break-all text-foreground">{payment.merchant_ref}</span>
        </p>
        <p className="text-sm text-muted-foreground" aria-live="polite">
          {check.isPending ? t("pay.detail.checking") : t("pay.detail.auto")}
        </p>
        <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap">
          {tripayUrl ? (
            <Button
              size="lg"
              block="mobile"
              // Label panjang boleh turun baris di HP sempit alih-alih meluber keluar kartu.
              className="h-auto min-h-14 py-3 text-center leading-snug whitespace-normal"
              onClick={() => window.location.assign(tripayUrl)}
            >
              {t("pay.detail.openTripay")}
              <ArrowSquareOutIcon aria-hidden="true" />
            </Button>
          ) : null}
          <Button
            variant="secondary"
            size="lg"
            block="mobile"
            disabled={left > 0}
            loading={check.isPending}
            onClick={() => check.mutate()}
          >
            {left > 0 ? t("pay.detail.checkIn", { detik: left }) : t("pay.detail.checkStatus")}
          </Button>
          {canChange ? (
            <Button variant="ghost" size="lg" block="mobile" onClick={() => setChangeOpen(true)}>
              {t("pay.change.btn")}
            </Button>
          ) : null}
        </div>
      </div>
      <ConfirmDialog
        open={changeOpen}
        onOpenChange={setChangeOpen}
        title={t("pay.change.title")}
        description={t("pay.change.body", { jam })}
        confirmLabel={t("pay.change.ok")}
        onConfirm={() => {
          setChangeOpen(false);
          onChange();
        }}
      />
    </section>
  );
}

function CancelRegistration({
  reg,
  hasActivePayment,
}: {
  reg: Registration;
  hasActivePayment: boolean;
}) {
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const cancellable =
    reg.journey.code === "awaiting_payment" ||
    (reg.journey.code === "ticket_issued" && reg.amount_idr === 0);
  const mutation = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/api/v1/registrations/{registrationId}/cancel", {
          params: { path: { registrationId: reg.id } },
        }),
      ),
    onSuccess: async () => {
      setOpen(false);
      toast(t("toast.regCancelled"));
      await queryClient.invalidateQueries({ queryKey: ["me"] });
    },
  });
  if (!cancellable) return null;
  if (hasActivePayment) {
    return <p className="text-sm text-muted-foreground">{t("reg.cancel.blocked")}</p>;
  }
  return (
    <div className="flex flex-col items-start gap-2">
      {mutation.isError ? (
        <Alert tone="danger" title={errorMessage(mutation.error)} className="w-full" />
      ) : null}
      {/* Aksi berisiko: teks rust bergaris (varian destructive), konfirmasi rust padat. */}
      <Button variant="destructive" onClick={() => setOpen(true)}>
        {t("reg.cancel.btn")}
      </Button>
      <ConfirmDialog
        destructive
        open={open}
        onOpenChange={setOpen}
        title={t("reg.cancel.title")}
        description={t("reg.cancel.body")}
        confirmLabel={t("reg.cancel.ok")}
        cancelLabel={t("reg.cancel.keep")}
        loading={mutation.isPending}
        onConfirm={() => mutation.mutate()}
      />
    </div>
  );
}
