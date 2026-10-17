import { type FormEvent, useState } from "react";
import { ApiError, errorMessage } from "@/api/client";
import { Button } from "@/components/ui/button";
import { Checkbox, Field, Input } from "@/components/ui/input";
import { pt } from "@/copy/panel";
import { SLUG_RE, slugify } from "@/features/panel/format";
import type { EventInput, OrgEvent, Signatory } from "@/features/panel/types";
import { FormError } from "@/features/panel/ui";
import { datetimeLocalToIso, isoToDatetimeLocal } from "@/lib/idfmt";

export type EventFormValues = {
  title: string;
  slug: string;
  summary: string;
  description: string;
  venue: string;
  start: string;
  end: string;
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
  return {
    title: event?.title ?? "",
    slug: event?.slug ?? "",
    summary: event?.summary ?? "",
    description: event?.description ?? "",
    venue: event?.venue ?? "",
    start: event ? isoToDatetimeLocal(event.starts_at) : "",
    end: event ? isoToDatetimeLocal(event.ends_at) : "",
    capacity: event ? String(event.capacity) : "100",
    price: event ? String(event.price_idr) : "0",
    certTitle: event?.cert_title ?? "",
    sig1Name: sigs[0]?.name ?? "",
    sig1Title: sigs[0]?.title ?? "",
    sig2Name: sigs[1]?.name ?? "",
    sig2Title: sigs[1]?.title ?? "",
    requiresNpm: event?.requires_npm ?? false,
    allowMinors: event?.allow_minors ?? false,
  };
}

/** Validasi ringan di klien (backend tetap sumber kebenaran). */
export function validateEvent(v: EventFormValues): Errors {
  const e: Errors = {};
  if (!v.title.trim()) e.title = pt("event.form.required");
  if (!SLUG_RE.test(v.slug)) e.slug = pt("event.form.slugInvalid");
  if (!v.start) e.start = pt("event.form.required");
  if (!v.end) e.end = pt("event.form.required");
  if (v.start && v.end && v.end <= v.start) e.end = pt("event.form.endAfterStart");
  const cap = Number(v.capacity);
  if (!Number.isInteger(cap) || cap < 1 || cap > 100_000)
    e.capacity = pt("event.form.capacityInvalid");
  const price = Number(v.price);
  if (!Number.isInteger(price) || price < 0) e.price = pt("event.form.priceInvalid");
  return e;
}

export function toInput(v: EventFormValues): EventInput {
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
    capacity: Number(v.capacity),
    price_idr: Number(v.price),
    cert_title: v.certTitle.trim() || undefined,
    cert_signatories: sigs,
    requires_npm: v.requiresNpm,
    allow_minors: v.allowMinors,
  };
}

/** Form buat/ubah event (MICROCOPY §16). Waktu datetime-local = WIB, dikirim +07:00. */
export function EventForm({
  event,
  submitLabel,
  onSubmit,
  onCancel,
  pending,
}: {
  event?: OrgEvent;
  submitLabel: string;
  onSubmit: (input: EventInput) => Promise<unknown>;
  onCancel: () => void;
  pending: boolean;
}) {
  const [values, setValues] = useState<EventFormValues>(() => initialValues(event));
  const [errors, setErrors] = useState<Errors>({});
  const [formError, setFormError] = useState<string>("");
  const [slugTouched, setSlugTouched] = useState(Boolean(event));
  const set = <K extends keyof EventFormValues>(key: K, value: EventFormValues[K]) =>
    setValues((prev) => ({ ...prev, [key]: value }));

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const errs = validateEvent(values);
    setErrors(errs);
    setFormError("");
    if (Object.keys(errs).length > 0) return;
    try {
      await onSubmit(toInput(values));
    } catch (err) {
      if (err instanceof ApiError && err.status === 409 && err.code === "VERSION_CONFLICT") {
        setFormError(pt("event.form.versionConflict"));
      } else {
        setFormError(errorMessage(err));
      }
    }
  };

  const text = (
    key: keyof EventFormValues,
    label: string,
    opts: { help?: string; type?: string; optional?: boolean } = {},
  ) => (
    <Field label={label} error={errors[key]} help={opts.help} optional={opts.optional}>
      {(p) => (
        <Input
          {...p}
          type={opts.type ?? "text"}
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

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-4">
      {formError ? <FormError>{formError}</FormError> : null}
      {text("title", pt("event.form.title"))}
      {text("slug", pt("event.form.slug"), { help: pt("event.form.slugHelp") })}
      {text("summary", pt("event.form.summary"), { optional: true })}
      <Field label={pt("event.form.description")} optional>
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
      <div className="grid gap-4 sm:grid-cols-2">
        {text("capacity", pt("event.form.capacity"), { type: "number" })}
        {text("price", pt("event.form.price"), {
          type: "number",
          help: pt("event.form.priceHelp"),
        })}
      </div>
      {text("certTitle", pt("event.form.certTitle"), {
        optional: true,
        help: pt("event.form.certTitleHelp"),
      })}
      <fieldset className="flex flex-col gap-3 rounded-2xl bg-background p-4">
        <legend className="float-left w-full font-display text-base font-bold">
          {pt("event.form.signatories")}
        </legend>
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
