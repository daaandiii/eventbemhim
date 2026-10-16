import { PlusIcon } from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { Link } from "react-router";
import { errorMessage } from "@/api/client";
import { PageHeading } from "@/components/PageHeading";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { formatNumber } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { type AdminOrg, useAdminOrgs, useCreateOrg } from "@/pages/admin/api";

const SLUG_RE = /^[a-z0-9][a-z0-9-]{1,39}$/;
const CODE_RE = /^[A-Z0-9]{2,12}$/;

type FormErrors = { name?: string; slug?: string; short_code?: string };

/** Validasi ringan yang sama dengan backend (internal/admin createOrg). */
export function validateOrg(input: { name: string; slug: string; short_code: string }): FormErrors {
  const errors: FormErrors = {};
  if (!input.name.trim()) {
    errors.name = t("admin.validation.required", { label: t("admin.orgs.form.name") });
  }
  if (!SLUG_RE.test(input.slug.trim())) errors.slug = t("admin.orgs.form.slugHelp");
  if (!CODE_RE.test(input.short_code.trim())) errors.short_code = t("admin.orgs.form.codeHelp");
  return errors;
}

function CreateOrgDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [code, setCode] = useState("");
  const [errors, setErrors] = useState<FormErrors>({});
  const mutation = useCreateOrg();

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const body = { name: name.trim(), slug: slug.trim(), short_code: code.trim() };
    const next = validateOrg(body);
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    mutation.mutate(body, {
      onSuccess: () => {
        toast(t("admin.orgs.created"));
        setName("");
        setSlug("");
        setCode("");
        onOpenChange(false);
      },
    });
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title={t("admin.orgs.add")}>
      <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
        <Field label={t("admin.orgs.form.name")} error={errors.name}>
          {(props) => (
            <Input
              {...props}
              value={name}
              maxLength={120}
              onChange={(e) => setName(e.target.value)}
            />
          )}
        </Field>
        <Field
          label={t("admin.orgs.form.slug")}
          help={t("admin.orgs.form.slugHelp")}
          error={errors.slug}
        >
          {(props) => (
            <Input
              {...props}
              value={slug}
              maxLength={40}
              autoCapitalize="none"
              onChange={(e) => setSlug(e.target.value.toLowerCase())}
            />
          )}
        </Field>
        <Field
          label={t("admin.orgs.form.code")}
          help={t("admin.orgs.form.codeHelp")}
          error={errors.short_code}
        >
          {(props) => (
            <Input
              {...props}
              value={code}
              maxLength={12}
              onChange={(e) => setCode(e.target.value.toUpperCase())}
            />
          )}
        </Field>
        {mutation.isError ? <Alert tone="danger" title={errorMessage(mutation.error)} /> : null}
        <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t("btn.cancel")}
          </Button>
          <Button type="submit" loading={mutation.isPending} loadingText={t("btn.saving")}>
            {t("admin.orgs.add")}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

const columns: Column<AdminOrg>[] = [
  { key: "name", header: t("admin.orgs.col.name"), primary: true, cell: (o) => o.name },
  { key: "code", header: t("admin.orgs.col.code"), cell: (o) => o.short_code },
  { key: "slug", header: t("admin.orgs.col.slug"), cell: (o) => o.slug },
  {
    key: "members",
    header: t("admin.orgs.col.members"),
    numeric: true,
    cell: (o) => formatNumber(o.member_count),
  },
  {
    key: "action",
    header: t("admin.queue.col.action"),
    cell: (o) => (
      <Link
        to={`/admin/penyelenggara/${o.id}`}
        aria-label={`${t("admin.orgs.manage")} ${o.name}`}
        className="font-bold text-primary underline underline-offset-[3px]"
      >
        {t("admin.orgs.manage")}
      </Link>
    ),
  },
];

/** /admin/penyelenggara: daftar org + tambah org. */
export default function OrgsPage() {
  usePageTitle(t("admin.orgs.title"));
  const query = useAdminOrgs();
  const [open, setOpen] = useState(false);
  const rows = query.data?.items ?? [];
  return (
    <section className="flex flex-col gap-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div className="flex flex-col gap-2">
          <PageHeading>{t("admin.orgs.title")}</PageHeading>
          <p className="max-w-[68ch] text-muted-foreground">{t("admin.orgs.lead")}</p>
        </div>
        <Button onClick={() => setOpen(true)} className="self-start sm:self-auto">
          <PlusIcon aria-hidden="true" weight="bold" />
          {t("admin.orgs.add")}
        </Button>
      </div>
      {query.isPending ? (
        <LoadingBlock />
      ) : query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState body={t("admin.orgs.empty")} />
      ) : (
        <DataTable
          caption={t("admin.orgs.title")}
          columns={columns}
          rows={rows}
          rowKey={(o) => o.id}
        />
      )}
      <CreateOrgDialog open={open} onOpenChange={setOpen} />
    </section>
  );
}
