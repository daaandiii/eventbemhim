import { type ComponentType, lazy, type ReactNode, Suspense } from "react";
import { type RouteObject, useRoutes } from "react-router";
import { PageLoading } from "@/components/PageLoading";
import { RootLayout } from "@/components/RootLayout";
import { RouteError } from "@/components/RouteError";
import Login from "@/pages/auth/Login";
import LupaPassword from "@/pages/auth/LupaPassword";
import Register from "@/pages/auth/Register";
import ResetPassword from "@/pages/auth/ResetPassword";
import VerifikasiEmail from "@/pages/auth/VerifikasiEmail";
import Beranda from "@/pages/Beranda";
import EventDetail from "@/pages/EventDetail";
import Events from "@/pages/Events";
import NotFound from "@/pages/NotFound";
import Privasi from "@/pages/Privasi";
import Verify from "@/pages/Verify";

// Area peserta, panitia, dan admin dimuat terpisah agar JS awal rute publik tetap kecil (PLAN §7).
const AppLayout = lazy(() => import("@/pages/app/AppLayout"));
const Ringkasan = lazy(() => import("@/pages/app/Ringkasan"));
const Pendaftaran = lazy(() => import("@/pages/app/Pendaftaran"));
const Tiket = lazy(() => import("@/pages/app/Tiket"));
const Sertifikat = lazy(() => import("@/pages/app/Sertifikat"));
const Aktivitas = lazy(() => import("@/pages/app/Aktivitas"));
const Profil = lazy(() => import("@/pages/app/Profil"));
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

function lazyPage(Component: ComponentType, fallback: ReactNode = <PageLoading />) {
  return (
    <Suspense fallback={fallback}>
      <Component />
    </Suspense>
  );
}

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
      { path: "privasi", element: <Privasi /> },
      { path: "login", element: <Login /> },
      { path: "register", element: <Register /> },
      { path: "verifikasi-email", element: <VerifikasiEmail /> },
      { path: "lupa-password", element: <LupaPassword /> },
      { path: "reset-password", element: <ResetPassword /> },
      {
        path: "app",
        element: lazyPage(AppLayout),
        children: [
          { index: true, element: lazyPage(Ringkasan) },
          { path: "pendaftaran/:id", element: lazyPage(Pendaftaran) },
          { path: "tiket", element: lazyPage(Tiket) },
          { path: "sertifikat", element: lazyPage(Sertifikat) },
          { path: "aktivitas", element: lazyPage(Aktivitas) },
          { path: "profil", element: lazyPage(Profil) },
        ],
      },
      { path: "panel/*", element: lazyPage(PanelArea) },
      { path: "admin/*", element: lazyPage(AdminArea) },
      { path: "*", element: <NotFound /> },
    ],
  },
];
