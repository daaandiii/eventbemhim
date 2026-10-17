import { ArrowRightIcon, BuildingsIcon, ShieldCheckIcon } from "@phosphor-icons/react";
import { Link, Navigate } from "react-router";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { pt } from "@/copy/panel";
import { useAdminOrgs, usePanelMe } from "@/features/panel/api";
import { PageHeader } from "@/features/panel/ui";
import { usePageTitle } from "@/lib/usePageTitle";
import { RequireAuth } from "@/pages/panel/guard";

type OrgOption = { id: string; name: string; slug: string };

function Picker() {
  usePageTitle(pt("org.picker.title"));
  const me = usePanelMe();
  const isAdmin = Boolean(me.data?.is_admin);
  const adminOrgs = useAdminOrgs(isAdmin);
  if (me.isPending || (isAdmin && adminOrgs.isPending)) return <LoadingBlock rows={2} />;
  if (me.isError) return <ErrorState error={me.error} onRetry={() => void me.refetch()} />;

  const options: OrgOption[] = (me.data.memberships ?? []).map((m) => ({
    id: m.org_id,
    name: m.org_name,
    slug: m.org_slug,
  }));
  if (isAdmin && adminOrgs.data) {
    for (const o of adminOrgs.data.items) {
      if (!options.some((x) => x.id === o.id))
        options.push({ id: o.id, name: o.name, slug: o.slug });
    }
  }
  // Satu org saja: langsung ke panelnya.
  if (options.length === 1 && !isAdmin) return <Navigate to={`/panel/${options[0].id}`} replace />;

  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={pt("org.picker.title")} lead={pt("org.picker.body")} />
      {isAdmin ? (
        <Alert tone="info" icon={ShieldCheckIcon} title={pt("org.picker.adminNote")} />
      ) : null}
      {options.length === 0 ? (
        <EmptyState icon={BuildingsIcon} body={pt("org.picker.empty")} />
      ) : (
        <ul className="grid gap-4 sm:grid-cols-2">
          {options.map((o) => (
            <li key={o.id}>
              <Link
                to={`/panel/${o.id}`}
                className="group flex min-h-20 items-center justify-between gap-4 rounded-3xl bg-card p-4 shadow-card transition-shadow duration-150 hover:shadow-raised md:p-5"
              >
                <span className="flex min-w-0 items-center gap-3.5">
                  <span
                    aria-hidden="true"
                    className="inline-flex size-12 shrink-0 items-center justify-center rounded-md bg-primary text-primary-foreground"
                  >
                    <BuildingsIcon weight="bold" className="size-6" />
                  </span>
                  <span className="flex min-w-0 flex-col">
                    {/* Nama org dibiarkan membungkus: nama berawalan sama tetap bisa dibedakan. */}
                    <span className="font-display text-lg leading-6 font-bold break-words">
                      {o.name}
                    </span>
                    <span className="truncate font-mono text-[13px] text-muted-foreground">
                      {o.slug}
                    </span>
                  </span>
                </span>
                <span className="inline-flex shrink-0 items-center gap-1.5 text-sm font-bold text-primary group-hover:underline">
                  {pt("org.picker.open")}
                  <ArrowRightIcon aria-hidden="true" weight="bold" className="size-4" />
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

/** /panel: pemilih organisasi dari keanggotaan /me (admin melihat semua org). */
export default function OrgPicker() {
  return (
    <RequireAuth>
      <div className="mx-auto w-full max-w-[56rem] px-4 py-8 sm:px-6 md:py-10">
        <Picker />
      </div>
    </RequireAuth>
  );
}
