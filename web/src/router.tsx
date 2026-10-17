import { type ComponentType, lazy, type ReactNode, Suspense, useEffect, useRef } from "react";
import { type RouteObject, useLocation, useRoutes } from "react-router";
import { PageLoading } from "@/components/PageLoading";
import { focusHashTarget, RootLayout } from "@/components/RootLayout";
import { RouteError } from "@/components/RouteError";
import { t } from "@/copy/id";
import Beranda from "@/pages/Beranda";
import EventDetail from "@/pages/EventDetail";
import Events from "@/pages/Events";
import NotFound from "@/pages/NotFound";
import Verify from "@/pages/Verify";

// Bundle awal hanya memuat beranda, daftar dan detail event, verifikasi sertifikat, dan 404.
// Halaman auth, halaman dokumen (privasi, syarat, refund), area peserta, panitia, dan admin dimuat
// terpisah agar JS awal rute publik tetap kecil (PLAN §7, BL-82; anggaran: npm run check:bundle).
const Login = lazy(() => import("@/pages/auth/Login"));
const Register = lazy(() => import("@/pages/auth/Register"));
const VerifikasiEmail = lazy(() => import("@/pages/auth/VerifikasiEmail"));
const LupaPassword = lazy(() => import("@/pages/auth/LupaPassword"));
const ResetPassword = lazy(() => import("@/pages/auth/ResetPassword"));
const Privasi = lazy(() => import("@/pages/Privasi"));
const Syarat = lazy(() => import("@/pages/Syarat"));
const KebijakanRefund = lazy(() => import("@/pages/KebijakanRefund"));
const AppLayout = lazy(() => import("@/pages/app/AppLayout"));
const Ringkasan = lazy(() => import("@/pages/app/Ringkasan"));
const Pendaftaran = lazy(() => import("@/pages/app/Pendaftaran"));
const Tiket = lazy(() => import("@/pages/app/Tiket"));
const Sertifikat = lazy(() => import("@/pages/app/Sertifikat"));
const Aktivitas = lazy(() => import("@/pages/app/Aktivitas"));
const Profil = lazy(() => import("@/pages/app/Profil"));
const Kuitansi = lazy(() => import("@/pages/app/Kuitansi"));
const Persetujuan = lazy(() => import("@/pages/app/Persetujuan"));
const BerhentiLangganan = lazy(() => import("@/pages/BerhentiLangganan"));
// Panel panitia (w-panel): panelRoutes relatif terhadap "/panel" berisi indeks pemilih org dan
// ":orgId/*". Modul rute dimuat lazy sehingga konfigurasi panel tidak masuk bundle awal.
const PanelArea = lazy(() =>
  import("@/pages/panel/routes").then(({ panelRoutes }) => ({
    default: function PanelArea() {
      return useRoutes(panelRoutes);
    },
  })),
);
// Admin: seluruh area (layout + halaman) satu chunk lazy.
const AdminArea = lazy(() => import("@/pages/admin/routes"));

/**
 * Kunci lokasi awal, dibaca seperti React Router membacanya (history.state.key, atau "default"
 * untuk kunjungan baru dan memory router), untuk mengenali muatan pertama.
 */
const initialLocationKey: string = (() => {
  if (typeof window === "undefined") return "default";
  const state: unknown = window.history.state;
  const key =
    state && typeof state === "object" && "key" in state ? (state as { key: unknown }).key : null;
  return typeof key === "string" && key ? key : "default";
})();

/**
 * Fokus ke h1 begitu halaman lazy tampil. RootLayout hanya mencoba sekitar 2 detik setelah ganti
 * rute, padahal di jaringan lambat chunk bisa tiba lebih lama. Seperti RootLayout, muatan pertama
 * tidak memindah fokus. Isian yang sedang fokus di dalam <main> (mis. autofokus) tidak direbut.
 * Alamat ber-hash (mis. /privasi#prototipe): target hash yang digulir dan difokus, bukan h1.
 */
function FocusHeadingOnReveal() {
  const { key, hash } = useLocation();
  const firstLoad = useRef(key === initialLocationKey);
  // Sekali saat halaman tampil (hash saat itu); ganti hash berikutnya ditangani RootLayout.
  // biome-ignore lint/correctness/useExhaustiveDependencies: sengaja hanya saat tampil.
  useEffect(() => {
    if (firstLoad.current) return;
    const main = document.querySelector("main");
    if (!main) return;
    const active = document.activeElement;
    const typing =
      active instanceof HTMLElement &&
      main.contains(active) &&
      (active.isContentEditable || active.matches("input, textarea, select"));
    if (typing) return;
    if (hash && focusHashTarget(hash)) return;
    main.querySelector<HTMLHeadingElement>("h1")?.focus({ preventScroll: false });
  }, []);
  return null;
}

