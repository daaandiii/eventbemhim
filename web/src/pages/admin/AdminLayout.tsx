import {
  BuildingsIcon,
  type Icon,
  PlugsConnectedIcon,
  ShieldCheckIcon,
  UsersThreeIcon,
} from "@phosphor-icons/react";
import { Suspense } from "react";
import { Link, Navigate, NavLink, Outlet, useLocation } from "react-router";
import { useAuth } from "@/auth/store";
import { PageHeading } from "@/components/PageHeading";
import { PageLoading } from "@/components/PageLoading";
import { buttonVariants } from "@/components/ui/button";
import { t } from "@/copy/id";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";

const items: { to: string; label: string; icon: Icon }[] = [
  { to: "/admin/pengguna", label: t("nav.admin.users"), icon: UsersThreeIcon },
  { to: "/admin/penyelenggara", label: t("nav.admin.orgs"), icon: BuildingsIcon },
  { to: "/admin/integrasi", label: t("nav.admin.integration"), icon: PlugsConnectedIcon },
  { to: "/admin/audit", label: t("nav.admin.auditVerify"), icon: ShieldCheckIcon },
];

function Forbidden() {
  usePageTitle(t("admin.forbidden.title"));
  return (
    <div className="mx-auto flex w-full max-w-[48rem] flex-col items-start gap-4 px-4 py-12 sm:px-6">
      <PageHeading>{t("admin.forbidden.title")}</PageHeading>
      <p className="max-w-[68ch] text-base text-muted-foreground">{t("admin.forbidden.body")}</p>
      <Link to="/" className={buttonVariants({ variant: "outline" })}>
        {t("btn.home")}
      </Link>
    </div>
  );
}

/**
 * Kerangka /admin (PLAN §7): hanya admin efektif (`is_admin` dari /me = role admin dan email di
 * ADMIN_EMAILS). Server tetap memeriksa ulang setiap permintaan (403).
 */
export default function AdminLayout() {
  const { status, user } = useAuth();
  const location = useLocation();
  if (status === "unknown") return <PageLoading />;
  if (status === "anonymous") {
    const next = `${location.pathname}${location.search}`;
    return <Navigate to={`/login?next=${encodeURIComponent(next)}`} replace />;
  }
  // Hanya admin efektif; role "admin" tanpa email di ADMIN_EMAILS tetap ditolak server (403).
  const isAdmin = user?.is_admin === true;
  if (!isAdmin) return <Forbidden />;
  return (
    <div className="mx-auto flex w-full max-w-[80rem] flex-col gap-6 px-4 py-6 sm:px-6 md:flex-row md:gap-8 md:py-8">
      <nav aria-label={t("admin.nav.label")} className="md:w-56 md:shrink-0">
        <ul className="flex gap-1 overflow-x-auto md:flex-col">
          {items.map((item) => (
            <li key={item.to} className="shrink-0">
              <NavLink
                to={item.to}
                className={({ isActive }) =>
                  cn(
                    "inline-flex min-h-11 w-full items-center gap-2 rounded-md px-3 text-sm font-bold",
                    isActive ? "bg-accent text-primary" : "text-foreground hover:bg-muted",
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
      <div className="min-w-0 flex-1">
        <Suspense fallback={<PageLoading />}>
          <Outlet />
        </Suspense>
      </div>
    </div>
  );
}
