import { LockSimpleIcon } from "@phosphor-icons/react";
import { type FormEvent, type ReactNode, useState } from "react";
import { ApiError } from "@/api/client";
import { Button } from "@/components/ui/button";
import { Checkbox, Field, Input } from "@/components/ui/input";
import { pt } from "@/copy/panel";
import {
  type ContactErrors,
  ContactFields,
  type ContactForm,
  ContactPreview,
  contactBody,
  contactFormFrom,
  validateContact,
} from "@/features/panel/event/contact";
import { eventFieldByCode, problemText } from "@/features/panel/event/errors";
import type { ContactValues, EventInputX, OrgEventX } from "@/features/panel/event/types";
import { SLUG_RE, slugify } from "@/features/panel/format";
import type { OrgEvent, Signatory } from "@/features/panel/types";
import { FormError } from "@/features/panel/ui";
import { datetimeLocalToIso, isoToDatetimeLocal } from "@/lib/idfmt";

/** Harga berbayar terendah yang bisa dibayar kanal mana pun (payment.FallbackMinPriceIDR). */
export const MIN_PAID_PRICE = 1_000;
/** Di bawah harga ini kanal Virtual Account tidak tersedia (events.VAMinPriceIDR). */
export const VA_MIN_PRICE = 10_000;

export type EventFormValues = ContactForm & {
  title: string;
  slug: string;
  summary: string;
  description: string;
  venue: string;
  start: string;
  end: string;
  regOpens: string;
  regCloses: string;
  capacity: string;
  price: string;
  certTitle: string;
  sig1Name: string;
  sig1Title: string;
  sig2Name: string;
  sig2Title: string;
  requiresNpm: boolean;
  allowMinors: boolean;
};

type Errors = Partial<Record<keyof EventFormValues, string>>;

export function initialValues(event?: OrgEvent): EventFormValues {
  const sigs = event?.cert_signatories ?? [];
  const x = event as OrgEventX | undefined;
  return {
    title: event?.title ?? "",
    slug: event?.slug ?? "",
    summary: event?.summary ?? "",
    description: event?.description ?? "",
    venue: event?.venue ?? "",
    start: event ? isoToDatetimeLocal(event.starts_at) : "",
    end: event ? isoToDatetimeLocal(event.ends_at) : "",
    regOpens: event?.registration_opens_at ? isoToDatetimeLocal(event.registration_opens_at) : "",
    regCloses: event?.registration_closes_at
      ? isoToDatetimeLocal(event.registration_closes_at)
      : "",
    capacity: event ? String(event.capacity) : "100",
    price: event ? String(event.price_idr) : "0",
    certTitle: event?.cert_title ?? "",
    sig1Name: sigs[0]?.name ?? "",
    sig1Title: sigs[0]?.title ?? "",
    sig2Name: sigs[1]?.name ?? "",
    sig2Title: sigs[1]?.title ?? "",
    requiresNpm: event?.requires_npm ?? false,
    allowMinors: event?.allow_minors ?? false,
    ...contactFormFrom(x),
  };
}

/** Slug terkunci setelah event pernah terbit (409 SLUG_LOCKED di backend). */
export function slugLocked(event?: OrgEvent): boolean {
  return Boolean(event && event.status !== "draft");
}

/**
 * Validasi ringan di klien (backend tetap sumber kebenaran). Harga di bawah Rp1.000 hanya
 * ditolak bila harganya diubah: backend tidak memvalidasi ulang harga lama yang tidak berubah.
 */
export function validateEvent(v: EventFormValues, originalPrice?: number): Errors {
  const e: Errors = {};
  if (!v.title.trim()) e.title = pt("event.form.required");
  if (!SLUG_RE.test(v.slug)) e.slug = pt("event.form.slugInvalid");
  if (!v.start) e.start = pt("event.form.required");
  if (!v.end) e.end = pt("event.form.required");
  if (v.start && v.end && v.end <= v.start) e.end = pt("event.form.endAfterStart");
  if (v.regOpens && v.regCloses && v.regCloses <= v.regOpens) {
    e.regCloses = pt("event.window.closeAfterOpen");
  } else if (v.regCloses && v.end && v.regCloses > v.end) {
    e.regCloses = pt("event.window.closeBeforeEnd");
  }
  const cap = Number(v.capacity);
  if (!Number.isInteger(cap) || cap < 1 || cap > 100_000)
    e.capacity = pt("event.form.capacityInvalid");
  const price = Number(v.price);
  if (!Number.isInteger(price) || price < 0) e.price = pt("event.form.priceInvalid");
  else if (price > 0 && price < MIN_PAID_PRICE && price !== originalPrice) {
    e.price = pt("event.form.priceMin");
  }
  return { ...e, ...validateContact(v) };
}