function LazyRoute({ page: Page, fallback }: { page: ComponentType; fallback: ReactNode }) {
  return (
    <Suspense fallback={fallback}>
      <Page />
      <FocusHeadingOnReveal />
    </Suspense>
  );
}

/**
 * Elemen rute lazy. `id` dipakai sebagai key: React Router tidak memberi key per rute, sehingga
 * tanpa key batas Suspense dipakai ulang antar-rute dan halaman lama tetap tampil (lengkap dengan
 * h1-nya) selama chunk baru dimuat. Dengan key, fallback langsung menggantikan halaman lama.
 */
function lazyPage(id: string, page: ComponentType, fallback: ReactNode = <PageLoading />) {
  return <LazyRoute key={id} page={page} fallback={fallback} />;
}

/** Fallback ringan halaman auth: kerangka kartu tiket statis seukuran AuthCard. */
function AuthFallback() {
  return (
    <div className="mx-auto w-full max-w-[28rem] px-4 py-10 sm:py-14">
      <div className="overflow-hidden rounded-3xl bg-card text-card-foreground shadow-raised">
        <div aria-hidden="true" className="h-40 bg-primary" />
        <div className="flex flex-col gap-4 px-6 pt-7 pb-8 sm:px-8">
          <p role="status" className="text-base text-muted-foreground">
            {t("loading.page")}
          </p>
          <span aria-hidden="true" className="block h-12 rounded-md bg-muted" />
          <span aria-hidden="true" className="block h-12 rounded-md bg-muted" />
          <span aria-hidden="true" className="block h-12 rounded-full bg-muted" />
        </div>
      </div>
    </div>
  );
}

/** Fallback ringan halaman dokumen (privasi, syarat, refund): pita teal dan kartu putih statis. */
function DocFallback() {
  return (
    <div className="pb-16 md:pb-20">
      <div className="surface-inverse bg-primary text-primary-foreground">
        <div className="mx-auto w-full max-w-[48rem] px-4 pt-8 pb-20 sm:px-6 md:pt-12 md:pb-24">
          <p role="status" className="text-lg font-semibold text-ink-muted">
            {t("loading.page")}
          </p>
          <span
            aria-hidden="true"
            className="mt-4 block h-10 w-2/3 max-w-[24rem] rounded-full bg-white/15"
          />
        </div>
      </div>
      <div className="relative z-10 mx-auto -mt-14 w-full max-w-[48rem] px-4 sm:px-6">
        <div aria-hidden="true" className="h-80 rounded-3xl bg-card shadow-raised" />
      </div>
    </div>
  );
}

const authFallback = <AuthFallback />;
const docFallback = <DocFallback />;

export const routes: RouteObject[] = [
  {
    path: "/",
    element: <RootLayout />,
    errorElement: <RouteError />,
    children: [
      { index: true, element: <Beranda /> },
      { path: "events", element: <Events /> },
      { path: "events/:slug", element: <EventDetail /> },
      { path: "verify/:code", element: <Verify /> },
      { path: "privasi", element: lazyPage("privasi", Privasi, docFallback) },
      { path: "syarat", element: lazyPage("syarat", Syarat, docFallback) },
      {
        path: "kebijakan-refund",
        element: lazyPage("kebijakan-refund", KebijakanRefund, docFallback),
      },
      { path: "login", element: lazyPage("login", Login, authFallback) },
      { path: "register", element: lazyPage("register", Register, authFallback) },
      {
        path: "verifikasi-email",
        element: lazyPage("verifikasi-email", VerifikasiEmail, authFallback),
      },
      { path: "lupa-password", element: lazyPage("lupa-password", LupaPassword, authFallback) },
      { path: "reset-password", element: lazyPage("reset-password", ResetPassword, authFallback) },
      {
        path: "berhenti-langganan/:token",
        element: lazyPage("berhenti-langganan", BerhentiLangganan, authFallback),
      },
      {
        path: "app",
        element: lazyPage("app", AppLayout),
        children: [
          { index: true, element: lazyPage("app-ringkasan", Ringkasan) },
          { path: "pendaftaran/:id", element: lazyPage("app-pendaftaran", Pendaftaran) },
          { path: "tiket", element: lazyPage("app-tiket", Tiket) },
          { path: "sertifikat", element: lazyPage("app-sertifikat", Sertifikat) },
          { path: "aktivitas", element: lazyPage("app-aktivitas", Aktivitas) },
          { path: "profil", element: lazyPage("app-profil", Profil) },
          {
            path: "pembayaran/:paymentId/kuitansi",
            element: lazyPage("app-kuitansi", Kuitansi),
          },
          { path: "persetujuan", element: lazyPage("app-persetujuan", Persetujuan) },
        ],
      },
      { path: "panel/*", element: lazyPage("panel", PanelArea) },
      { path: "admin/*", element: lazyPage("admin", AdminArea) },
      { path: "*", element: <NotFound /> },
    ],
  },
];
