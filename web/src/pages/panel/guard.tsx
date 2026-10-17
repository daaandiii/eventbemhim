import type { ReactNode } from "react";
import { Navigate, useLocation, useParams } from "react-router";
import { useAuth } from "@/auth/store";
import { PageLoading } from "@/components/PageLoading";
import { consentGateHref, needsConsent } from "@/pages/auth/returnTo";

/**
 * Tamu dialihkan ke /login?next= (sama dengan area peserta). Akun yang belum menyetujui
 * Pemberitahuan Privasi versi berlaku atau belum konfirmasi usia dialihkan ke gerbang
 * persetujuan (BL-80) dan kembali ke halaman panel semula sesudahnya.
 */
export function RequireAuth({ children }: { children: ReactNode }) {
  const { status, user } = useAuth();
  const location = useLocation();
  if (status === "unknown") return <PageLoading />;
  if (status === "anonymous") {
    const next = `${location.pathname}${location.search}`;
    return <Navigate to={`/login?next=${encodeURIComponent(next)}`} replace />;
  }
  if (needsConsent(user)) {
    const here = `${location.pathname}${location.search}${location.hash}`;
    return <Navigate to={consentGateHref(here)} replace />;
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
