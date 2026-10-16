import "@fontsource/atkinson-hyperlegible-mono/latin-400.css";
import { ArrowSquareOutIcon } from "@phosphor-icons/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { QRCodeSVG } from "qrcode.react";
import { useEffect, useRef, useState } from "react";
import { Link, useParams } from "react-router";
import { ApiError, api, errorMessage, idempotencyKey, unwrap } from "@/api/client";
import { qk, useChannels, useRegistration } from "@/api/queries";
import type { Payment, PaymentChannel, Registration } from "@/api/types";
import { CopyButton } from "@/components/CopyButton";
import { JourneyStatusCard, JourneyStepper } from "@/components/JourneyStepper";
import { PageHeading } from "@/components/PageHeading";
import { SandboxBanner } from "@/components/SandboxBanner";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { channelFee, groupChannels } from "@/features/checkout/channels";
import {
  paymentDisplay,
  plainStep,
  rememberPaymentExtras,
} from "@/features/checkout/paymentExtras";
import { journeyView } from "@/features/journey/journey";
import { formatClock, formatRupiah, groupVa, minutesUntil } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { ctaHref } from "@/pages/app/Ringkasan";

const ACTIVE_PAYMENT = new Set<Payment["status"]>(["CREATING", "UNPAID"]);

function activePayment(reg: Registration): Payment | null {
  const p = reg.payment;
  if (!p || !ACTIVE_PAYMENT.has(p.status) || p.superseded_at) return null;
  if (p.expires_at && new Date(p.expires_at).getTime() <= Date.now()) return null;
  return p;
}

