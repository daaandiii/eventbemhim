import { ListIcon } from "@phosphor-icons/react";
import { useEffect, useRef } from "react";
import { Link, NavLink, Outlet, useLocation } from "react-router";
import { logout, useAuth } from "@/auth/store";
import { Logo } from "@/components/Logo";
import { SandboxBanner } from "@/components/SandboxBanner";
import { Toaster } from "@/components/ui/toast";
import { config } from "@/config";
import { t } from "@/copy/id";
import { cn } from "@/lib/utils";

function navClass({ isActive }: { isActive: boolean }): string {
  return cn(
    "inline-flex min-h-11 items-center rounded-md px-2 text-sm font-bold whitespace-nowrap transition-colors hover:bg-accent sm:px-3",
    isActive ? "text-primary underline underline-offset-4" : "text-foreground",
  );
}

/**
 * Menu ringkas di bawah sm: Panel, Admin, dan Keluar disembunyikan dari baris header di HP,
 * jadi disediakan lewat <details> (aksesibel bawaan, tanpa JS tambahan). Tertutup saat dipilih.
 */
function MobileMenu({ hasPanel, isAdmin }: { hasPanel: boolean; isAdmin: boolean }) {
  const ref = useRef<HTMLDetailsElement>(null);
  const close = () => {
    if (ref.current) ref.current.open = false;
  };
  const item =
    "flex min-h-11 w-full items-center rounded-md px-3 text-left text-sm font-bold text-foreground hover:bg-accent";
  return (
    <li className="relative sm:hidden">
      <details ref={ref}>
        <summary
          aria-label={t("nav.more")}
          className={cn(
            navClass({ isActive: false }),
            "cursor-pointer list-none [&::-webkit-details-marker]:hidden",
          )}
        >
          <ListIcon aria-hidden="true" weight="bold" className="size-5" />
        </summary>
        <ul className="absolute top-full right-0 z-50 mt-2 flex w-52 flex-col rounded-lg border border-border bg-card p-1 shadow-(--shadow-3)">
          {hasPanel ? (
            <li>
              <NavLink to="/panel" onClick={close} className={item}>
                {t("nav.panel")}
              </NavLink>
            </li>
          ) : null}
          {isAdmin ? (
            <li>
              <NavLink to="/admin" onClick={close} className={item}>
                {t("nav.admin")}
              </NavLink>
            </li>
          ) : null}
          <li>
            <button
              type="button"
              className={item}
              onClick={() => {
                close();
                void logout();
              }}
            >
              {t("nav.logout")}
            </button>
          </li>
        </ul>
      </details>
    </li>
  );
}

function SiteHeader() {
  const { status, user } = useAuth();
  const authed = status === "authenticated";
  const hasPanel = Boolean(user?.memberships?.length);
  return (
    <header className="border-b border-border bg-card">
      <div className="mx-auto flex h-14 w-full max-w-[72rem] items-center justify-between gap-2 px-4 sm:px-6 md:h-16 lg:px-8">
        <Link to="/" className="flex min-h-11 shrink-0 items-center gap-2 rounded-md">
          <Logo size={32} />
          <span className="font-display text-lg font-bold text-foreground">EventBEMHIM</span>
        </Link>
        <nav aria-label={t("nav.main")}>
          <ul className="flex items-center gap-0.5 sm:gap-1">
            <li>
              <NavLink to="/events" className={navClass}>
                {t("nav.events")}
              </NavLink>
            </li>
            {authed ? (
              <>
                <li>
                  <NavLink to="/app" className={navClass}>
                    {t("nav.myTickets")}
                  </NavLink>
                </li>
                {hasPanel ? (
                  <li className="hidden sm:block">
                    <NavLink to="/panel" className={navClass}>
                      {t("nav.panel")}
                    </NavLink>
                  </li>
                ) : null}
                {user?.is_admin ? (
                  <li className="hidden sm:block">
                    <NavLink to="/admin" className={navClass}>
                      {t("nav.admin")}
                    </NavLink>
                  </li>
                ) : null}
                <li className="hidden sm:block">
                  <button
                    type="button"
                    onClick={() => void logout()}
                    className={navClass({ isActive: false })}
                  >
                    {t("nav.logout")}
                  </button>
                </li>
                <MobileMenu hasPanel={hasPanel} isAdmin={user?.is_admin === true} />
              </>
            ) : (
              <li>
                <NavLink to="/login" className={navClass}>
                  {t("nav.login")}
                </NavLink>
              </li>
            )}
          </ul>
        </nav>
      </div>
    </header>
  );
}

function SiteFooter() {
  return (
    <footer className="mt-auto border-t border-border bg-card pb-[env(safe-area-inset-bottom)]">
      <div className="mx-auto flex w-full max-w-[72rem] flex-col gap-3 px-4 py-6 text-sm text-muted-foreground sm:flex-row sm:items-center sm:justify-between sm:px-6 lg:px-8">
        <p>{t("footer.controller", { PDP_CONTROLLER_NAME: config.pdpControllerName })}</p>
        <ul className="flex flex-wrap gap-x-4">
          <li>
            <Link
              to="/privasi"
              className="inline-flex min-h-11 items-center font-bold text-primary underline underline-offset-4"
            >
              {t("footer.privacy")}
            </Link>
          </li>
          <li>
            <Link
              to="/privasi#prototipe"
              className="inline-flex min-h-11 items-center font-bold text-primary underline underline-offset-4"
            >
              {t("footer.about")}
            </Link>
          </li>
        </ul>
      </div>
    </footer>
  );
}

/** Saat ganti rute, fokus pindah ke h1 halaman baru (PLAN §7). Muatan pertama tidak dipindah. */
export function useFocusHeadingOnNavigate(): void {
  const { pathname } = useLocation();
  const previous = useRef(pathname);
  useEffect(() => {
    if (previous.current === pathname) return;
    previous.current = pathname;
    // h1 mungkin baru muncul setelah chunk lazy/data termuat; coba beberapa frame.
    let tries = 0;
    let handle = 0;
    const focus = () => {
      const h1 = document.querySelector<HTMLHeadingElement>("main h1");
      if (h1) {
        h1.focus({ preventScroll: false });
        return;
      }
      if (tries++ < 20) handle = window.setTimeout(focus, 50);
    };
    focus();
    return () => window.clearTimeout(handle);
  }, [pathname]);
}

export function RootLayout() {
  useFocusHeadingOnNavigate();
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <a
        href="#konten"
        className="sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-4 focus:z-50 focus:rounded-md focus:bg-primary focus:px-4 focus:py-2 focus:text-primary-foreground"
      >
        {t("nav.skip")}
      </a>
      {config.certOfficial ? null : <SandboxBanner />}
      <SiteHeader />
      <main id="konten" className="flex-1">
        <Outlet />
      </main>
      <SiteFooter />
      <Toaster />
    </div>
  );
}
