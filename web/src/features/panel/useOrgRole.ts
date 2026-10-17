import { usePanelMe } from "@/features/panel/api";
import {
  ADMIN_LABEL,
  isOrgRole,
  type OrgAction,
  type OrgRole,
  roleCan,
  roleLabel,
} from "@/features/panel/roles";

export type OrgRoleState = {
  /** null selagi memuat atau bila pengguna bukan anggota org ini. */
  role: OrgRole | "admin" | null;
  label: string;
  isPending: boolean;
  can: (action: OrgAction) => boolean;
};

/**
 * Peran pengguna di org dari GET /me (memberships[].role). Admin efektif yang bukan anggota
 * diperlakukan boleh semua; admin yang anggota juga melewati pemeriksaan peran di server.
 * Keanggotaan tanpa field role (respons lama sebelum BL-60) dianggap ketua, sama dengan backfill
 * migrasi.
 */
export function useOrgRole(orgId: string): OrgRoleState {
  const me = usePanelMe();
  const data = me.data;
  let role: OrgRole | "admin" | null = null;
  if (data) {
    const m = data.memberships?.find((x) => x.org_id === orgId);
    if (data.is_admin) role = "admin";
    else if (m) role = isOrgRole(m.role) ? m.role : "ketua";
  }
  const label = role === "admin" ? ADMIN_LABEL : role ? roleLabel[role] : "";
  return { role, label, isPending: me.isPending, can: (action) => roleCan(role, action) };
}
