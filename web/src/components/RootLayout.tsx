import { useEffect, useRef } from "react";
import { Link, NavLink, Outlet, useLocation } from "react-router";
import { Logo } from "@/components/Logo";
import { SandboxBanner } from "@/components/SandboxBanner";

const navItems = [
  { to: "/events", label: "Event" },
  { to: "/login", label: "Masuk" },
] as const;

function navClass({ isActive }: { isActive: boolean }): string {
  const base =
    "inline-flex min-h-11 items-center rounded-md px-3 text-sm font-semibold transition-colors hover:bg-muted";
  return isActive ? `${base} text-primary underline underline-offset-4` : `${base} text-foreground`;
}

function SiteHeader() {
  return (
    <header className="border-b border-border bg-card">
      <div className="mx-auto flex w-full max-w-6xl items-center justify-between gap-4 px-4 py-3 sm:px-6">
        <Link to="/" className="flex min-h-11 items-center gap-3 rounded-md">
          <Logo size={40} />
          <span className="font-display text-lg font-extrabold tracking-tight text-primary">
            EventBEMHIM
          </span>
        </Link>
        <nav aria-label="Navigasi utama">
          <ul className="flex items-center gap-1">
            {navItems.map((item) => (
              <li key={item.to}>
                <NavLink to={item.to} className={navClass}>
                  {item.label}
                </NavLink>
              </li>
            ))}
          </ul>
        </nav>
      </div>
    </header>
  );
}

function SiteFooter() {
  return (
    <footer className="mt-auto border-t border-border bg-card">
      <div className="mx-auto flex w-full max-w-6xl flex-col gap-4 px-4 py-8 text-sm text-muted-foreground sm:flex-row sm:items-center sm:justify-between sm:px-6">
        <div className="flex items-center gap-3">
          <Logo size={32} />
          <p>
            EventBEMHIM, prototipe mata kuliah Arsitektur dan Integrasi Sistem, Kelompok 3, UNIPI.
          </p>
        </div>
        <Link
          to="/privasi"
          className="inline-flex min-h-11 items-center font-semibold text-primary underline underline-offset-4"
        >
          Kebijakan privasi
        </Link>
      </div>
    </footer>
  );
}

/** Saat ganti rute, fokus pindah ke h1 halaman baru (PLAN §7, aksesibilitas). */
function useFocusHeadingOnNavigate(): void {
  const { pathname } = useLocation();
  const previous = useRef(pathname);
  useEffect(() => {
    if (previous.current === pathname) return;
    previous.current = pathname;
    document.querySelector<HTMLHeadingElement>("main h1")?.focus();
  }, [pathname]);
}

export function RootLayout() {
  useFocusHeadingOnNavigate();
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <a
        href="#konten"
        className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50 focus:rounded-md focus:bg-primary focus:px-4 focus:py-2 focus:text-primary-foreground"
      >
        Lewati ke konten utama
      </a>
      <SandboxBanner />
      <SiteHeader />
      <main id="konten" className="flex-1">
        <Outlet />
      </main>
      <SiteFooter />
    </div>
  );
}
