import type { ReactNode } from "react";
import { Navigate, useLocation, useParams } from "react-router";
import { useAuth } from "@/auth/store";
import { PageLoading } from "@/components/PageLoading";

/** Tamu dialihkan ke /login?next= (sama dengan area peserta). */
export function RequireAuth({ children }: { children: ReactNode }) {
  const { status } = useAuth();
  const location = useLocation();
  if (status === "unknown") return <PageLoading />;
  if (status === "anonymous") {
    const next = `${location.pathname}${location.search}`;
    return <Navigate to={`/login?next=${encodeURIComponent(next)}`} replace />;
  }
  return <>{children}</>;
}

/** orgId dari URL (/panel/:orgId/...). */
export function useOrgId(): string {
  return useParams().orgId ?? "";
}

/** Jalur absolut di dalam panel org, mis. panelPath(org, "events"). */
export function panelPath(orgId: string, sub = ""): string {
  return `/panel/${orgId}${sub ? `/${sub}` : ""}`;
}
