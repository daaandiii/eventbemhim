import {
  BellIcon,
  CertificateIcon,
  type Icon,
  ListChecksIcon,
  TicketIcon,
  UserIcon,
} from "@phosphor-icons/react";
import { Suspense } from "react";
import { Navigate, NavLink, Outlet, useLocation } from "react-router";
import { useLiveInvalidation } from "@/api/sse";
import { useAuth } from "@/auth/store";
import { PageLoading } from "@/components/PageLoading";
import { t } from "@/copy/id";
import { cn } from "@/lib/utils";

const items: { to: string; label: string; icon: Icon; end?: boolean }[] = [
  { to: "/app", label: t("nav.app.registrations"), icon: ListChecksIcon, end: true },
  { to: "/app/tiket", label: t("nav.app.tickets"), icon: TicketIcon },
  { to: "/app/sertifikat", label: t("nav.app.certificates"), icon: CertificateIcon },
  { to: "/app/aktivitas", label: t("nav.app.activity"), icon: BellIcon },
  { to: "/app/profil", label: t("nav.app.profile"), icon: UserIcon },
];

/**
 * Kerangka peserta (MASTER §10): tab di bawah header (md+), bottom nav 5 item di mobile,
 * konten maks 48rem. Tamu dialihkan ke /login?next=.
 */
export default function AppLayout() {
  const { status } = useAuth();
  const location = useLocation();
  // SSE hanya mempercepat; polling di halaman tetap jalur utama (PLAN §4g).
  useLiveInvalidation();
  if (status === "unknown") return <PageLoading />;
  if (status === "anonymous") {
    const next = `${location.pathname}${location.search}`;
    return <Navigate to={`/login?next=${encodeURIComponent(next)}`} replace />;
  }
  return (
    <div className="pb-24 md:pb-0">
      <nav
        aria-label={t("nav.app.label")}
        className="hidden border-b border-border bg-card md:block"
      >
        <ul className="mx-auto flex max-w-[48rem] gap-1 px-4 sm:px-6">
          {items.map((item) => (
            <li key={item.to}>
              <NavLink
                to={item.to}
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
      <div className="mx-auto w-full max-w-[48rem] px-4 py-8 sm:px-6">
        <Suspense fallback={<PageLoading />}>
          <Outlet />
        </Suspense>
      </div>
      <nav
        aria-label={t("nav.app.label")}
        className="fixed inset-x-0 bottom-0 z-40 border-t border-border bg-card pb-[env(safe-area-inset-bottom)] md:hidden"
      >
        <ul className="grid h-14 grid-cols-5">
          {items.map((item) => (
            <li key={item.to}>
              <NavLink
                to={item.to}
                end={item.end}
                className={({ isActive }) =>
                  cn(
                    "flex h-full flex-col items-center justify-center gap-0.5 text-[13px] leading-[18px]",
                    isActive ? "font-bold text-primary" : "text-muted-foreground",
                  )
                }
              >
                {({ isActive }) => (
                  <>
                    <item.icon
                      aria-hidden="true"
                      weight={isActive ? "fill" : "regular"}
                      className="size-6"
                    />
                    {item.label}
                  </>
                )}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
    </div>
  );
}