export function toInput(v: EventFormValues): EventInputX {
  const sigs: Signatory[] = [];
  if (v.sig1Name.trim()) sigs.push({ name: v.sig1Name.trim(), title: v.sig1Title.trim() });
  if (v.sig2Name.trim()) sigs.push({ name: v.sig2Name.trim(), title: v.sig2Title.trim() });
  return {
    title: v.title.trim(),
    slug: v.slug,
    summary: v.summary.trim() || null,
    description: v.description.trim() || null,
    venue: v.venue.trim() || null,
    starts_at: datetimeLocalToIso(v.start),
    ends_at: datetimeLocalToIso(v.end),
    timezone: "Asia/Jakarta",
    registration_opens_at: v.regOpens ? datetimeLocalToIso(v.regOpens) : null,
    registration_closes_at: v.regCloses ? datetimeLocalToIso(v.regCloses) : null,
    capacity: Number(v.capacity),
    price_idr: Number(v.price),
    cert_title: v.certTitle.trim() || undefined,
    cert_signatories: sigs,
    requires_npm: v.requiresNpm,
    allow_minors: v.allowMinors,
    ...contactBody(v),
  };
}

const fieldsetClass = "flex flex-col gap-3 rounded-2xl bg-background p-4";
const legendClass = "float-left w-full font-display text-base font-bold";

function focusField(key: string) {
  // Setelah render ulang dengan galat: fokus ke field agar pembaca layar membaca galatnya.
  setTimeout(() => document.getElementById(`ev-${key}`)?.focus(), 0);
}

/**
 * Form buat/ubah event (MICROCOPY §16). Waktu datetime-local = WIB, dikirim +07:00. Galat 422/409
 * backend (INVALID_CONTACT_*, INVALID_GROUP_LINK, INVALID_PRICE, SLUG_LOCKED, dst.) tampil di field.
 */