/** /app/pendaftaran/:id (return_url Tripay): stepper + kartu status + checkout + aksi. */
export default function Pendaftaran() {
  const { id = "" } = useParams();
  const { data: reg, isPending, isError, error, refetch, dataUpdatedAt } = useRegistration(id);
  usePageTitle(reg ? t("reg.title", { event: reg.event.title }) : t("nav.app.registrations"));
  useJourneyToasts(reg);

  if (isPending) return <LoadingBlock rows={3} />;
  if (isError || !reg) {
    const notFound = error instanceof ApiError && error.status === 404;
    return (
      <div className="flex flex-col gap-6">
        <PageHeading>{t("nav.app.registrations")}</PageHeading>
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
      </div>
    );
  }

  const view = journeyView(reg.journey, { registration: reg, eventStartsAt: reg.event.starts_at });
  const payment = activePayment(reg);
  const awaiting = reg.journey.code === "awaiting_payment";

  return (
    <div className="flex flex-col gap-6">
      <PageHeading>{reg.event.title}</PageHeading>
      {awaiting ? <SandboxBanner variant="checkout" /> : null}
      <JourneyStepper journey={reg.journey} isFree={reg.amount_idr === 0} />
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
      {awaiting ? <Checkout reg={reg} payment={payment} /> : null}
      <CancelRegistration reg={reg} hasActivePayment={Boolean(payment)} />
    </div>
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

function Checkout({ reg, payment }: { reg: Registration; payment: Payment | null }) {
  const [changing, setChanging] = useState(false);
  if (payment && !changing) {
    return <PaymentCard reg={reg} payment={payment} onChange={() => setChanging(true)} />;
  }
  return <ChannelPicker reg={reg} onCreated={() => setChanging(false)} />;
}

function ChannelPicker({ reg, onCreated }: { reg: Registration; onCreated: () => void }) {
  const queryClient = useQueryClient();
  const { data, isPending, isError, error, refetch } = useChannels(reg.amount_idr);
  const [selected, setSelected] = useState<PaymentChannel | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [phone, setPhone] = useState("");
  const key = useRef<string>(idempotencyKey());

  const mutation = useMutation({
    mutationFn: (channel: PaymentChannel) =>
      unwrap(
        api.POST("/api/v1/registrations/{registrationId}/payments", {
          params: { path: { registrationId: reg.id }, header: { "Idempotency-Key": key.current } },
          body: { method: channel.code, customer_phone: phone.trim() || undefined },
        }),
      ),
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
  });

  if (isPending) return <LoadingBlock rows={2} />;
  if (isError) return <ErrorState error={error} onRetry={() => void refetch()} />;
  const groups = groupChannels(data?.items ?? [], reg.amount_idr);
  if (groups.length === 0) return <Alert tone="warning" title={t("pay.channelsEmpty")} />;

  const fee = selected ? channelFee(selected, reg.amount_idr) : 0;
  const total = reg.amount_idr + fee;
  const expiryJam = selected
    ? formatClock(Date.now() + (selected.expiry_minutes ?? 120) * 60_000)
    : "";
  const groupLabel = {
    qris: t("pay.group.qris"),
    va: t("pay.group.va"),
    ewallet: t("pay.group.ewallet"),
  };

  return (
    <section
      aria-labelledby="pilih-metode"
      className="flex flex-col gap-4 rounded-lg border border-border bg-card p-4 md:p-6"
    >
      <h2 id="pilih-metode" className="font-display text-2xl font-bold">
        {t("pay.choose.title")}
      </h2>
      {groups.map((group) => (
        <fieldset key={group.key} className="flex flex-col gap-2">
          <legend className="mb-2 text-sm font-bold text-muted-foreground">
            {groupLabel[group.key]}
          </legend>
          {group.items.map((channel) => {
            const checked = selected?.code === channel.code;
            return (
              <label
                key={channel.code}
                className={cn(
                  "flex min-h-14 cursor-pointer items-center gap-3 rounded-md border px-4 py-3",
                  checked
                    ? "border-2 border-primary bg-accent"
                    : "border-input bg-card hover:bg-muted",
                )}
              >
                <input
                  type="radio"
                  name="metode"
                  value={channel.code}
                  checked={checked}
                  onChange={() => setSelected(channel)}
                  className="size-5 accent-primary"
                />
                {channel.icon_url ? (
                  <img
                    src={channel.icon_url}
                    alt=""
                    className="h-6 w-12 object-contain"
                    loading="lazy"
                  />
                ) : null}
                <span className="flex-1 font-bold">{channel.name}</span>
                <span className="text-sm text-muted-foreground tabular-nums">
                  +{formatRupiah(channelFee(channel, reg.amount_idr), { zeroAsFree: false })}
                </span>
              </label>
            );
          })}
        </fieldset>
      ))}
      {selected ? (
        <dl className="grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 border-t border-border pt-4 text-base">
          <dt>{t("pay.ticketPrice")}</dt>
          <dd className="text-right tabular-nums">
            {formatRupiah(reg.amount_idr, { zeroAsFree: false })}
          </dd>
          <dt>{t("pay.fee")}</dt>
          <dd className="text-right tabular-nums">{formatRupiah(fee, { zeroAsFree: false })}</dd>
          <dt className="font-bold">{t("pay.total")}</dt>
          <dd className="text-right font-display text-[28px] leading-9 font-extrabold tabular-nums">
            {formatRupiah(total, { zeroAsFree: false })}
          </dd>
        </dl>
      ) : null}
      <p className="text-sm text-muted-foreground">{t("pay.feeNote")}</p>
      {selected?.group.toLowerCase().includes("wallet") ? (
        <Field label={t("pay.phone")} optional help={t("consent.phoneHelp")}>
          {(props) => (
            <Input
              {...props}
              type="tel"
              autoComplete="tel"
              inputMode="tel"
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
            />
          )}
        </Field>
      ) : null}
      {mutation.isError ? (
        <Alert
          tone="danger"
          title={
            mutation.error instanceof ApiError && mutation.error.status >= 500
              ? t("err.payment.down")
              : mutation.error instanceof ApiError &&
                  mutation.error.code === "PAYMENT_CREATE_FAILED"
                ? t("err.payment.createFailed")
                : errorMessage(mutation.error)
          }
        />
      ) : null}
      <Button size="lg" block="mobile" disabled={!selected} onClick={() => setConfirmOpen(true)}>
        {t("pay.continue")}
      </Button>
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
          <SandboxBanner variant="checkout" />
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

function PaymentCard({
  reg,
  payment,
  onChange,
}: {
  reg: Registration;
  payment: Payment;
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

  const display = paymentDisplay(payment);
  const jam = payment.expires_at ? formatClock(payment.expires_at) : "";
  const tripayUrl = payment.checkout_url ?? payment.pay_url;

  return (
    <section
      aria-labelledby="bayar"
      className="flex flex-col gap-4 rounded-lg border border-border bg-card p-4 md:p-6"
    >
      <h2 id="bayar" className="font-display text-2xl font-bold">
        {t("pay.detail.title")}
      </h2>
      <div>
        <p className="text-sm font-bold text-muted-foreground">{t("pay.total")}</p>
        <p className="font-display text-[32px] leading-9 font-extrabold tabular-nums md:text-4xl md:leading-10">
          {formatRupiah(payment.total_idr, { zeroAsFree: false })}
        </p>
        <p className="text-base">{display.methodName}</p>
      </div>
      {payment.qr_string ? (
        <div
          role="img"
          aria-label={t("pay.detail.qrisAlt", {
            total: formatRupiah(payment.total_idr, { zeroAsFree: false }),
          })}
          className="w-fit rounded-md bg-qr-light p-2"
        >
          <QRCodeSVG
            value={payment.qr_string}
            level="M"
            marginSize={4}
            size={256}
            aria-hidden="true"
          />
        </div>
      ) : payment.qr_url ? (
        <img
          src={payment.qr_url}
          alt={t("pay.detail.qrisAlt", {
            total: formatRupiah(payment.total_idr, { zeroAsFree: false }),
          })}
          className="w-60 rounded-md bg-qr-light p-2"
        />
      ) : null}
      {payment.pay_code ? (
        <div className="flex flex-col gap-2">
          <p className="text-sm font-bold text-muted-foreground">{t("pay.detail.vaNumber")}</p>
          <p className="font-code text-[22px] leading-7 tracking-[0.12em] select-all">
            {groupVa(payment.pay_code)}
          </p>
          <CopyButton className="w-fit" value={payment.pay_code} label={t("btn.copyNumber")} />
        </div>
      ) : null}
      {payment.expires_at ? (
        <p className="text-base">
          <span className="font-bold">{t("pay.detail.validUntil", { jam })}</span>
          <span className="text-muted-foreground">
            {", "}
            {t("pay.detail.remaining", { n: minutesUntil(payment.expires_at) })}
          </span>
        </p>
      ) : null}
      {display.instructions.length ? (
        <div className="flex flex-col gap-3">
          <h3 className="font-display text-xl font-bold">{t("pay.detail.howTo")}</h3>
          {display.instructions.map((ins) => (
            <div key={ins.title}>
              <p className="font-bold">{plainStep(ins.title)}</p>
              <ol className="mt-1 list-decimal pl-6 text-base">
                {ins.steps.map((step) => (
                  <li key={step}>{plainStep(step)}</li>
                ))}
              </ol>
            </div>
          ))}
        </div>
      ) : null}
      <p className="text-sm text-muted-foreground">
        {t("pay.detail.reference")}: <span className="font-code">{payment.merchant_ref}</span>
      </p>
      <p className="text-sm text-muted-foreground" aria-live="polite">
        {check.isPending ? t("pay.detail.checking") : t("pay.detail.auto")}
      </p>
      <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap">
        {tripayUrl ? (
          <Button size="lg" block="mobile" onClick={() => window.location.assign(tripayUrl)}>
            {t("pay.detail.openTripay")}
            <ArrowSquareOutIcon aria-hidden="true" />
          </Button>
        ) : null}
        <Button
          variant="outline"
          size="lg"
          block="mobile"
          disabled={left > 0}
          loading={check.isPending}
          onClick={() => check.mutate()}
        >
          {left > 0 ? t("pay.detail.checkIn", { detik: left }) : t("pay.detail.checkStatus")}
        </Button>
        <Button variant="ghost" size="lg" block="mobile" onClick={() => setChangeOpen(true)}>
          {t("pay.change.btn")}
        </Button>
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
    <div className="flex flex-col gap-2">
      {mutation.isError ? <Alert tone="danger" title={errorMessage(mutation.error)} /> : null}
      <Button variant="outline" block="mobile" onClick={() => setOpen(true)} className="w-fit">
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
