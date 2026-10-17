import {
  ChatCircleTextIcon,
  EnvelopeSimpleIcon,
  LinkSimpleIcon,
  UserCircleIcon,
  WhatsappLogoIcon,
} from "@phosphor-icons/react";
import { Field, Input } from "@/components/ui/input";
import { pt } from "@/copy/panel";
import type { ContactValues, EventContact } from "@/features/panel/event/types";

/** Nilai form kontak (string kosong = tidak diisi). Dipakai form event dan Pengaturan org. */
export type ContactForm = {
  contactName: string;
  contactWhatsapp: string;
  contactEmail: string;
  groupLink: string;
};

export type ContactKey = keyof ContactForm;
export type ContactErrors = Partial<Record<ContactKey, string>>;

export const CONTACT_KEYS: ContactKey[] = [
  "contactName",
  "contactWhatsapp",
  "contactEmail",
  "groupLink",
];

export function contactFormFrom(v?: ContactValues | null): ContactForm {
  return {
    contactName: v?.contact_name ?? "",
    contactWhatsapp: v?.contact_whatsapp ?? "",
    contactEmail: v?.contact_email ?? "",
    groupLink: v?.group_link ?? "",
  };
}

/** Isian kosong dikirim null: PATCH event dan PUT kontak org menghapus nilainya. */
export function contactBody(f: ContactForm): Required<ContactValues> {
  const norm = (s: string) => (s.trim() ? s.trim() : null);
  return {
    contact_name: norm(f.contactName),
    contact_whatsapp: norm(f.contactWhatsapp),
    contact_email: norm(f.contactEmail),
    group_link: norm(f.groupLink),
  };
}

/** Nomor seluler Indonesia (08…, 628…, +628…; boleh spasi, titik, tanda hubung, kurung). */
function whatsappOk(raw: string): boolean {
  const s = raw.trim();
  if (!/^\+?[0-9 .\-()]+$/.test(s)) return false;
  let d = s.replace(/\D/g, "");
  if (d.startsWith("62")) d = d.slice(2);
  else if (d.startsWith("0") && !s.startsWith("+")) d = d.slice(1);
  else return false;
  return /^8[0-9]{8,11}$/.test(d);
}

function groupLinkOk(raw: string): boolean {
  const s = raw.trim();
  if (s.length <= 8 || s.length > 300 || !/^https:\/\//i.test(s) || /[\s<>"'`\\]/.test(s)) {
    return false;
  }
  try {
    const u = new URL(`https://${s.slice(8)}`);
    const h = u.hostname;
    return h.includes(".") && !h.startsWith(".") && !h.endsWith(".") && !u.username;
  } catch {
    return false;
  }
}

/** Validasi ringan selaras events/contact (backend tetap sumber kebenaran). */
export function validateContact(f: ContactForm): ContactErrors {
  const e: ContactErrors = {};
  const name = f.contactName.trim().replace(/\s+/g, " ");
  if (name && (name.length < 2 || name.length > 80)) e.contactName = pt("contact.val.name");
  if (f.contactWhatsapp.trim() && !whatsappOk(f.contactWhatsapp)) {
    e.contactWhatsapp = pt("contact.val.whatsapp");
  }
  const email = f.contactEmail.trim();
  if (email && !/^[^\s@<>]+@[^\s@<>]+\.[^\s@<>.]+$/.test(email)) {
    e.contactEmail = pt("contact.val.email");
  }
  if (f.groupLink.trim() && !groupLinkOk(f.groupLink)) e.groupLink = pt("contact.val.groupLink");
  return e;
}

/** Empat field kontak; id field = `${idPrefix}-${key}` agar galat server bisa difokuskan. */
export function ContactFields({
  values,
  errors,
  onChange,
  idPrefix,
}: {
  values: ContactForm;
  errors: ContactErrors;
  onChange: (key: ContactKey, value: string) => void;
  idPrefix: string;
}) {
  const field = (
    key: ContactKey,
    label: string,
    opts: { type?: string; help?: string; autoComplete?: string; inputMode?: "tel" | "email" },
  ) => (
    <Field id={`${idPrefix}-${key}`} label={label} optional error={errors[key]} help={opts.help}>
      {(p) => (
        <Input
          {...p}
          type={opts.type ?? "text"}
          inputMode={opts.inputMode}
          autoComplete={opts.autoComplete ?? "off"}
          value={values[key]}
          onChange={(ev) => onChange(key, ev.target.value)}
        />
      )}
    </Field>
  );
  return (
    <div className="grid gap-4 sm:grid-cols-2">
      {field("contactName", pt("contact.name"), {})}
      {field("contactWhatsapp", pt("contact.whatsapp"), {
        type: "tel",
        inputMode: "tel",
        help: pt("contact.whatsappHelp"),
      })}
      {field("contactEmail", pt("contact.email"), { type: "email", inputMode: "email" })}
      {field("groupLink", pt("contact.groupLink"), {
        type: "url",
        help: pt("contact.groupLinkHelp"),
      })}
    </div>
  );
}

