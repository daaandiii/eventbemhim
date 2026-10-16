import { ArrowRightIcon, BuildingsIcon } from "@phosphor-icons/react";
import { Link, Navigate } from "react-router";
import { PageHeading } from "@/components/PageHeading";
import { Alert, EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { pt } from "@/copy/panel";
import { useAdminOrgs, usePanelMe } from "@/features/panel/api";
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
      <div className="flex flex-col gap-2">
        <PageHeading>{pt("org.picker.title")}</PageHeading>
        <p className="text-base text-muted-foreground">{pt("org.picker.body")}</p>
      </div>
      {isAdmin ? <Alert tone="info" title={pt("org.picker.adminNote")} /> : null}
      {options.length === 0 ? (
        <EmptyState icon={BuildingsIcon} body={pt("org.picker.empty")} />
      ) : (
        <ul className="grid gap-3 sm:grid-cols-2">
          {options.map((o) => (
            <li key={o.id}>
              <Link
                to={`/panel/${o.id}`}
                className="flex min-h-16 items-center justify-between gap-3 rounded-lg border border-border bg-card p-4 font-bold hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring"
              >
                <span className="flex items-center gap-3">
                  <BuildingsIcon aria-hidden="true" className="size-6 text-primary" />
                  <span className="flex flex-col">
                    <span>{o.name}</span>
                    <span className="text-sm font-normal text-muted-foreground">{o.slug}</span>
                  </span>
                </span>
                <span className="inline-flex items-center gap-1 text-sm text-primary">
                  {pt("org.picker.open")}
                  <ArrowRightIcon aria-hidden="true" className="size-4" />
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
      <div className="mx-auto w-full max-w-[56rem] px-4 py-8 sm:px-6">
        <Picker />
      </div>
    </RequireAuth>
  );
}
