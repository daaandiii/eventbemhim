import { type ComponentType, lazy, Suspense } from "react";
import type { RouteObject } from "react-router";
import { PageLoading } from "@/components/PageLoading";
import { RequireOrgAction } from "@/features/panel/RoleNotice";
import type { OrgAction } from "@/features/panel/roles";
import { useOrgId } from "@/pages/panel/guard";

/*
 * Rute panel panitia. Dipasang di bawah segmen "panel":
 *   { path: "panel", children: panelRoutes }
 * atau, tanpa mengubah router, lewat PanelApp (useRoutes) di rute "panel/*".
 * Setiap halaman dimuat lazy agar mengimpor berkas ini tidak membesarkan bundle awal.
 */

const OrgPicker = lazy(() => import("@/pages/panel/OrgPicker"));
const PanelLayout = lazy(() => import("@/pages/panel/PanelLayout"));
const Dashboard = lazy(() => import("@/pages/panel/Dashboard"));
const EventsPage = lazy(() => import("@/pages/panel/Events"));
const EventLayout = lazy(() => import("@/pages/panel/EventLayout"));
const EventOverview = lazy(() => import("@/pages/panel/EventOverview"));
const Participants = lazy(() => import("@/pages/panel/Participants"));
const Gates = lazy(() => import("@/pages/panel/Gates"));
const Attendance = lazy(() => import("@/pages/panel/Attendance"));
const Participant360 = lazy(() => import("@/pages/panel/Participant360"));
const Funds = lazy(() => import("@/pages/panel/Funds"));
const Refunds = lazy(() => import("@/pages/panel/Refunds"));
const Audit = lazy(() => import("@/pages/panel/Audit"));
const OrgSettings = lazy(() => import("@/pages/panel/OrgSettings"));
const PaymentReview = lazy(() => import("@/pages/panel/PaymentReview"));
const Receipt = lazy(() => import("@/pages/panel/Receipt"));
const EventCertificates = lazy(() => import("@/pages/panel/EventCertificates"));
const EventFinance = lazy(() => import("@/pages/panel/EventFinance"));
const EventAnnouncements = lazy(() => import("@/pages/panel/EventAnnouncements"));
const Members = lazy(() => import("@/pages/panel/Members"));

function page(Component: ComponentType) {
  return (
    <Suspense fallback={<PageLoading />}>
      <Component />
    </Suspense>
  );
}

/** Halaman yang hanya boleh dibuka peran tertentu (BL-60): peran lain melihat keadaan tanpa akses. */
function Gated({ action, Component }: { action: OrgAction; Component: ComponentType }) {
  const orgId = useOrgId();
  return (
    <RequireOrgAction orgId={orgId} action={action}>
      <Component />
    </RequireOrgAction>
  );
}

function gated(Component: ComponentType, action: OrgAction) {
  return (
    <Suspense fallback={<PageLoading />}>
      <Gated action={action} Component={Component} />
    </Suspense>
  );
}

/** Anak rute untuk /panel/:orgId (dipakai di dalam panelRoutes). */
export const panelOrgRoutes: RouteObject[] = [
  { index: true, element: page(Dashboard) },
  { path: "events", element: page(EventsPage) },
  {
    path: "events/:eventId",
    element: page(EventLayout),
    children: [
      { index: true, element: page(EventOverview) },
      { path: "peserta", element: page(Participants) },
      { path: "gerbang", element: page(Gates) },
      { path: "kehadiran", element: page(Attendance) },
      { path: "sertifikat", element: page(EventCertificates) },
      { path: "keuangan", element: page(EventFinance) },
      { path: "pengumuman", element: page(EventAnnouncements) },
    ],
  },
  { path: "peserta/:userId", element: page(Participant360) },
  { path: "dana", element: page(Funds) },
  { path: "refund", element: page(Refunds) },
  { path: "anggota", element: page(Members) },
  { path: "audit", element: gated(Audit, "viewAudit") },
  { path: "pengaturan", element: page(OrgSettings) },
  { path: "tinjauan-pembayaran", element: gated(PaymentReview, "paymentReview") },
  { path: "pembayaran/:paymentId/kuitansi", element: gated(Receipt, "receipt") },
];

/** Rute panel relatif terhadap "/panel": pemilih org di indeks, panel org di ":orgId". */
export const panelRoutes: RouteObject[] = [
  { index: true, element: page(OrgPicker) },
  { path: ":orgId", element: page(PanelLayout), children: panelOrgRoutes },
];