export type ResolvedContact = EventContact & {
  personSource: "event" | "org" | null;
  groupSource: "event" | "org" | null;
};

/**
 * Kontak terselesaikan seperti events/contact.Resolve: narahubung (nama, WhatsApp, email) diambil
 * utuh dari event bila salah satunya terisi, selain itu dari org; tautan grup event lalu org.
 */
export function resolveContact(
  event: ContactValues,
  orgContact: ContactValues | null | undefined,
): ResolvedContact | null {
  const has = (s?: string | null) => Boolean(s?.trim());
  const eventPerson =
    has(event.contact_name) || has(event.contact_whatsapp) || has(event.contact_email);
  const src = eventPerson ? event : (orgContact ?? {});
  const groupFromEvent = has(event.group_link);
  const group = groupFromEvent ? event.group_link : orgContact?.group_link;
  const v = (s?: string | null) => (has(s) ? (s as string).trim() : null);
  const name = v(src.contact_name);
  const whatsapp = v(src.contact_whatsapp);
  const email = v(src.contact_email);
  const groupLink = v(group);
  if (!name && !whatsapp && !email && !groupLink) return null;
  const personAny = Boolean(name || whatsapp || email);
  return {
    name,
    whatsapp,
    whatsapp_url: null,
    email,
    group_link: groupLink,
    personSource: personAny ? (eventPerson ? "event" : "org") : null,
    groupSource: groupLink ? (groupFromEvent ? "event" : "org") : null,
  };
}

/** Daftar kontak ringkas (nama, WhatsApp, email, grup) dengan ikon; teks selalu tertulis. */
export function ContactList({ contact }: { contact: EventContact }) {
  const rows: { key: string; icon: typeof UserCircleIcon; label: string; value: string }[] = [];
  if (contact.name)
    rows.push({ key: "n", icon: UserCircleIcon, label: pt("contact.name"), value: contact.name });
  if (contact.whatsapp)
    rows.push({
      key: "w",
      icon: WhatsappLogoIcon,
      label: pt("contact.whatsapp"),
      value: contact.whatsapp,
    });
  if (contact.email)
    rows.push({
      key: "e",
      icon: EnvelopeSimpleIcon,
      label: pt("contact.email"),
      value: contact.email,
    });
  if (contact.group_link)
    rows.push({
      key: "g",
      icon: LinkSimpleIcon,
      label: pt("contact.groupLink"),
      value: contact.group_link,
    });
  return (
    <dl className="flex flex-col gap-2 text-sm">
      {rows.map((r) => (
        <div key={r.key} className="flex items-start gap-2">
          <r.icon
            aria-hidden="true"
            weight="bold"
            className="mt-0.5 size-4 shrink-0 text-primary"
          />
          <dt className="sr-only">{r.label}</dt>
          <dd className="min-w-0 break-all">{r.value}</dd>
        </div>
      ))}
    </dl>
  );
}

/** Pratinjau kontak publik dari isian form event (event lalu org). */
export function ContactPreview({
  form,
  orgContact,
  orgLoading,
}: {
  form: ContactForm;
  orgContact: ContactValues | null | undefined;
  orgLoading?: boolean;
}) {
  const resolved = resolveContact(contactBody(form), orgContact);
  return (
    <div
      className="flex flex-col gap-2 rounded-2xl bg-muted p-4"
      aria-busy={orgLoading || undefined}
    >
      <p className="flex items-center gap-2 text-sm font-bold">
        <ChatCircleTextIcon aria-hidden="true" weight="bold" className="size-4 text-primary" />
        {pt("contact.preview.title")}
      </p>
      {resolved ? (
        <>
          <ContactList contact={resolved} />
          <p className="text-[13px] text-muted-foreground">
            {[
              resolved.personSource === "event" ? pt("contact.preview.fromEvent") : null,
              resolved.personSource === "org" ? pt("contact.preview.fromOrg") : null,
              resolved.groupSource === "org" && resolved.personSource !== "org"
                ? pt("contact.preview.groupFromOrg")
                : null,
            ]
              .filter(Boolean)
              .join(" ")}
          </p>
        </>
      ) : (
        <p className="text-sm text-muted-foreground">{pt("contact.preview.none")}</p>
      )}
    </div>
  );
}
