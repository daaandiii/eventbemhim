import { ListIcon } from "@phosphor-icons/react";
import { useCallback, useEffect, useRef, useState } from "react";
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
 * tablet sempit, jadi disediakan lewat <details> (tetap berfungsi tanpa JS). Perilaku tambahan:
 * aria-expanded di tombol menu mengikuti keadaan buka/tutup; Escape menutup dan mengembalikan
 * fokus ke tombol menu; memilih item juga menutup dan mengembalikan fokus ke tombol menu (bila
 * rute berganti, fokus lalu dipindah ke h1 halaman baru oleh useFocusHeadingOnNavigate); pindah
 * rute dengan cara lain, ketuk di luar menu, atau Tab keluar dari menu menutupnya tanpa merebut
 * fokus, sehingga menu yang mengambang tidak menutupi elemen yang sedang difokus.
 */
function MobileMenu({ hasPanel, isAdmin }: { hasPanel: boolean; isAdmin: boolean }) {
  const detailsRef = useRef<HTMLDetailsElement>(null);
  const summaryRef = useRef<HTMLElement>(null);
  const [open, setOpen] = useState(false);
  const { pathname } = useLocation();

  /** Tutup tanpa memindahkan fokus; state ikut lewat event toggle. */
  const close = useCallback(() => {
    if (detailsRef.current?.open) detailsRef.current.open = false;
  }, []);
  /** Tutup lalu kembalikan fokus ke tombol menu agar fokus tidak hilang ke body. */
  const closeToButton = useCallback(() => {
    close();
    summaryRef.current?.focus();
  }, [close]);

  // Setiap pergantian rute (tautan menu, tombol kembali peramban, tautan lain) menutup menu.
  const lastPathname = useRef(pathname);
  useEffect(() => {
    if (lastPathname.current === pathname) return;
    lastPathname.current = pathname;
    close();
  }, [pathname, close]);

  // Selama terbuka: Escape menutup (fokus kembali ke tombol menu), ketuk di luar menu menutup.
  useEffect(() => {
    if (!open) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      const active = document.activeElement;
      const focusInside =
        !active || active === document.body || detailsRef.current?.contains(active);
      event.preventDefault();
      if (focusInside) closeToButton();
      else close();
    };
    const onPointerDown = (event: PointerEvent) => {
      if (!detailsRef.current?.contains(event.target as Node)) close();
    };
    document.addEventListener("keydown", onKeyDown);
    document.addEventListener("pointerdown", onPointerDown);
    return () => {
      document.removeEventListener("keydown", onKeyDown);
      document.removeEventListener("pointerdown", onPointerDown);
    };
  }, [open, close, closeToButton]);

  const item =
    "flex min-h-11 w-full items-center rounded-md px-3 text-left text-[15px] font-semibold text-foreground hover:bg-muted";
  return (
    <li className="relative md:hidden">
      <details
        ref={detailsRef}
        onToggle={(event) => setOpen(event.currentTarget.open)}
        onBlur={(event) => {
          // Fokus pindah ke elemen lain di luar menu (Tab, Shift+Tab). relatedTarget null = klik
          // area tak terfokus atau jendela kehilangan fokus; itu ditangani pointerdown.
          const next = event.relatedTarget;
          if (next instanceof Node && !event.currentTarget.contains(next)) close();
        }}
      >
        {/* biome-ignore lint/a11y/useAriaPropsSupportedByRole: ARIA in HTML mengizinkan atribut peran button (termasuk aria-expanded) pada summary milik details; axe memetakannya ke button. Dipasang eksplisit agar keadaan buka/tutup terbaca di semua pembaca layar. */}
        <summary
          ref={summaryRef}
          aria-label={t("nav.more")}
          aria-expanded={open}
          className={cn(
            navClass({ isActive: false }),
            "min-w-11 cursor-pointer list-none justify-center [&::-webkit-details-marker]:hidden",
            open && "bg-white/12",
          )}
        >
          <ListIcon aria-hidden="true" weight="bold" className="size-6" />
        </summary>
        <ul className="surface-default absolute top-full right-0 z-50 mt-2 flex w-56 flex-col gap-0.5 rounded-2xl bg-card p-1.5 text-card-foreground shadow-overlay">
          {hasPanel ? (
            <li>
              <NavLink to="/panel" onClick={closeToButton} className={item}>
                {t("nav.panel")}
              </NavLink>
            </li>
          ) : null}
          {isAdmin ? (
            <li>
              <NavLink to="/admin" onClick={closeToButton} className={item}>
                {t("nav.admin")}
              </NavLink>
            </li>
          ) : null}
          <li>
            <button
              type="button"
              className={item}
              onClick={() => {
                closeToButton();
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
      {/* flex-wrap + nav ml-auto: pada ukuran teks bawaan tetap satu baris; bila pengguna
          memperbesar teks atau jarak huruf (WCAG 1.4.4, 1.4.12), navigasi turun ke baris kedua
          alih-alih meluber dan memaksa gulir horizontal. */}
      <div className="mx-auto flex min-h-16 w-full max-w-[72rem] flex-wrap items-center justify-between gap-2 px-4 py-2 sm:px-6 md:min-h-[76px] lg:px-8">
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
        <nav aria-label={t("nav.main")} className="ml-auto">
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
        {/* Empat tautan baru muat sebaris dengan logo mulai lg; di bawahnya tautan di bawah logo
            agar tagline tidak terlipat dan tautan tidak menumpuk rata kanan. */}
        <div className="flex flex-col gap-4 pt-7 pb-4 lg:flex-row lg:items-center lg:justify-between">
          <div className="flex min-w-0 items-center gap-3.5">
            <Logo size={38} tile />
            <div className="min-w-0">
              <Wordmark tone="inverse" className="text-xl" />
              <p className="mt-1 text-sm text-ink-muted">{t("home.title")}</p>
            </div>
          </div>
          <ul className="flex flex-wrap gap-x-6 lg:justify-end">
            <li>
              <Link to="/privasi" className={link}>
                {t("footer.privacy")}
              </Link>
            </li>
            <li>
              <Link to="/syarat" className={link}>
                {t("footer.terms")}
              </Link>
            </li>
            <li>
              <Link to="/kebijakan-refund" className={link}>
                {t("footer.refundPolicy")}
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

/**
 * Gulir ke dan fokus elemen target hash (mis. /privasi#prototipe). Elemen yang tidak bisa
 * difokus diberi tabindex=-1. false bila hash kosong atau target belum ada di DOM.
 */
export function focusHashTarget(hash: string): boolean {
  if (!hash || hash === "#") return false;
  let id: string;
  try {
    id = decodeURIComponent(hash.slice(1));
  } catch {
    return false;
  }
  const el = id ? document.getElementById(id) : null;
  if (!el) return false;
  if (!el.matches("a[href], button, input, select, textarea, [tabindex]")) {
    el.setAttribute("tabindex", "-1");
  }
  el.focus({ preventScroll: true });
  el.scrollIntoView?.({ block: "start" });
  return true;
}

/**
 * Saat ganti rute, fokus pindah ke h1 halaman baru (PLAN §7). Muatan pertama tidak dipindah.
 * Bila alamat punya hash (termasuk muatan pertama dan ganti hash di halaman yang sama), target
 * hash yang digulir dan difokus, bukan h1. Konten bisa tiba belakangan (chunk lazy, data), jadi
 * dicoba beberapa kali; target hash yang tidak pernah muncul jatuh ke h1.
 */
export function useFocusHeadingOnNavigate(): void {
  const { pathname, hash } = useLocation();
  const previous = useRef<{ pathname: string; hash: string } | null>(null);
  useEffect(() => {
    const prev = previous.current;
    previous.current = { pathname, hash };
    if (prev === null) {
      if (!hash) return;
    } else if (prev.pathname === pathname && prev.hash === hash) {
      return;
    }
    const firstLoad = prev === null;
    let tries = 0;
    let handle = 0;
    const focusH1 = (): boolean => {
      const h1 = document.querySelector<HTMLHeadingElement>("main h1");
      if (!h1) return false;
      h1.focus({ preventScroll: false });
      return true;
    };
    const attempt = () => {
      if (hash ? focusHashTarget(hash) : focusH1()) return;
      if (tries++ < 40) {
        handle = window.setTimeout(attempt, 50);
        return;
      }
      // Target hash tidak ditemukan: perilaku biasa (h1), kecuali muatan pertama.
      if (hash && !firstLoad) focusH1();
    };
    attempt();
    return () => window.clearTimeout(handle);
  }, [pathname, hash]);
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
      <SandboxBanner />
      <SiteHeader />
      <main id="konten" className="flex-1">
        <Outlet />
      </main>
      <SiteFooter />
      <Toaster />
    </div>
  );
}
