import {
  ArrowsLeftRightIcon,
  ArrowUUpLeftIcon,
  BuildingsIcon,
  CalendarIcon,
  ChartBarIcon,
  GearSixIcon,
  type Icon,
  ListChecksIcon,
  ListMagnifyingGlassIcon,
  WalletIcon,
} from "@phosphor-icons/react";
import { Suspense } from "react";
import { Link, NavLink, Outlet } from "react-router";
import { PageLoading } from "@/components/PageLoading";
import { buttonVariants } from "@/components/ui/button";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import { useAdminOrgs, usePanelMe } from "@/features/panel/api";
import { pillNavClass } from "@/features/panel/ui";
import { panelPath, RequireAuth, useOrgId } from "@/pages/panel/guard";

type NavItem = { sub: string; label: string; icon: Icon; end?: boolean };

const items: NavItem[] = [
  { sub: "", label: pt("nav.overview"), icon: ChartBarIcon, end: true },
  { sub: "events", label: pt("nav.events"), icon: CalendarIcon },
  { sub: "dana", label: pt("nav.funds"), icon: WalletIcon },
  { sub: "refund", label: t("nav.panel.refundCases"), icon: ArrowUUpLeftIcon },
  { sub: "tinjauan-pembayaran", label: pt("nav.paymentReview"), icon: ListChecksIcon },
  { sub: "audit", label: pt("nav.audit"), icon: ListMagnifyingGlassIcon },
  { sub: "pengaturan", label: pt("nav.settings"), icon: GearSixIcon },
];

/** Nama org dari keanggotaan; admin tanpa keanggotaan memakai daftar org admin. */
function OrgName({ orgId }: { orgId: string }) {
  const me = usePanelMe();
  const m = me.data?.memberships?.find((x) => x.org_id === orgId);
  const adminOrgs = useAdminOrgs(Boolean(me.data?.is_admin) && !m);
  const name = m?.org_name ?? adminOrgs.data?.items.find((o) => o.id === orgId)?.name;
  if (!name) {
    // Selagi memuat: bilah tint statis setinggi nama agar tata letak tidak bergeser.
    return me.isPending || adminOrgs.isFetching ? (
      <span aria-hidden="true" className="block h-6 w-40 rounded-md bg-muted" />
    ) : null;
  }
  return <span className="block truncate">{name}</span>;
}

/**
 * Kerangka panel org: identitas (ubin teal + nama org) dengan tautan ganti org, navigasi pil
 * (scroll horizontal di HP), konten maks 72rem.
 */
export default function PanelLayout() {
  const orgId = useOrgId();
  return (
    <RequireAuth>
      <div className="mx-auto w-full max-w-[72rem] px-4 pt-6 sm:px-6 md:pt-8 lg:px-8">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 items-center gap-3">
            <span
              aria-hidden="true"
              className="inline-flex size-12 shrink-0 items-center justify-center rounded-md bg-primary text-primary-foreground"
            >
              <BuildingsIcon weight="bold" className="size-6" />
            </span>
            <div className="min-w-0">
              <p className="text-[13px] leading-5 font-bold text-primary">{t("nav.panel")}</p>
              <div className="font-display text-lg leading-6 font-extrabold tracking-[-0.01em]">
                <OrgName orgId={orgId} />
              </div>
            </div>
          </div>
          <Link to="/panel" className={buttonVariants({ variant: "secondary", size: "sm" })}>
            <ArrowsLeftRightIcon aria-hidden="true" weight="bold" />
            {pt("nav.switchOrg")}
          </Link>
        </div>
        {/* Padding vertikal memberi ruang cincin fokus di dalam wadah scroll horizontal. */}
        <nav
          aria-label={pt("nav.label")}
          className="-mx-4 mt-5 overflow-x-auto px-4 pt-1 pb-2 sm:-mx-6 sm:px-6 lg:mx-0 lg:overflow-visible lg:px-0"
        >
          <ul className="flex w-max gap-2">
            {items.map((item) => (
              <li key={item.sub} className="shrink-0">
                <NavLink to={panelPath(orgId, item.sub)} end={item.end} className={pillNavClass}>
                  <item.icon aria-hidden="true" weight="bold" />
                  {item.label}
                </NavLink>
              </li>
            ))}
          </ul>
        </nav>
      </div>
      <div className="mx-auto w-full max-w-[72rem] px-4 pt-6 pb-12 sm:px-6 md:pt-8 lg:px-8">
        <Suspense fallback={<PageLoading />}>
          <Outlet />
        </Suspense>
      </div>
    </RequireAuth>
  );
}
