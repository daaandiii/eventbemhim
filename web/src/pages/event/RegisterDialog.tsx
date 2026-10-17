import { ShieldCheckIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { api, errorMessage, unwrap } from "@/api/client";
import type { EventDetail } from "@/api/types";
import { useAuth } from "@/auth/store";
import { Button, buttonVariants } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Checkbox, Field, Input } from "@/components/ui/input";
import { config } from "@/config";
import { t } from "@/copy/id";
import { formatDateLong } from "@/lib/idfmt";

type RegisterErrors = Partial<Record<"consent" | "age" | "npm" | "form", string>>;

type Props = {
  event: EventDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

/**
 * Dialog daftar event (dimuat lazy saat dibuka). Bila akun belum menyetujui Pemberitahuan Privasi
 * versi berlaku atau belum menyatakan usia (Me.privacy_consent_required /
 * adult_confirmation_required), dialog hanya berisi CTA ke /app/persetujuan dengan return_to ke
 * halaman event ini. Selain itu form persetujuan PDP (PLAN §8.4, MICROCOPY §14), checkbox tidak
 * tercentang.
 */
export default function RegisterDialog(props: Props) {
  const { user } = useAuth();
  if (user?.privacy_consent_required || user?.adult_confirmation_required) {
    return <ConsentGate {...props} adult={Boolean(user.adult_confirmation_required)} />;
  }
  return <RegisterForm {...props} />;
}

function ConsentGate({ event, open, onOpenChange, adult }: Props & { adult: boolean }) {
  const returnTo = `/events/${event.slug}`;
  return (
    <Dialog open={open} onOpenChange={onOpenChange} title={t("pub.consent.title")} size="form">
      <div className="flex flex-col gap-5">
        <p className="flex items-start gap-3 text-base text-muted-foreground">
          <ShieldCheckIcon
            aria-hidden="true"
            weight="bold"
            className="mt-0.5 size-5 shrink-0 text-primary"
          />
          {adult ? t("pub.consent.bodyAdult") : t("pub.consent.body")}
        </p>
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button variant="secondary" onClick={() => onOpenChange(false)}>
            {t("btn.cancel")}
          </Button>
          <Link
            to={`/app/persetujuan?return_to=${encodeURIComponent(returnTo)}`}
            className={buttonVariants({ variant: "teal" })}
          >
            {t("pub.consent.cta")}
          </Link>
        </div>
      </div>
    </Dialog>
  );
}

function RegisterForm({ event, open, onOpenChange }: Props) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [consent, setConsent] = useState(false);
  const [age, setAge] = useState(false);
  const [promo, setPromo] = useState(false);
  const { user } = useAuth();
  const [npm, setNpm] = useState(user?.npm ?? "");
  const [errors, setErrors] = useState<RegisterErrors>({});
  // Versi pemberitahuan dari server bila ada; konstanta build sebagai cadangan.
  const noticeVersion = user?.active_privacy_notice_version || config.privacyNotice.version;

  const mutation = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/api/v1/events/{eventId}/registrations", {
          params: { path: { eventId: event.id } },
          body: {
            adult_confirmed: age,
            privacy_notice_version: noticeVersion,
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
            label={
              // Tanggal build hanya cocok untuk versi build; versi server yang lebih baru tanpa tanggal.
              noticeVersion === config.privacyNotice.version
                ? t("consent.required", {
                    versi: noticeVersion,
                    tanggal: formatDateLong(`${config.privacyNotice.date}T00:00:00+07:00`),
                  })
                : t("pub.consent.requiredNoDate", { versi: noticeVersion })
            }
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
            <span className="sr-only"> {t("pub.newTab")}</span>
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
