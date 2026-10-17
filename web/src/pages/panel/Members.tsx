import { UserMinusIcon, UserPlusIcon, UsersThreeIcon } from "@phosphor-icons/react";
import { type FormEvent, useId, useState } from "react";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { pt } from "@/copy/panel";
import { usePanelMe } from "@/features/panel/api";
import {
  memberErrorText,
  type OrgMemberRow,
  useAddOrgMember,
  useMembers,
  useRemoveOrgMember,
  useUpdateOrgMemberRole,
} from "@/features/panel/members/api";
import { RoleNotice } from "@/features/panel/RoleNotice";
import { isOrgRole, ORG_ROLES, type OrgRole, roleDuty, roleLabel } from "@/features/panel/roles";
import {
  Card,
  fieldLabelClass,
  PageHeader,
  selectClass,
  tableButtonClass,
} from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { formatDateShort } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { useOrgId } from "@/pages/panel/guard";

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

/** Urutan tampil: ketua dulu, lalu peran lain sesuai ORG_ROLES, lalu waktu bergabung. */
function sortMembers(items: OrgMemberRow[]): OrgMemberRow[] {
  const rank = (r: string) => {
    const i = (ORG_ROLES as readonly string[]).indexOf(r);
    return i < 0 ? ORG_ROLES.length : i;
  };
  return [...items].sort(
    (a, b) => rank(a.role) - rank(b.role) || a.added_at.localeCompare(b.added_at),
  );
}

function RoleSelect({
  value,
  onChange,
  disabled,
  ariaLabel,
  id,
}: {
  value: OrgRole;
  onChange: (role: OrgRole) => void;
  disabled?: boolean;
  ariaLabel?: string;
  id?: string;
}) {
  return (
    <select
      id={id}
      aria-label={ariaLabel}
      value={value}
      disabled={disabled}
      onChange={(e) => {
        if (isOrgRole(e.target.value)) onChange(e.target.value);
      }}
      className={cn(selectClass, "md:w-44")}
    >
      {ORG_ROLES.map((r) => (
        <option key={r} value={r}>
          {roleLabel[r]}
        </option>
      ))}
    </select>
  );
}

function AddMemberForm({ orgId }: { orgId: string }) {
  const add = useAddOrgMember(orgId);
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<OrgRole>("anggota");
  const [emailError, setEmailError] = useState<string>();
  const roleId = useId();

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const value = email.trim();
    if (!EMAIL_RE.test(value)) {
      setEmailError(pt("members.err.email"));
      return;
    }
    setEmailError(undefined);
    add.mutate(
      { email: value, role },
      {
        onSuccess: (m) => {
          toast(pt("members.added", { nama: m.full_name, peran: roleLabel[m.role] ?? m.role }));
          setEmail("");
          setRole("anggota");
        },
      },
    );
  };

  return (
    <Card title={pt("members.add.title")} as="h2">
      <form onSubmit={submit} noValidate className="flex flex-col gap-3 md:flex-row md:items-start">
        <Field
          label={pt("members.add.email")}
          help={pt("members.add.emailHint")}
          error={emailError}
          className="min-w-0 flex-1"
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
        <div className={fieldLabelClass}>
          <label htmlFor={roleId}>{pt("members.add.role")}</label>
          <RoleSelect id={roleId} value={role} onChange={setRole} />
        </div>
        <Button
          type="submit"
          className="md:mt-[26px]"
          loading={add.isPending}
          loadingText={pt("members.add.submit")}
        >
          <UserPlusIcon aria-hidden="true" />
          {pt("members.add.submit")}
        </Button>
      </form>
      {add.isError ? <Alert tone="danger" title={memberErrorText(add.error)} /> : null}
    </Card>
  );
}

/**
 * /panel/:orgId/anggota: daftar panitia beserta peran (semua peran boleh melihat). Ketua menambah
 * lewat email akun terverifikasi, mengubah peran, dan mengeluarkan anggota; org wajib punya
 * minimal satu ketua (409 LAST_KETUA dari server).
 */
