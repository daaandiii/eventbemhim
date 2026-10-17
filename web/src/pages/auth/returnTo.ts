import type { Me } from "@/api/types";

/** Rute gerbang persetujuan privasi (BL-80). */
export const CONSENT_PATH = "/app/persetujuan";

/** Batas panjang return_to; lebih dari ini dianggap tidak sah. */
const MAX_RETURN_TO = 512;

/**
 * Tujuan kembali setelah gerbang persetujuan. Hanya jalur internal berawalan /app, /events, atau
 * /panel. Ditolak: `//` di mana pun (URL protokol-relatif atau jalur ganjil), backslash, karakter
 * kontrol, lebih dari 512 karakter, dan halaman persetujuan itu sendiri (mencegah putaran).
 */
export function safeReturnTo(raw: string | null | undefined, fallback = "/app"): string {
  if (!raw || raw.length > MAX_RETURN_TO) return fallback;
  if (raw.includes("//") || raw.includes("\\")) return fallback;
  // biome-ignore lint/suspicious/noControlCharactersInRegex: memang menolak karakter kontrol.
  if (/[\u0000-\u001f\u007f]/.test(raw)) return fallback;
  if (!/^\/(app|events|panel)(\/|\?|#|$)/.test(raw)) return fallback;
  if (
    raw === CONSENT_PATH ||
    raw.startsWith(`${CONSENT_PATH}?`) ||
    raw.startsWith(`${CONSENT_PATH}/`)
  )
    return fallback;
  return raw;
}

/** Alamat gerbang persetujuan dengan return_to ke lokasi sekarang (bila sah). */
export function consentGateHref(current: string): string {
  const target = safeReturnTo(current, "");
  return target ? `${CONSENT_PATH}?return_to=${encodeURIComponent(target)}` : CONSENT_PATH;
}

/** Me meminta persetujuan privasi versi berlaku atau konfirmasi usia (BL-80). */
export function needsConsent(
  user: Pick<Me, "privacy_consent_required" | "adult_confirmation_required"> | null,
): boolean {
  return Boolean(user?.privacy_consent_required || user?.adult_confirmation_required);
}
