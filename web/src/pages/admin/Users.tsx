import { CheckCircleIcon, ClockCountdownIcon, MinusCircleIcon } from "@phosphor-icons/react";
import { type FormEvent, useState } from "react";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { DemoChip, StatusBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { t } from "@/copy/id";
import { fieldLabelClass, PageHeader, selectClass } from "@/features/panel/ui";
import { formatDateShort } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";
import { type AdminUser, useAdminUsers } from "@/pages/admin/api";

function AccountStatus({ user }: { user: AdminUser }) {
  if (user.erased_at) {
    return <StatusBadge tone="neutral" icon={MinusCircleIcon} label={t("admin.users.erased")} />;
  }
  return user.email_verified ? (
    <StatusBadge tone="success" icon={CheckCircleIcon} label={t("admin.users.verified")} />
  ) : (
    <StatusBadge tone="warning" icon={ClockCountdownIcon} label={t("admin.users.unverified")} />
  );
}

function loginMethods(user: AdminUser): string {
  const methods: string[] = [];
  if (user.has_password) methods.push(t("admin.users.password"));
  if (user.google_linked) methods.push(t("admin.users.google"));
  return methods.join(", ") || "-";
}

const columns: Column<AdminUser>[] = [
  {
    key: "name",
    header: t("admin.users.col.name"),
    primary: true,
    cell: (u) => (
      <span className="inline-flex flex-wrap items-center gap-2">
        <span>{u.full_name || "-"}</span>
        {u.is_demo ? <DemoChip /> : null}
      </span>
    ),
  },
  { key: "email", header: t("admin.users.col.email"), cell: (u) => u.email },
  {
    key: "role",
    header: t("admin.users.col.role"),
    cell: (u) =>
      u.role === "admin" ? t("admin.users.role.admin") : t("admin.users.role.participant"),
  },
  { key: "status", header: t("admin.users.col.status"), cell: (u) => <AccountStatus user={u} /> },
  { key: "login", header: t("admin.users.col.login"), cell: loginMethods },
  {
    key: "created",
    header: t("admin.users.col.created"),
    cell: (u) => formatDateShort(u.created_at),
  },
];

/** /admin/pengguna: daftar pengguna dengan pencarian, filter peran, dan muat lebih banyak. */
export default function UsersPage() {
  usePageTitle(t("admin.users.title"));
  const [draft, setDraft] = useState("");
  const [q, setQ] = useState("");
  const [role, setRole] = useState("");
  const query = useAdminUsers(q, role);
  const rows = query.data?.pages.flatMap((p) => p.items) ?? [];

  const submit = (event: FormEvent) => {
    event.preventDefault();
    setQ(draft.trim());
  };

  return (
    <section className="flex flex-col gap-6">
      <PageHeader title={t("admin.users.title")} lead={t("admin.users.lead")} />
      <form
        onSubmit={submit}
        className="flex flex-col gap-3 rounded-3xl bg-card p-4 shadow-card sm:flex-row sm:items-end md:p-5"
        aria-label={t("admin.users.search")}
      >
        <label htmlFor="users-search" className={cn(fieldLabelClass, "flex-1")}>
          {t("admin.users.search")}
          <Input
            id="users-search"
            type="search"
            value={draft}
            maxLength={100}
            onChange={(e) => setDraft(e.target.value)}
            className="font-normal"
          />
        </label>
        <label className={cn(fieldLabelClass, "sm:w-52")}>
          {t("admin.users.role")}
          <select value={role} onChange={(e) => setRole(e.target.value)} className={selectClass}>
            <option value="">{t("admin.users.role.all")}</option>
            <option value="participant">{t("admin.users.role.participant")}</option>
            <option value="admin">{t("admin.users.role.admin")}</option>
          </select>
        </label>
        <Button type="submit" variant="secondary">
          {t("admin.audit.filter.apply")}
        </Button>
      </form>
      {query.isPending ? (
        <LoadingBlock />
      ) : query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState body={q || role ? t("empty.filtered") : t("admin.users.empty")} />
      ) : (
        <>
          <DataTable
            caption={t("admin.users.title")}
            columns={columns}
            rows={rows}
            rowKey={(u) => u.id}
          />
          {query.hasNextPage ? (
            <Button
              variant="secondary"
              className="self-start"
              loading={query.isFetchingNextPage}
              loadingText={t("loading.generic")}
              onClick={() => void query.fetchNextPage()}
            >
              {t("admin.loadMore")}
            </Button>
          ) : null}
        </>
      )}
    </section>
  );
}