export default function Members() {
  usePageTitle(pt("members.title"));
  const orgId = useOrgId();
  const me = usePanelMe();
  const role = useOrgRole(orgId);
  const manage = role.can("manageMembers");
  const members = useMembers(orgId);
  const update = useUpdateOrgMemberRole(orgId);
  const remove = useRemoveOrgMember(orgId);
  const [target, setTarget] = useState<OrgMemberRow | null>(null);
  const [actionError, setActionError] = useState<string>();

  const changeRole = (m: OrgMemberRow, next: OrgRole) => {
    if (next === m.role) return;
    setActionError(undefined);
    update.mutate(
      { userId: m.user_id, role: next },
      {
        onSuccess: () =>
          toast(pt("members.roleChanged", { nama: m.full_name, peran: roleLabel[next] })),
        onError: (err) => setActionError(memberErrorText(err)),
      },
    );
  };

  const confirmRemove = () => {
    if (!target) return;
    const m = target;
    setActionError(undefined);
    remove.mutate(m.user_id, {
      onSuccess: () => {
        toast(pt("members.removed", { nama: m.full_name }));
        setTarget(null);
      },
      onError: (err) => {
        setActionError(memberErrorText(err));
        setTarget(null);
      },
    });
  };

  const nameCell = (m: OrgMemberRow) => (
    <span className="font-bold">
      {m.full_name}
      {m.user_id === me.data?.id ? (
        <span className="ml-2 text-sm font-semibold text-muted-foreground">
          ({pt("members.you")})
        </span>
      ) : null}
    </span>
  );

  const columns: Column<OrgMemberRow>[] = [
    { key: "name", header: pt("members.col.name"), primary: true, cell: nameCell },
    {
      key: "email",
      header: pt("members.col.email"),
      cell: (m) => <span className="break-all">{m.email}</span>,
    },
    {
      key: "role",
      header: pt("members.col.role"),
      cell: (m) =>
        manage && isOrgRole(m.role) ? (
          <RoleSelect
            value={m.role}
            ariaLabel={pt("members.roleSelect", { nama: m.full_name })}
            disabled={update.isPending}
            onChange={(next) => changeRole(m, next)}
          />
        ) : (
          <span className="font-semibold">{isOrgRole(m.role) ? roleLabel[m.role] : m.role}</span>
        ),
    },
    {
      key: "added",
      header: pt("members.col.addedAt"),
      cell: (m) => formatDateShort(m.added_at),
    },
  ];
  if (manage) {
    columns.push({
      key: "action",
      header: pt("members.col.actions"),
      cell: (m) => (
        <Button
          variant="destructive"
          size="sm"
          className={tableButtonClass}
          aria-label={pt("members.remove.aria", { nama: m.full_name })}
          onClick={() => setTarget(m)}
        >
          <UserMinusIcon aria-hidden="true" />
          {pt("members.remove")}
        </Button>
      ),
    });
  }

  const rows = sortMembers(members.data?.items ?? []);

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={pt("members.title")}
        lead={manage ? pt("members.leadKetua") : pt("members.lead")}
      />
      <RoleNotice orgId={orgId} action="manageMembers" />
      {manage ? <AddMemberForm orgId={orgId} /> : null}
      {actionError ? (
        <div role="alert">
          <Alert tone="danger" title={actionError} />
        </div>
      ) : null}
      {members.isPending ? (
        <LoadingBlock />
      ) : members.isError ? (
        <ErrorState error={members.error} onRetry={() => void members.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState icon={UsersThreeIcon} body={pt("members.empty")} />
      ) : (
        <DataTable
          caption={pt("members.title")}
          columns={columns}
          rows={rows}
          rowKey={(m) => m.user_id}
        />
      )}
      <Card title={pt("members.roles.title")} as="h2">
        <dl className="grid gap-3 sm:grid-cols-2">
          {ORG_ROLES.map((r) => (
            <div key={r}>
              <dt className="text-sm font-bold">{roleLabel[r]}</dt>
              <dd className="text-sm text-muted-foreground">{roleDuty[r]}</dd>
            </div>
          ))}
        </dl>
      </Card>
      <ConfirmDialog
        open={target !== null}
        onOpenChange={(open) => {
          if (!open) setTarget(null);
        }}
        destructive
        title={pt("members.remove.title", { nama: target?.full_name ?? "" })}
        description={pt("members.remove.body", { nama: target?.full_name ?? "" })}
        confirmLabel={pt("members.remove.confirm")}
        onConfirm={confirmRemove}
        loading={remove.isPending}
      />
    </div>
  );
}
