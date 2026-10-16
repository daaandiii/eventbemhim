import { lazy, Suspense } from "react";
import type { RouteObject } from "react-router";
import { RootLayout } from "@/components/RootLayout";
import { RouteError } from "@/components/RouteError";
import AppPeserta from "@/pages/AppPeserta";
import Beranda from "@/pages/Beranda";
import Events from "@/pages/Events";
import Login from "@/pages/Login";
import NotFound from "@/pages/NotFound";
import Privasi from "@/pages/Privasi";

// Area panitia dimuat terpisah agar JS awal rute publik tetap kecil (PLAN §7).
const Panel = lazy(() => import("@/pages/Panel"));

function Loading() {
  return (
    <p role="status" className="mx-auto max-w-3xl px-4 py-12 text-muted-foreground sm:px-6">
      Memuat halaman…
    </p>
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
      { path: "login", element: <Login /> },
      { path: "app", element: <AppPeserta /> },
      {
        path: "panel",
        element: (
          <Suspense fallback={<Loading />}>
            <Panel />
          </Suspense>
        ),
      },
      { path: "privasi", element: <Privasi /> },
      { path: "*", element: <NotFound /> },
    ],
  },
];
