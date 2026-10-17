import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, errorMessage } from "@/api/client";
import { pt } from "@/copy/panel";
import { panelRequest, pk } from "@/features/panel/api";
import type { OrgRole } from "@/features/panel/roles";
import type { Pagination } from "@/features/panel/types";

/** Anggota org (GET /orgs/{orgId}/members, BL-60). */
export type OrgMemberRow = {
  org_id: string;
  user_id: string;
  email: string;
  full_name: string;
  role: OrgRole;
  added_by: string | null;
  added_at: string;
};

const base = (orgId: string) => `/orgs/${encodeURIComponent(orgId)}/members`;
export const membersKey = (orgId: string) => ["panel", orgId, "members"] as const;

export function useMembers(orgId: string) {
  return useQuery({
    queryKey: membersKey(orgId),
    queryFn: () => panelRequest<{ items: OrgMemberRow[]; pagination?: Pagination }>(base(orgId)),
    enabled: Boolean(orgId),
  });
}

function useInvalidate(orgId: string) {
  const qc = useQueryClient();
  return () => {
    void qc.invalidateQueries({ queryKey: membersKey(orgId) });
    // Peran sendiri bisa berubah (ketua menurunkan dirinya): muat ulang /me.
    void qc.invalidateQueries({ queryKey: pk.me });
  };
}

export function useAddOrgMember(orgId: string) {
  const invalidate = useInvalidate(orgId);
  return useMutation({
    mutationFn: (input: { email: string; role: OrgRole }) =>
      panelRequest<OrgMemberRow>(base(orgId), { method: "POST", body: input }),
    onSuccess: invalidate,
  });
}

export function useUpdateOrgMemberRole(orgId: string) {
  const invalidate = useInvalidate(orgId);
  return useMutation({
    mutationFn: (input: { userId: string; role: OrgRole }) =>
      panelRequest<OrgMemberRow>(`${base(orgId)}/${encodeURIComponent(input.userId)}`, {
        method: "PATCH",
        body: { role: input.role },
      }),
    onSuccess: invalidate,
  });
}

export function useRemoveOrgMember(orgId: string) {
  const invalidate = useInvalidate(orgId);
  return useMutation({
    mutationFn: (userId: string) =>
      panelRequest<void>(`${base(orgId)}/${encodeURIComponent(userId)}`, { method: "DELETE" }),
    onSuccess: invalidate,
  });
}

/** Salinan galat kelola anggota; selain kode di bawah jatuh ke errorMessage bersama. */
export function memberErrorText(err: unknown): string {
  if (!(err instanceof ApiError)) return errorMessage(err);
  switch (err.code) {
    case "LAST_KETUA":
      return pt("members.err.lastKetua");
    case "ALREADY_MEMBER":
      return pt("members.err.already");
    case "USER_NOT_ELIGIBLE":
      return pt("members.err.notEligible");
    case "INVALID_ROLE":
      return pt("members.err.invalidRole");
    default:
      return errorMessage(err);
  }
}
