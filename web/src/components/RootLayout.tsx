import { ListIcon } from "@phosphor-icons/react";
import { useEffect, useRef } from "react";
import { Link, NavLink, Outlet, useLocation } from "react-router";
import { logout, useAuth } from "@/auth/store";
import { Logo, Wordmark } from "@/components/Logo";
import { SandboxBanner } from "@/components/SandboxBanner";
import { Toaster } from "@/components/ui/toast";
import { config } from "@/config";
import { t } from "@/copy/id";
import { cn } from "@/lib/utils";

/** Tautan navigasi di header teal: teks putih, pil; aktif = latar terang + garis bawah lime. */
function navClass({ isActive }: { isActive: boolean }): string {
  return cn(
    "inline-flex min-h-11 items-center rounded-full px-2 text-sm font-semibold whitespace-nowrap text-primary-foreground transition-colors hover:bg-white/12 sm:px-2.5 md:px-3.5 md:text-[15px]",
    isActive && "bg-white/12 underline decoration-spark decoration-2 underline-offset-[6px]",
  );
}

/**
 * Menu ringkas di bawah md: Panel, Admin, dan Keluar disembunyikan dari baris header di HP dan
 * tablet sempit, jadi disediakan lewat <details> (aksesibel bawaan, tanpa JS tambahan).
 * Tertutup saat dipilih.
 */
function MobileMenu({ hasPanel, isAdmin }: { hasPanel: boolean; isAdmin: boolean }) {
  const ref = useRef<HTMLDetailsElement>(null);
  const close = () => {
    if (ref.current) ref.current.open = false;
  };
  const item =
    "flex min-h-11 w-full items-center rounded-md px-3 text-left text-[15px] font-semibold text-foreground hover:bg-muted";
  return (
    <li className="relative md:hidden">
      <details ref={ref}>
        <summary
          aria-label={t("nav.more")}
          className={cn(
            navClass({ isActive: false }),
            "min-w-11 cursor-pointer list-none justify-center [&::-webkit-details-marker]:hidden",
          )}
        >
          <ListIcon aria-hidden="true" weight="bold" className="size-6" />
        </summary>
        <ul className="surface-default absolute top-full right-0 z-50 mt-2 flex w-56 flex-col gap-0.5 rounded-2xl bg-card p-1.5 text-card-foreground shadow-overlay">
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

/** Header teal arah B: ubin logo putih, wordmark (BEMHIM lime), navigasi pil putih. */
function SiteHeader() {
  const { status, user } = useAuth();
  const authed = status === "authenticated";
  const hasPanel = Boolean(user?.memberships?.length);
  return (
    <header className="surface-inverse bg-primary text-primary-foreground">
      <div className="mx-auto flex min-h-16 w-full max-w-[72rem] items-center justify-between gap-2 px-4 py-2 sm:px-6 md:min-h-[76px] lg:px-8">
        <Link
          to="/"
          className="flex min-h-11 min-w-11 shrink-0 items-center gap-2.5 rounded-lg sm:gap-3"
        >
          <Logo size={34} tile className="max-sm:p-1" />
          {/* Di HP sangat sempit wordmark hanya untuk pembaca layar agar navigasi tidak meluber. */}
          <Wordmark
            tone="inverse"
            className={cn(
              "text-[17px] sm:text-xl md:text-[23px]",
              authed ? "max-[399px]:sr-only" : "max-[359px]:sr-only",
            )}
          />
        </Link>
        <nav aria-label={t("nav.main")}>
          <ul className="flex items-center gap-0.5 md:gap-1">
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
                  <li className="hidden md:block">
                    <NavLink to="/panel" className={navClass}>
                      {t("nav.panel")}
                    </NavLink>
                  </li>
                ) : null}
                {user?.is_admin ? (
                  <li className="hidden md:block">
                    <NavLink to="/admin" className={navClass}>
                      {t("nav.admin")}
                    </NavLink>
                  </li>
                ) : null}
                <li className="hidden md:block">
                  <button
                    type="button"
                    onClick={() => void logout()}
                    className={cn(navClass({ isActive: false }), "md:ml-1")}
                  >
                    {t("nav.logout")}
                  </button>
                </li>
                <MobileMenu hasPanel={hasPanel} isAdmin={user?.is_admin === true} />
              </>
            ) : (
              <li>
                <NavLink
                  to="/login"
                  className={({ isActive }) =>
                    cn(
                      "ml-1 inline-flex h-11 items-center rounded-full border-2 border-white px-4 text-sm font-bold whitespace-nowrap text-white transition-colors hover:bg-white/12 sm:ml-2 sm:px-5 md:text-[15px]",
                      isActive && "bg-white text-primary-strong hover:bg-white",
                    )
                  }
                >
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

/** Footer ink arah B: logo, wordmark, tagline, tautan lime bergaris bawah, catatan pengendali data. */
function SiteFooter() {
  const link =
    "inline-flex min-h-11 items-center text-[15px] font-bold text-spark underline decoration-2 underline-offset-[5px] hover:text-white";
  return (
    <footer className="surface-inverse mt-auto bg-ink pb-[env(safe-area-inset-bottom)] text-ink-foreground">
      <div className="mx-auto w-full max-w-[72rem] px-4 sm:px-6 lg:px-8">
        <div className="flex flex-col gap-4 pt-7 pb-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex min-w-0 items-center gap-3.5">
            <Logo size={38} tile />
            <div className="min-w-0">
              <Wordmark tone="inverse" className="text-xl" />
              <p className="mt-1 text-sm text-ink-muted">{t("home.title")}</p>
            </div>
          </div>
          <ul className="flex flex-wrap gap-x-6">
            <li>
              <Link to="/privasi" className={link}>
                {t("footer.privacy")}
              </Link>
            </li>
            <li>
              <Link to="/privasi#prototipe" className={link}>
                {t("footer.about")}
              </Link>
            </li>
          </ul>
        </div>
        <div className="border-t border-white/15 pt-4 pb-6 text-[13px] leading-5 text-ink-subtle">
          <p>{t("footer.controller", { PDP_CONTROLLER_NAME: config.pdpControllerName })}</p>
        </div>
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
        className="sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-4 focus:z-50 focus:inline-flex focus:min-h-11 focus:items-center focus:rounded-full focus:bg-spark focus:px-5 focus:font-extrabold focus:text-spark-foreground focus:outline-2 focus:outline-offset-2 focus:outline-white"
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
