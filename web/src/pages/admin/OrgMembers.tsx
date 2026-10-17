import { ArrowLeftIcon, UserMinusIcon, UserPlusIcon } from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { Link, useParams } from "react-router";
import { errorMessage } from "@/api/client";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { isOrgRole, ORG_ROLES, roleLabel } from "@/features/panel/roles";
import {
  fieldLabelClass,
  PageHeader,
  selectClass,
  tableButtonClass,
  textLinkClass,
} from "@/features/panel/ui";
import { formatDateShort } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import {
  type OrgMember,
  useAddMember,
  useAdminOrgs,
  useOrgMembers,
  useRemoveMember,
} from "@/pages/admin/api";

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

/** /admin/penyelenggara/:orgId: daftar panitia, tambah lewat email, keluarkan dengan konfirmasi. */
export default function OrgMembersPage() {
  const { orgId = "" } = useParams();
  const orgs = useAdminOrgs();
  const org = orgs.data?.items.find((o) => o.id === orgId);
  const orgName = org?.name ?? t("admin.orgs.title");
  usePageTitle(t("admin.members.title", { org: orgName }));
  const members = useOrgMembers(orgId);
  const add = useAddMember(orgId);
  const remove = useRemoveMember(orgId);
  const [email, setEmail] = useState("");
  const [role, setRole] = useState("");
  const [emailError, setEmailError] = useState<string>();
  const [target, setTarget] = useState<OrgMember | null>(null);

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const value = email.trim();
    if (!EMAIL_RE.test(value)) {
      setEmailError(t("val.email"));
      return;
    }
    setEmailError(undefined);
    add.mutate(
      { email: value, role: role || undefined },
      {
        onSuccess: () => {
          toast(t("admin.members.added"));
          setEmail("");
          setRole("");
        },
      },
    );
  };

  const confirmRemove = () => {
    if (!target) return;
    remove.mutate(target.user_id, {
      onSuccess: () => {
        toast(t("admin.members.removed"));
        setTarget(null);
      },
      onError: (error) => {
        toast(errorMessage(error), "danger");
        setTarget(null);
      },
    });
  };

  const columns: Column<OrgMember>[] = [
    {
      key: "name",
      header: t("admin.members.col.name"),
      primary: true,
      cell: (m) => <span className="font-bold">{m.full_name}</span>,
    },
    { key: "email", header: t("admin.members.col.email"), cell: (m) => m.email },
    {
      key: "role",
      header: t("admin.members.col.role"),
      cell: (m) => (isOrgRole(m.role) ? roleLabel[m.role] : (m.role ?? "-")),
    },
    {
      key: "added",
      header: t("admin.members.col.added"),
      cell: (m) => formatDateShort(m.added_at),
    },
    {
      key: "action",
      header: t("admin.queue.col.action"),
      cell: (m) => (
        <Button
          variant="destructive"
          size="sm"
          className={tableButtonClass}
          aria-label={`${t("admin.members.remove")} ${m.full_name}`}
          onClick={() => setTarget(m)}
        >
          <UserMinusIcon aria-hidden="true" />
          {t("admin.members.remove")}
        </Button>
      ),
    },
  ];

  const rows = members.data?.items ?? [];

  return (
    <section className="flex flex-col gap-6">
      <Link to="/admin/penyelenggara" className={cn(textLinkClass, "-my-2 self-start text-sm")}>
        <ArrowLeftIcon aria-hidden="true" weight="bold" className="size-4" />
        {t("admin.members.back")}
      </Link>
      <PageHeader
        title={t("admin.members.title", { org: orgName })}
        lead={t("admin.members.lead")}
      />
      <form
        onSubmit={submit}
        noValidate
        className="flex flex-col gap-3 rounded-3xl bg-card p-4 shadow-card sm:flex-row sm:items-start md:p-5"
      >
        <Field
          label={t("admin.members.email")}
          help={t("admin.members.emailHelp")}
          error={emailError}
          className="flex-1"
        >
          {(props) => (
            <Input
              {...props}
              type="email"
              autoComplete="off"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          )}
        </Field>
        <label className={cn(fieldLabelClass, "sm:w-52")}>
          {t("admin.members.role")}
          <select value={role} onChange={(e) => setRole(e.target.value)} className={selectClass}>
            <option value="">{t("admin.members.roleAuto")}</option>
            {ORG_ROLES.map((r) => (
              <option key={r} value={r}>
                {roleLabel[r]}
              </option>
            ))}
          </select>
        </label>
        <Button
          type="submit"
          className="sm:mt-[26px]"
          loading={add.isPending}
          loadingText={t("loading.processing")}
        >
          <UserPlusIcon aria-hidden="true" />
          {t("admin.members.add")}
        </Button>
      </form>
      {add.isError ? <Alert tone="danger" title={errorMessage(add.error)} /> : null}
      {members.isPending ? (
        <LoadingBlock />
      ) : members.isError ? (
        <ErrorState error={members.error} onRetry={() => void members.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState body={t("admin.members.empty")} />
      ) : (
        <DataTable
          caption={t("admin.members.title", { org: orgName })}
          columns={columns}
          rows={rows}
          rowKey={(m) => m.user_id}
        />
      )}
      <ConfirmDialog
        open={target !== null}
        onOpenChange={(open) => {
          if (!open) setTarget(null);
        }}
        destructive
        title={t("admin.members.remove.title", { name: target?.full_name ?? "" })}
        description={t("admin.members.remove.body")}
        confirmLabel={t("admin.members.remove")}
        onConfirm={confirmRemove}
        loading={remove.isPending}
      />
    </section>
  );
}
