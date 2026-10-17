import { type FormEvent, useEffect, useState } from "react";
import { ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import { useOrgContact, useUpdateOrgContact } from "@/features/panel/event/api";
import {
  CONTACT_KEYS,
  type ContactErrors,
  ContactFields,
  type ContactForm,
  type ContactKey,
  contactBody,
  contactFormFrom,
  validateContact,
} from "@/features/panel/event/contact";
import { eventFieldByCode, problemCode, problemText } from "@/features/panel/event/errors";
import { RoleNotice } from "@/features/panel/RoleNotice";
import { Card, FormError, PageHeader } from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { formatDateTime } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { useOrgId } from "@/pages/panel/guard";

/**
 * Pengaturan penyelenggara (BL-29): kontak organisasi lewat GET/PUT /orgs/{orgId}/contact. PUT
 * mengganti keempat isian sekaligus; isian kosong dikirim null (dihapus).
 */
export default function OrgSettings() {
  usePageTitle(pt("orgSettings.title"));
  const orgId = useOrgId();
  const contact = useOrgContact(orgId);
  const save = useUpdateOrgContact(orgId);
  const canManage = useOrgRole(orgId).can("manageEvent");
  const [values, setValues] = useState<ContactForm | null>(null);
  const [errors, setErrors] = useState<ContactErrors>({});
  const [formError, setFormError] = useState("");

  // Isi form sekali dari data server; setelah simpan, form diisi ulang dari respons PUT.
  useEffect(() => {
    if (contact.data && values === null) setValues(contactFormFrom(contact.data));
  }, [contact.data, values]);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!values || !canManage) return;
    const errs = validateContact(values);
    setErrors(errs);
    setFormError("");
    if (Object.keys(errs).length > 0) {
      setFormError(pt("event.form.checkFields"));
      return;
    }
    try {
      const res = await save.mutateAsync(contactBody(values));
      setValues(contactFormFrom(res));
      toast(pt("orgSettings.saved"));
    } catch (err) {
      const code = problemCode(err);
      const field = code ? (eventFieldByCode[code] as ContactKey | undefined) : undefined;
      if (field && CONTACT_KEYS.includes(field)) {
        setErrors({ [field]: problemText(err) });
        setFormError(pt("event.form.checkFields"));
        setTimeout(() => document.getElementById(`org-${field}`)?.focus(), 0);
        return;
      }
      setFormError(problemText(err));
    }
  };

  const updatedAt = contact.data?.updated_at;

  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={pt("orgSettings.title")} lead={pt("orgSettings.lead")} />
      {contact.isPending ? (
        <LoadingBlock rows={2} />
      ) : contact.isError ? (
        <ErrorState error={contact.error} onRetry={() => void contact.refetch()} />
      ) : values ? (
        <Card
          title={pt("orgSettings.contact.title")}
          meta={
            updatedAt
              ? pt("orgSettings.updatedAt", { waktu: formatDateTime(updatedAt) })
              : pt("orgSettings.neverUpdated")
          }
        >
          <form onSubmit={submit} noValidate className="flex flex-col gap-4">
            <p className="max-w-[68ch] text-base text-muted-foreground">
              {pt("orgSettings.contact.body")}
            </p>
            {formError ? <FormError>{formError}</FormError> : null}
            <RoleNotice orgId={orgId} action="manageEvent" />
            {/* Peran tanpa hak ubah (BL-60): isian tetap terbaca tetapi dinonaktifkan. */}
            <fieldset disabled={!canManage} className="m-0 min-w-0 border-0 p-0">
              <ContactFields
                idPrefix="org"
                values={values}
                errors={errors}
                onChange={(key, val) =>
                  setValues((prev) => (prev ? { ...prev, [key]: val } : prev))
                }
              />
            </fieldset>
            {canManage ? (
              <div className="flex justify-end">
                <Button type="submit" variant="teal" loading={save.isPending}>
                  {pt("orgSettings.save")}
                </Button>
              </div>
            ) : null}
          </form>
        </Card>
      ) : null}
    </div>
  );
}
