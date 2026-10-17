/**
 * Peran panitia per organisasi (BL-60). Cermin matriks di docs/decisions/bl-60-rbac.md dan
 * ekstensi x-org-roles di backend/api/openapi.yaml. Penegakan sebenarnya ada di server (403
 * FORBIDDEN_ROLE); peta ini hanya untuk menyembunyikan atau menonaktifkan aksi di panel.
 */
export const ORG_ROLES = ["ketua", "bendahara", "sekretaris", "gerbang", "anggota"] as const;
export type OrgRole = (typeof ORG_ROLES)[number];

export const roleLabel: Record<OrgRole, string> = {
  ketua: "Ketua",
  bendahara: "Bendahara",
  sekretaris: "Sekretaris",
  gerbang: "Gerbang",
  anggota: "Anggota",
};

export const roleDuty: Record<OrgRole, string> = {
  ketua: "Semua tindakan, termasuk kelola anggota, tutup atau batalkan event, dan audit.",
  bendahara: "Kas, refund, tinjauan pembayaran, kuitansi, dan ekspor kas.",
  sekretaris: "Kelola event, pengumuman, sertifikat, dan ekspor peserta.",
  gerbang: "Perangkat gerbang, check-in manual, dan pendaftaran di tempat.",
  anggota: "Melihat data event dan dasbor.",
};

/** Label untuk admin efektif yang membuka panel org (boleh semua tindakan). */
export const ADMIN_LABEL = "Admin";

export type OrgAction =
  | "view"
  | "manageEvent"
  | "announce"
  | "exportParticipants"
  | "finance"
  | "paymentReview"
  | "receipt"
  | "gate"
  | "walkin"
  | "closeCancel"
  | "viewAudit"
  | "manageMembers";

const ALL: readonly OrgRole[] = ORG_ROLES;

/** Peran yang diizinkan per tindakan, urutan sesuai ORG_ROLES. */
export const permissions: Record<OrgAction, readonly OrgRole[]> = {
  view: ALL,
  manageEvent: ["ketua", "sekretaris"],
  announce: ["ketua", "sekretaris"],
  exportParticipants: ["ketua", "sekretaris"],
  finance: ["ketua", "bendahara"],
  paymentReview: ["ketua", "bendahara"],
  receipt: ["ketua", "bendahara"],
  gate: ["ketua", "gerbang"],
  walkin: ["ketua", "bendahara", "gerbang"],
  closeCancel: ["ketua"],
  viewAudit: ["ketua"],
  manageMembers: ["ketua"],
};

export function isOrgRole(v: unknown): v is OrgRole {
  return typeof v === "string" && (ORG_ROLES as readonly string[]).includes(v);
}

/** true bila peran (atau admin) boleh melakukan tindakan. */
export function roleCan(role: OrgRole | "admin" | null, action: OrgAction): boolean {
  if (role === "admin") return true;
  if (!role) return false;
  return permissions[action].includes(role);
}

/** "Ketua", "Ketua atau Sekretaris", "Ketua, Bendahara, atau Gerbang". */
export function allowedRolesText(action: OrgAction): string {
  const labels = permissions[action].map((r) => roleLabel[r]);
  if (labels.length <= 1) return labels.join("");
  if (labels.length === 2) return `${labels[0]} atau ${labels[1]}`;
  return `${labels.slice(0, -1).join(", ")}, atau ${labels[labels.length - 1]}`;
}
