/**
 * Konfigurasi publik SPA. Nilai berasal dari variabel build VITE_* (bukan rahasia).
 * Nama pengendali dan email kontak PDP mengikuti PDP_CONTROLLER_NAME / PDP_CONTACT_EMAIL di .env.
 */
const env = import.meta.env;

export const config = {
  pdpControllerName:
    (env.VITE_PDP_CONTROLLER_NAME as string | undefined) ||
    "Kelompok 3 AIS UNIPI (operator prototipe)",
  pdpContactEmail: (env.VITE_PDP_CONTACT_EMAIL as string | undefined) || "",
  /** Versi Pemberitahuan Privasi yang dikirim sebagai privacy_notice_version. */
  privacyNotice: { version: "1.0", date: "2026-10-17" },
  passwordMin: 10,
  otpResendSeconds: 60,
  /** CERT_OFFICIAL=false: banner sandbox tampil di semua halaman. */
  certOfficial: env.VITE_CERT_OFFICIAL === "true",
} as const;
