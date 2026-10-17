import { ApiError, errorMessage } from "@/api/client";

/**
 * Teks galat untuk field/form panel-event. Untuk 4xx dengan kode, `detail` server lebih spesifik
 * (mis. rentang harga kanal aktif, ukuran poster, jumlah peserta hadir), jadi diutamakan; selain
 * itu jatuh ke errorMessage (peta MICROCOPY §19 lalu pesan per status).
 */
export function problemText(err: unknown): string {
  if (
    err instanceof ApiError &&
    err.status >= 400 &&
    err.status < 500 &&
    err.status !== 401 &&
    err.status !== 429 &&
    err.code &&
    err.code !== "FORBIDDEN_ROLE" &&
    err.problem.detail
  ) {
    return err.problem.detail;
  }
  return errorMessage(err);
}

export function problemCode(err: unknown): string | undefined {
  return err instanceof ApiError ? err.code : undefined;
}

/** Kode 422/409 backend event (events.go, orgcontact.go) ke kunci field form event. */
export const eventFieldByCode: Record<string, string> = {
  INVALID_TITLE: "title",
  INVALID_SLUG: "slug",
  SLUG_TAKEN: "slug",
  SLUG_LOCKED: "slug",
  INVALID_SUMMARY: "summary",
  INVALID_VENUE: "venue",
  INVALID_SCHEDULE: "end",
  INVALID_REGISTRATION_WINDOW: "regCloses",
  INVALID_CAPACITY: "capacity",
  CAPACITY_BELOW_TAKEN: "capacity",
  INVALID_PRICE: "price",
  PRICE_LOCKED: "price",
  INVALID_DESCRIPTION: "description",
  INVALID_CERT_TITLE: "certTitle",
  INVALID_SIGNATORIES: "sig1Name",
  INVALID_CONTACT_NAME: "contactName",
  INVALID_CONTACT_WHATSAPP: "contactWhatsapp",
  INVALID_CONTACT_EMAIL: "contactEmail",
  INVALID_GROUP_LINK: "groupLink",
};
