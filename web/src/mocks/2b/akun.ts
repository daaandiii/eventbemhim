import type { HttpHandler } from "msw";
import { HttpResponse, http } from "msw/http";
import type { components } from "@/api/schema";
import { db } from "@/mocks/handlers";

/**
 * Handler MSW fase 2b jalur "akun". Dipasang sebelum handler dasar (mocks/handlers.ts) sehingga
 * menang untuk path yang sama. Ikuti kontrak openapi.yaml dan kode galat handler Go
 * (backend/internal/auth/consent.go, auth.go handleAuthConfig).
 */

type AuthConfig = components["schemas"]["AuthConfig"];
type ConsentGrant = components["schemas"]["ConsentGrant"];

/** Konfigurasi auth mock; tes boleh mengubahnya (mis. mengaktifkan Turnstile). */
export const akunMock: { authConfig: AuthConfig; activeNotice: string | null } = {
  authConfig: { turnstile_site_key: null, google_enabled: true, demo_mode: true },
  activeNotice: "1.0",
};

export function resetAkunMock(): void {
  akunMock.authConfig = { turnstile_site_key: null, google_enabled: true, demo_mode: true };
  akunMock.activeNotice = "1.0";
}

const p = (path: string) => `*${path}`;

function problem(status: number, code: string, title: string, detail: string) {
  return HttpResponse.json(
    { type: "about:blank", title, status, code, detail, request_id: "req-mock-akun" },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

function authed(request: Request): boolean {
  return db.loggedIn && Boolean(request.headers.get("Authorization")?.startsWith("Bearer "));
}

const now = () => new Date().toISOString();

export const handlers: HttpHandler[] = [
  http.get(p("/api/v1/auth/config"), () => HttpResponse.json(akunMock.authConfig)),

  // POST /me/consents: urutan validasi sama dengan handleGrantConsent.
  http.post(p("/api/v1/me/consents"), async ({ request }) => {
    if (!authed(request))
      return problem(
        401,
        "UNAUTHENTICATED",
        "Belum masuk",
        "Sesi Anda berakhir. Silakan masuk lagi.",
      );
    const body = (await request.json()) as Partial<ConsentGrant>;
    const version = (body.privacy_notice_version ?? "").trim();
    if (!version)
      return problem(
        422,
        "CONSENT_REQUIRED",
        "Persetujuan diperlukan",
        "Anda wajib menyetujui pemberitahuan privasi untuk melanjutkan.",
      );
    const active = akunMock.activeNotice;
    if (!active)
      return problem(
        422,
        "NOTICE_VERSION_UNKNOWN",
        "Pemberitahuan belum tersedia",
        "Pemberitahuan privasi belum tersedia. Silakan coba lagi nanti.",
      );
    if (version !== active)
      return problem(
        422,
        "NOTICE_OUTDATED",
        "Pemberitahuan diperbarui",
        "Pemberitahuan privasi telah diperbarui. Muat ulang halaman lalu setujui versi terbaru.",
      );
    if (db.me.adult_confirmation_required && !body.adult_confirmed)
      return problem(
        422,
        "ADULT_CONFIRMATION_REQUIRED",
        "Konfirmasi usia diperlukan",
        "Konfirmasi bahwa Anda berusia minimal 18 tahun atau sudah menikah.",
      );
    const consents = db.me.consents.filter((c) => c.purpose !== "privacy_notice");
    consents.unshift({
      purpose: "privacy_notice",
      status: "granted",
      notice_version: active,
      granted_at: now(),
      withdrawn_at: null,
    });
    const promo = consents.find((c) => c.purpose === "promotion");
    if (body.promotion_consent && promo?.status !== "granted") {
      const fresh = {
        purpose: "promotion" as const,
        status: "granted" as const,
        notice_version: active,
        granted_at: now(),
        withdrawn_at: null,
      };
      if (promo) Object.assign(promo, fresh);
      else consents.push(fresh);
    }
    db.me = {
      ...db.me,
      consents,
      privacy_consent_required: false,
      adult_confirmation_required: false,
      active_privacy_notice_version: active,
    };
    return HttpResponse.json(db.me);
  }),
];
