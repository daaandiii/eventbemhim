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
import { pillNavClass } from "@/features/panel/ui";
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
      <span
        aria-hidden="true"
        className="inline-flex size-14 items-center justify-center rounded-lg bg-muted text-primary"
      >
        <ShieldCheckIcon weight="bold" className="size-7" />
      </span>
      <PageHeading>{t("admin.forbidden.title")}</PageHeading>
      <p className="max-w-[68ch] text-base text-muted-foreground">{t("admin.forbidden.body")}</p>
      <Link to="/" className={buttonVariants({ variant: "secondary" })}>
        {t("btn.home")}
      </Link>
    </div>
  );
}

/**
 * Kerangka /admin (PLAN §7): hanya admin efektif (`is_admin` dari /me = role admin dan email di
 * ADMIN_EMAILS). Server tetap memeriksa ulang setiap permintaan (403). Navigasi pil: baris
 * geser horizontal di HP, kolom di md ke atas.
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
    <div className="mx-auto flex w-full max-w-[80rem] flex-col gap-6 px-4 pt-6 pb-12 sm:px-6 md:flex-row md:gap-10 md:pt-10 lg:px-8">
      <div className="flex flex-col gap-4 md:sticky md:top-6 md:w-60 md:shrink-0 md:self-start">
        <div className="flex items-center gap-3">
          <span
            aria-hidden="true"
            className="inline-flex size-12 shrink-0 items-center justify-center rounded-md bg-ink text-spark"
          >
            <ShieldCheckIcon weight="bold" className="size-6" />
          </span>
          <span className="font-display text-xl leading-6 font-extrabold tracking-[-0.015em]">
            {t("nav.admin")}
          </span>
        </div>
        {/* Padding memberi ruang cincin fokus di dalam wadah scroll horizontal (HP). */}
        <nav
          aria-label={t("admin.nav.label")}
          className="-mx-4 overflow-x-auto px-4 pt-1 pb-2 sm:-mx-6 sm:px-6 md:mx-0 md:overflow-visible md:p-0"
        >
          <ul className="flex w-max gap-2 md:w-full md:flex-col md:gap-1.5">
            {items.map((item) => (
              <li key={item.to} className="shrink-0">
                <NavLink
                  to={item.to}
                  className={(state) => cn(pillNavClass(state), "md:flex md:w-full")}
                >
                  <item.icon aria-hidden="true" weight="bold" />
                  {item.label}
                </NavLink>
              </li>
            ))}
          </ul>
        </nav>
      </div>
      <div className="min-w-0 flex-1">
        <Suspense fallback={<PageLoading />}>
          <Outlet />
        </Suspense>
      </div>
    </div>
  );
}
