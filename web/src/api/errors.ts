import type { CopyKey } from "@/copy/id";

/**
 * Peta `code` problem+json backend ke kunci salinan Indonesia (MICROCOPY §19).
 * Kode diambil dari backend/internal (auth, payment, registration, ticketing, certificate,
 * admin, ops, auditapi). Kode yang tidak ada di sini memakai `detail` server (sudah Indonesia),
 * lalu pesan per status HTTP.
 */
export const problemCodeCopy: Record<string, CopyKey> = {
  // auth
  INVALID_CREDENTIALS: "err.login",
  LOGIN_THROTTLED: "err.login.locked",
  LOGIN_LOCKED: "err.login.locked",
  EMAIL_NOT_VERIFIED: "err.login.unverified",
  EMAIL_UNVERIFIED: "err.login.unverified",
  CODE_INVALID: "err.otp.wrongGeneric",
  OTP_WRONG: "err.otp.wrongGeneric",
  OTP_INVALID: "err.otp.wrongGeneric",
  CODE_LOCKED: "err.otp.tooMany",
  OTP_TOO_MANY: "err.otp.tooMany",
  OTP_EXPIRED: "err.otp.expired",
  AUTH_UNAVAILABLE: "err.auth.unavailable",
  REAUTH_REQUIRED: "err.auth.reauth",
  INVALID_PASSWORD: "err.auth.password",
  GOOGLE_UNAVAILABLE: "err.google.unavailable",
  UNLINK_NOT_ALLOWED: "err.google.unlinkBlocked",
  UNAUTHENTICATED: "err.401",
  UNAUTHORIZED: "err.401",
  unauthorized: "err.401",
  FORBIDDEN: "err.403",
  // payment
  PAYMENT_CREATE_FAILED: "err.payment.createFailed",
  PAYMENT_UNAVAILABLE: "err.payment.down",
  PROVIDER_UNAVAILABLE: "err.payment.down",
  PAYMENT_IN_PROGRESS: "err.payment.inProgress",
  METHOD_NOT_AVAILABLE: "err.payment.method",
  INVALID_METHOD: "err.payment.method",
  METHOD_REQUIRED: "err.payment.methodRequired",
  CHECK_THROTTLED: "err.payment.checkThrottled",
  FREE_EVENT: "err.payment.free",
  REGISTRATION_NOT_PENDING: "err.payment.notPending",
  INVALID_AMOUNT: "err.payment.amount",
  IDEMPOTENCY_KEY_REQUIRED: "err.500",
  // pendaftaran dan event
  EVENT_FULL: "err.reg.full",
  REGISTRATION_CLOSED: "err.reg.closed",
  REGISTRATION_NOT_OPEN: "err.reg.closed",
  EVENT_NOT_OPEN: "err.reg.closed",
  REGISTRATION_INACTIVE: "err.reg.inactive",
  TOO_MANY_PENDING: "err.reg.tooManyPending",
  CANNOT_CANCEL: "err.reg.cannotCancel",
  NPM_REQUIRED: "err.reg.npmRequired",
  INVALID_NPM: "val.npm",
  CONSENT_REQUIRED: "err.reg.consent",
  ADULT_CONFIRMATION_REQUIRED: "err.reg.adult",
  NOTICE_OUTDATED: "err.reg.notice",
  NOTICE_VERSION_UNKNOWN: "err.reg.notice",
  NOT_ELIGIBLE: "err.reg.notEligible",
  EVENT_NOT_PUBLISHED: "err.event.notActive",
  EVENT_NOT_ACTIVE: "err.event.notActive",
  EVENT_CLOSED: "err.event.closed",
  EVENT_ALREADY_CLOSED: "err.event.closed",
  EVENT_STARTED: "err.event.started",
  VERSION_CONFLICT: "err.409",
  // tiket dan sertifikat
  INVALID_CERTIFICATE_NAME: "val.certName",
  CERTIFICATE_ISSUED: "err.409.certName",
  CERTIFICATE_UNAVAILABLE: "err.cert.unavailable",
  TICKET_VOID: "err.ticket.void",
  ALREADY_ERASED: "err.erase.already",
  // admin dan ops
  USER_NOT_ELIGIBLE: "err.admin.userNotEligible",
  ALREADY_MEMBER: "err.admin.alreadyMember",
  ORG_EXISTS: "err.admin.orgExists",
  queues_unavailable: "err.admin.queues",
  broker_unavailable: "err.admin.broker",
  queue_not_found: "err.admin.queueNotFound",
  AUDIT_NOT_CONFIGURED: "err.admin.auditKey",
  ABSENSI_UNAVAILABLE: "err.absensi",
  ABSENSI_NOT_CONFIGURED: "err.absensi",
  // umum
  BODY_TOO_LARGE: "err.tooLarge",
  UNAVAILABLE: "err.503",
  INTERNAL: "err.500",
  internal: "err.500",
  INVALID_JSON: "err.500",
};

/**
 * Kode yang `detail` servernya lebih spesifik (sisa percobaan, nama field, alasan konflik).
 * Untuk kode ini detail server dipakai bila ada; salinan lokal hanya cadangan.
 */
export const detailFirstCodes = new Set<string>([
  "CODE_INVALID",
  "OTP_WRONG",
  "OTP_INVALID",
  "UNLINK_NOT_ALLOWED",
  "NOT_ELIGIBLE",
  "CONSENT_NOT_ACTIVE",
  "queues_unavailable",
  "broker_unavailable",
]);

/**
 * Galat Google dari `/login?error=...` (backend/internal/auth/google.go redirectLoginError
 * dan rejectCode). Kode lama C1 tetap dikenali.
 */
export const googleLoginErrorCopy: Record<string, CopyKey> = {
  google_state: "err.google.failed",
  google_failed: "err.google.failed",
  google_cancelled: "err.google.cancelled",
  google_email_unverified: "err.google.unverified",
  google_link_requires_password: "err.google.needPassword",
  google_not_authoritative: "err.google.notAuthoritative",
  google_other_account: "err.google.otherAccount",
  account_unavailable: "err.google.accountUnavailable",
  // kompatibilitas kode lama
  unverified: "err.google.unverified",
  email_unverified: "err.google.unverified",
  need_password: "err.google.needPassword",
  account_exists: "err.google.needPassword",
  cancelled: "err.google.cancelled",
  access_denied: "err.google.cancelled",
};

/** Kunci salinan untuk kode galat Google; kode tak dikenal = gagal umum. */
export function googleLoginError(code: string): CopyKey {
  return googleLoginErrorCopy[code] ?? "err.google.failed";
}