export function EventForm({
  event,
  submitLabel,
  onSubmit,
  onCancel,
  pending,
  orgContact,
  orgContactLoading,
}: {
  event?: OrgEvent;
  submitLabel: string;
  onSubmit: (input: EventInputX) => Promise<unknown>;
  onCancel: () => void;
  pending: boolean;
  /** Kontak org untuk pratinjau kontak terselesaikan (event lalu org). */
  orgContact?: ContactValues | null;
  orgContactLoading?: boolean;
}) {
  const [values, setValues] = useState<EventFormValues>(() => initialValues(event));
  const [errors, setErrors] = useState<Errors>({});
  const [formError, setFormError] = useState<string>("");
  const [slugTouched, setSlugTouched] = useState(Boolean(event));
  const locked = slugLocked(event);
  const set = <K extends keyof EventFormValues>(key: K, value: EventFormValues[K]) =>
    setValues((prev) => ({ ...prev, [key]: value }));

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const errs = validateEvent(values, event?.price_idr);
    setErrors(errs);
    setFormError("");
    const keys = Object.keys(errs);
    if (keys.length > 0) {
      setFormError(pt("event.form.checkFields"));
      return;
    }
    try {
      await onSubmit(toInput(values));
    } catch (err) {
      const code = err instanceof ApiError ? err.code : undefined;
      if (err instanceof ApiError && err.status === 409 && code === "VERSION_CONFLICT") {
        setFormError(pt("event.form.versionConflict"));
        return;
      }
      const field = code ? eventFieldByCode[code] : undefined;
      if (field) {
        setErrors({ [field]: problemText(err) });
        setFormError(pt("event.form.checkFields"));
        focusField(field);
        return;
      }
      setFormError(problemText(err));
    }
  };

  const text = (
    key: keyof EventFormValues,
    label: string,
    opts: {
      help?: ReactNode;
      type?: string;
      optional?: boolean;
      readOnly?: boolean;
      inputMode?: "numeric";
    } = {},
  ) => (
    <Field
      id={`ev-${key}`}
      label={label}
      error={errors[key]}
      help={opts.help}
      optional={opts.optional}
    >
      {(p) => (
        <Input
          {...p}
          type={opts.type ?? "text"}
          inputMode={opts.inputMode}
          readOnly={opts.readOnly}
          value={String(values[key])}
          onChange={(ev) => {
            const val = ev.target.value;
            set(key, val as never);
            if (key === "title" && !slugTouched) set("slug", slugify(val));
            if (key === "slug") setSlugTouched(true);
          }}
        />
      )}
    </Field>
  );

  const priceNum = Number(values.price);
  const priceHelp = (
    <>
      {pt("event.form.priceHelp2")}
      {Number.isInteger(priceNum) && priceNum > 0 && priceNum < VA_MIN_PRICE ? (
        <span className="mt-1 block font-semibold text-warning">{pt("event.form.priceNoVa")}</span>
      ) : null}
    </>
  );

  const contactErrors: ContactErrors = {
    contactName: errors.contactName,
    contactWhatsapp: errors.contactWhatsapp,
    contactEmail: errors.contactEmail,
    groupLink: errors.groupLink,
  };

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-4">
      {formError ? <FormError>{formError}</FormError> : null}
      {text("title", pt("event.form.title"))}
      {text("slug", pt("event.form.slug"), {
        readOnly: locked,
        help: locked ? (
          <span className="inline-flex items-start gap-1.5">
            <LockSimpleIcon aria-hidden="true" weight="bold" className="mt-0.5 size-4 shrink-0" />
            {pt("event.form.slugLocked")}
          </span>
        ) : (
          pt("event.form.slugHelp")
        ),
      })}
      {text("summary", pt("event.form.summary"), { optional: true })}
      <Field
        id="ev-description"
        label={pt("event.form.description")}
        error={errors.description}
        optional
      >
        {(p) => (
          <textarea
            {...p}
            rows={4}
            value={values.description}
            onChange={(ev) => set("description", ev.target.value)}
            className="min-h-28 w-full rounded-md border border-input bg-card px-4 py-3 text-base text-foreground focus-visible:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          />
        )}
      </Field>
      {text("venue", pt("event.form.location"), { optional: true })}
      <div className="grid gap-4 sm:grid-cols-2">
        {text("start", pt("event.form.start"), {
          type: "datetime-local",
          help: pt("event.form.tzHelp"),
        })}
        {text("end", pt("event.form.end"), {
          type: "datetime-local",
          help: pt("event.form.tzHelp"),
        })}
      </div>
      <fieldset className={fieldsetClass}>
        <legend className={legendClass}>{pt("event.window.legend")}</legend>
        <div className="grid gap-4 sm:grid-cols-2">
          {text("regOpens", pt("event.window.opens"), {
            type: "datetime-local",
            optional: true,
            help: pt("event.window.opensHelp"),
          })}
          {text("regCloses", pt("event.window.closes"), {
            type: "datetime-local",
            optional: true,
            help: pt("event.window.closesHelp"),
          })}
        </div>
      </fieldset>
      <div className="grid gap-4 sm:grid-cols-2">
        {text("capacity", pt("event.form.capacity"), { type: "number", inputMode: "numeric" })}
        {text("price", pt("event.form.price"), {
          type: "number",
          inputMode: "numeric",
          help: priceHelp,
        })}
      </div>
      <fieldset className={fieldsetClass}>
        <legend className={legendClass}>{pt("event.contact.legend")}</legend>
        <p className="text-sm text-muted-foreground">{pt("event.contact.note")}</p>
        <ContactFields
          idPrefix="ev"
          values={values}
          errors={contactErrors}
          onChange={(key, val) => set(key, val)}
        />
        <ContactPreview form={values} orgContact={orgContact} orgLoading={orgContactLoading} />
      </fieldset>
      {text("certTitle", pt("event.form.certTitle"), {
        optional: true,
        help: pt("event.form.certTitleHelp"),
      })}
      <fieldset className={fieldsetClass}>
        <legend className={legendClass}>{pt("event.form.signatories")}</legend>
        <div className="grid gap-4 sm:grid-cols-2">
          {text("sig1Name", pt("event.form.signatoryName", { n: 1 }), { optional: true })}
          {text("sig1Title", pt("event.form.signatoryTitle", { n: 1 }), { optional: true })}
          {text("sig2Name", pt("event.form.signatoryName", { n: 2 }), { optional: true })}
          {text("sig2Title", pt("event.form.signatoryTitle", { n: 2 }), { optional: true })}
        </div>
      </fieldset>
      <Checkbox
        label={pt("event.form.requiresNpm")}
        checked={values.requiresNpm}
        onChange={(ev) => set("requiresNpm", ev.target.checked)}
      />
      <Checkbox
        label={pt("event.form.allowMinors")}
        checked={values.allowMinors}
        onChange={(ev) => set("allowMinors", ev.target.checked)}
      />
      <div className="flex flex-col-reverse gap-3 pt-2 sm:flex-row sm:justify-end">
        <Button type="button" variant="secondary" onClick={onCancel}>
          {pt("common.back")}
        </Button>
        <Button type="submit" loading={pending}>
          {submitLabel}
        </Button>
      </div>
    </form>
  );
}
