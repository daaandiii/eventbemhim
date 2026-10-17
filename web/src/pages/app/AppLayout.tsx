import {
  BellIcon,
  CertificateIcon,
  type Icon,
  ListChecksIcon,
  TicketIcon,
  UserIcon,
} from "@phosphor-icons/react";
import { Suspense, useEffect } from "react";
import { Navigate, NavLink, Outlet, useLocation } from "react-router";
import { useLiveInvalidation } from "@/api/sse";
import { useAuth } from "@/auth/store";
import { PageLoading } from "@/components/PageLoading";
import { t } from "@/copy/id";
import { cn } from "@/lib/utils";
import { CONSENT_PATH, consentGateHref, needsConsent } from "@/pages/auth/returnTo";

/** Dipindah ke returnTo.ts agar dipakai juga oleh gerbang /panel; diekspor ulang di sini. */
export { needsConsent };

/**
 * Rute /app yang tetap terbuka saat persetujuan diminta: halaman persetujuan itu sendiri dan
 * Profil (keluar dan hapus akun tidak boleh terhalang). /privasi dan /syarat di luar /app.
 */
function consentExempt(pathname: string): boolean {
  return pathname === CONSENT_PATH || pathname.startsWith("/app/profil");
}

type NavItem = {
  to: string;
  label: string;
  icon: Icon;
  end?: boolean;
  /** Awalan rute anak yang ikut menyorot tab ini (tanpa aria-current, karena bukan halamannya). */
  section?: string;
};

const items: NavItem[] = [
  {
    to: "/app",
    label: t("nav.app.registrations"),
    icon: ListChecksIcon,
    end: true,
    section: "/app/pendaftaran/",
  },
  { to: "/app/tiket", label: t("nav.app.tickets"), icon: TicketIcon },
  { to: "/app/sertifikat", label: t("nav.app.certificates"), icon: CertificateIcon },
  { to: "/app/aktivitas", label: t("nav.app.activity"), icon: BellIcon },
  { to: "/app/profil", label: t("nav.app.profile"), icon: UserIcon },
];

/**
 * Ruang di akhir dokumen setinggi bilah bawah (HP saja) agar footer, termasuk catatan
 * pengendali data, tidak tertutup bilah fixed saat digulir sampai bawah.
 */
const BODY_NAV_SPACE = "max-md:pb-[calc(4rem+env(safe-area-inset-bottom))]";

/**
 * Kerangka peserta arah B (MASTER §10). md+: tab pil di pita teal yang menyambung header
 * (aktif = pil putih, teks teal tua, ikon terisi). HP: bilah bawah putih 5 item; aktif = ikon
 * ink di pil lime + label tebal ink, jadi keadaan tidak dibawa warna saja (NavLink juga memberi
 * aria-current="page"). Pita judul dan lebar konten (maks 48rem) diatur AppPage di tiap
 * halaman. Tamu dialihkan ke /login?next=. Akun yang belum menyetujui pemberitahuan privasi versi
 * berlaku (atau belum konfirmasi usia) dialihkan ke /app/persetujuan?return_to=.
 */
export default function AppLayout() {
  const { status, user } = useAuth();
  const location = useLocation();
  // SSE hanya mempercepat; polling di halaman tetap jalur utama (PLAN §4g).
  useLiveInvalidation();
  useEffect(() => {
    document.body.classList.add(BODY_NAV_SPACE);
    return () => document.body.classList.remove(BODY_NAV_SPACE);
  }, []);
  if (status === "unknown") return <PageLoading />;
  if (status === "anonymous") {
    const next = `${location.pathname}${location.search}`;
    return <Navigate to={`/login?next=${encodeURIComponent(next)}`} replace />;
  }
  if (needsConsent(user) && !consentExempt(location.pathname)) {
    const here = `${location.pathname}${location.search}${location.hash}`;
    return <Navigate to={consentGateHref(here)} replace />;
  }
  const lit = (item: NavItem, isActive: boolean) =>
    isActive || Boolean(item.section && location.pathname.startsWith(item.section));
  return (
    <div className="pb-12 md:pb-16">
      <nav
        aria-label={t("nav.app.label")}
        className="surface-inverse hidden border-t border-white/15 bg-primary text-primary-foreground md:block"
      >
        <ul className="mx-auto flex w-full max-w-[48rem] flex-wrap gap-1.5 px-6 pt-3">
          {items.map((item) => (
            <li key={item.to}>
              <NavLink
                to={item.to}
                end={item.end}
                className={({ isActive }) =>
                  cn(
                    "inline-flex min-h-11 items-center gap-2 rounded-full px-4 text-sm font-bold transition-colors duration-150",
                    lit(item, isActive)
                      ? "bg-card text-primary-strong"
                      : "text-primary-foreground hover:bg-white/12",
                  )
                }
              >
                {({ isActive }) => (
                  <>
                    <item.icon
                      aria-hidden="true"
                      weight={lit(item, isActive) ? "fill" : "bold"}
                      className="size-5"
                    />
                    {item.label}
                  </>
                )}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <Suspense fallback={<PageLoading />}>
        <Outlet />
      </Suspense>
      <nav
        aria-label={t("nav.app.label")}
        className="fixed inset-x-0 bottom-0 z-40 bg-card pb-[env(safe-area-inset-bottom)] shadow-[0_-1px_0_var(--color-border),0_-10px_28px_rgb(15_42_34/0.08)] md:hidden"
      >
        {/* flex-1 tanpa min-w-0: label terpanjang (Pendaftaran) mendapat ruang lebih, tetap satu baris di 320px. */}
        <ul className="flex h-16 px-1">
          {items.map((item) => (
            <li key={item.to} className="flex flex-1">
              <NavLink
                to={item.to}
                end={item.end}
                className={({ isActive }) =>
                  cn(
                    "flex w-full flex-col items-center justify-center gap-1 rounded-2xl text-xs leading-4 whitespace-nowrap",
                    lit(item, isActive)
                      ? "font-extrabold text-foreground"
                      : "font-semibold text-muted-foreground",
                  )
                }
              >
                {({ isActive }) => (
                  <>
                    <span
                      aria-hidden="true"
                      className={cn(
                        "inline-flex h-7 w-12 items-center justify-center rounded-full transition-colors duration-150",
                        lit(item, isActive) && "bg-spark text-spark-foreground",
                      )}
                    >
                      <item.icon
                        weight={lit(item, isActive) ? "fill" : "regular"}
                        className="size-[22px]"
                      />
                    </span>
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
