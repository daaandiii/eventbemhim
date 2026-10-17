import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAuth } from "@/auth/store";
import type {
  AnnouncementCreated,
  AnnouncementInput,
  AnnouncementList,
  AnnouncementPreview,
} from "@/features/panel/announcements/logic";
import { panelRequest } from "@/features/panel/api";

/**
 * Klien pengumuman panitia (BL-59): riwayat + kuota, pratinjau tanpa efek samping, dan kirim.
 * Memakai panelRequest bersama tanpa mengubah features/panel/api.ts.
 */

const base = (orgId: string, eventId: string) =>
  `/orgs/${encodeURIComponent(orgId)}/events/${encodeURIComponent(eventId)}/announcements`;

export const annKey = (o: string, e: string) => ["panel", o, "event", e, "announcements"] as const;

export function useAnnouncements(orgId: string, eventId: string) {
  const authed = useAuth().status === "authenticated";
  return useQuery({
    queryKey: annKey(orgId, eventId),
    queryFn: () => panelRequest<AnnouncementList>(base(orgId, eventId)),
    enabled: authed && Boolean(orgId && eventId),
    // Statistik kiriman berubah selama worker memproses; segarkan berkala selama ada yang berjalan.
    refetchInterval: (q) =>
      q.state.data?.items.some((a) => !a.fanned_out_at || a.delivery.pending > 0) ? 15_000 : false,
  });
}

export function usePreviewAnnouncement(orgId: string, eventId: string) {
  return useMutation({
    mutationFn: (body: AnnouncementInput) =>
      panelRequest<AnnouncementPreview>(`${base(orgId, eventId)}/preview`, {
        method: "POST",
        body,
      }),
  });
}

export function useSendAnnouncement(orgId: string, eventId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: AnnouncementInput) =>
      panelRequest<AnnouncementCreated>(base(orgId, eventId), { method: "POST", body }),
    onSuccess: (data) => {
      qc.setQueryData<AnnouncementList>(annKey(orgId, eventId), (old) =>
        old ? { ...old, limits: data.limits } : old,
      );
      void qc.invalidateQueries({ queryKey: annKey(orgId, eventId) });
    },
    // 429/409 berarti kuota atau status berubah; muat ulang kuota.
    onError: () => void qc.invalidateQueries({ queryKey: annKey(orgId, eventId) }),
  });
}
