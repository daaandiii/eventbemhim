import {
  ArrowUUpLeftIcon,
  BuildingsIcon,
  CalendarIcon,
  ChartBarIcon,
  type Icon,
  ListMagnifyingGlassIcon,
  WalletIcon,
} from "@phosphor-icons/react";
import { Suspense } from "react";
import { Link, NavLink, Outlet } from "react-router";
import { PageLoading } from "@/components/PageLoading";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import { useAdminOrgs, usePanelMe } from "@/features/panel/api";
import { cn } from "@/lib/utils";
import { panelPath, RequireAuth, useOrgId } from "@/pages/panel/guard";

type NavItem = { sub: string; label: string; icon: Icon; end?: boolean };

const items: NavItem[] = [
  { sub: "", label: pt("nav.overview"), icon: ChartBarIcon, end: true },
  { sub: "events", label: pt("nav.events"), icon: CalendarIcon },
  { sub: "dana", label: pt("nav.funds"), icon: WalletIcon },
  { sub: "refund", label: pt("nav.refunds"), icon: ArrowUUpLeftIcon },
  { sub: "audit", label: pt("nav.audit"), icon: ListMagnifyingGlassIcon },
];

/** Nama org dari keanggotaan; admin tanpa keanggotaan memakai daftar org admin. */
function OrgName({ orgId }: { orgId: string }) {
  const me = usePanelMe();
  const m = me.data?.memberships?.find((x) => x.org_id === orgId);
  const adminOrgs = useAdminOrgs(Boolean(me.data?.is_admin) && !m);
  const name = m?.org_name ?? adminOrgs.data?.items.find((o) => o.id === orgId)?.name;
  return <span className="truncate">{name ?? t("nav.panel")}</span>;
}

/**
 * Kerangka panel org: nama org + tautan ganti org, navigasi tab (scroll horizontal di mobile),
 * konten maks 72rem.
 */
export default function PanelLayout() {
  const orgId = useOrgId();
  return (
    <RequireAuth>
      <div>
        <div className="border-b border-border bg-card">
          <div className="mx-auto flex max-w-[72rem] flex-wrap items-center justify-between gap-2 px-4 pt-4 sm:px-6">
            <p className="flex min-w-0 items-center gap-2 font-bold">
              <BuildingsIcon aria-hidden="true" className="size-5 shrink-0 text-primary" />
              <OrgName orgId={orgId} />
            </p>
            <Link
              to="/panel"
              className="text-sm font-bold text-primary underline underline-offset-[3px]"
            >
              {pt("nav.switchOrg")}
            </Link>
          </div>
          <nav
            aria-label={pt("nav.label")}
            className="mx-auto max-w-[72rem] overflow-x-auto px-2 sm:px-4"
          >
            <ul className="flex gap-1">
              {items.map((item) => (
                <li key={item.sub} className="shrink-0">
                  <NavLink
                    to={panelPath(orgId, item.sub)}
                    end={item.end}
                    className={({ isActive }) =>
                      cn(
                        "inline-flex min-h-12 items-center gap-2 border-b-2 px-3 text-sm font-bold",
                        isActive
                          ? "border-primary text-primary"
                          : "border-transparent text-foreground hover:bg-accent",
                      )
                    }
                  >
                    <item.icon aria-hidden="true" className="size-5" />
                    {item.label}
                  </NavLink>
                </li>
              ))}
            </ul>
          </nav>
        </div>
        <div className="mx-auto w-full max-w-[72rem] px-4 py-8 sm:px-6">
          <Suspense fallback={<PageLoading />}>
            <Outlet />
          </Suspense>
        </div>
      </div>
    </RequireAuth>
  );
}
