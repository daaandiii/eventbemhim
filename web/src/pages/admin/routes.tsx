import { Navigate, type RouteObject, useRoutes } from "react-router";
import AdminLayout from "@/pages/admin/AdminLayout";
import AuditPage from "@/pages/admin/Audit";
import IntegrasiPage from "@/pages/admin/Integrasi";
import OrgMembersPage from "@/pages/admin/OrgMembers";
import OrgsPage from "@/pages/admin/Orgs";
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
      { path: "*", element: <Navigate to="integrasi" replace /> },
    ],
  },
];

/** Komponen default untuk React.lazy di router.tsx. */
export default function AdminRoutes() {
  return useRoutes(adminRoutes);
}
