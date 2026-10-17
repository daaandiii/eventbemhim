import { Navigate, type RouteObject, useRoutes } from "react-router";
import AdminLayout from "@/pages/admin/AdminLayout";
import AuditPage from "@/pages/admin/Audit";
import DsrPage from "@/pages/admin/Dsr";
import DsrDetailPage from "@/pages/admin/DsrDetail";
import IntegrasiPage from "@/pages/admin/Integrasi";
import OrgMembersPage from "@/pages/admin/OrgMembers";
import OrgsPage from "@/pages/admin/Orgs";
import PaymentReviewsPage from "@/pages/admin/PaymentReviews";
import ReconciliationsPage from "@/pages/admin/Reconciliations";
import UsersPage from "@/pages/admin/Users";

/**
 * Rute area admin, relatif terhadap `/admin/*`. Seluruh modul ini dimuat lazy dari router.tsx
 * sehingga tidak ikut JS awal rute publik.
 */
export const adminRoutes: RouteObject[] = [
  {
    element: <AdminLayout />,
    children: [
      { index: true, element: <Navigate to="integrasi" replace /> },
      { path: "pengguna", element: <UsersPage /> },
      { path: "penyelenggara", element: <OrgsPage /> },
      { path: "penyelenggara/:orgId", element: <OrgMembersPage /> },
      { path: "integrasi", element: <IntegrasiPage /> },
      { path: "audit", element: <AuditPage /> },
      { path: "hak-subjek", element: <DsrPage /> },
      { path: "hak-subjek/:dsrId", element: <DsrDetailPage /> },
      { path: "tinjauan-pembayaran", element: <PaymentReviewsPage /> },
      { path: "rekonsiliasi", element: <ReconciliationsPage /> },
      { path: "*", element: <Navigate to="integrasi" replace /> },
    ],
  },
];

/** Komponen default untuk React.lazy di router.tsx. */
export default function AdminRoutes() {
  return useRoutes(adminRoutes);
}
