import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { ApiError, authFetch } from "@/api/client";
import type { Problem } from "@/api/types";
import { useAuth } from "@/auth/store";
import { t } from "@/copy/id";
import { panelRequest, pk } from "@/features/panel/api";
import type {
  CertificateReissueResult,
  CloseInfoX,
  EventCancelInfo,
  EventCancelResult,
  EventCertificateList,
  EventPoster,
  OrgContact,
  ReissueReason,
} from "@/features/panel/event/types";

/**
 * Klien jalur panel-event fase 2b: kontak org, tutup/batalkan event, poster, dan sertifikat
 * event. Memakai panelRequest dan kunci pk bersama tanpa mengubah features/panel/api.ts.
 */

const API = "/api/v1";
const org = (orgId: string) => `/orgs/${encodeURIComponent(orgId)}`;
const ev = (orgId: string, eventId: string) =>
  `${org(orgId)}/events/${encodeURIComponent(eventId)}`;

export const ek = {
  contact: (o: string) => ["panel", o, "contact"] as const,
  cancelInfo: (o: string, e: string) => ["panel", o, "event", e, "cancel"] as const,
  certificates: (o: string, e: string, needsCheck: boolean, q: string) =>
    ["panel", o, "event", e, "certificates", needsCheck, q] as const,
  certificatesAll: (o: string, e: string) => ["panel", o, "event", e, "certificates"] as const,
  poster: (o: string, e: string, version: string) =>
    ["panel", o, "event", e, "poster", version] as const,
};

function useAuthed(): boolean {
  return useAuth().status === "authenticated";
}

function origin(): string {
  return typeof window === "undefined" ? "" : window.location.origin;
}

/* Kontak organisasi (BL-29). */

export function useOrgContact(orgId: string) {
  const authed = useAuthed();
  return useQuery({
    queryKey: ek.contact(orgId),
    queryFn: () => panelRequest<OrgContact>(`${org(orgId)}/contact`),
    enabled: authed && Boolean(orgId),
    staleTime: 60_000,
  });
}

export function useUpdateOrgContact(orgId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: OrgContact) =>
      panelRequest<OrgContact>(`${org(orgId)}/contact`, { method: "PUT", body }),
    onSuccess: (data) => {
      qc.setQueryData(ek.contact(orgId), data);
      // Kontak terselesaikan event (event lalu org) ikut berubah.
      void qc.invalidateQueries({ queryKey: ["panel", orgId, "event"] });
    },
  });
}

/* Tutup event dengan konfirmasi penutupan lebih awal (BL-31). */

export function useCloseInfoX(orgId: string, eventId: string, enabled: boolean) {
  return useQuery({
    queryKey: pk.closeInfo(orgId, eventId),
    queryFn: () => panelRequest<CloseInfoX>(`${ev(orgId, eventId)}/close`),
    enabled: enabled && Boolean(orgId && eventId),
    staleTime: 0,
  });
}

export function useCloseEventX(orgId: string, eventId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (opts: { confirmEarly: boolean }) =>
      panelRequest<CloseInfoX>(`${ev(orgId, eventId)}/close`, {
        method: "POST",
        body: opts.confirmEarly ? { confirm_early: true } : {},
      }),
    onSuccess: (data) => {
      qc.setQueryData(pk.closeInfo(orgId, eventId), data);
      void qc.invalidateQueries({ queryKey: pk.event(orgId, eventId) });
      void qc.invalidateQueries({ queryKey: pk.eventsAll(orgId) });
      void qc.invalidateQueries({ queryKey: pk.dashboard(orgId) });
      void qc.invalidateQueries({ queryKey: pk.summary(orgId, eventId) });
    },
  });
}

/* Batalkan event beralasan (BL-50). */

export function useCancelInfo(orgId: string, eventId: string, enabled: boolean) {
  return useQuery({
    queryKey: ek.cancelInfo(orgId, eventId),
    queryFn: () => panelRequest<EventCancelInfo>(`${ev(orgId, eventId)}/cancel`),
    enabled: enabled && Boolean(orgId && eventId),
    staleTime: 0,
  });
}

export type CancelInput = { reason: string; version?: number; confirm_attended?: boolean };

export function useCancelEvent(orgId: string, eventId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CancelInput) =>
      panelRequest<EventCancelResult>(`${ev(orgId, eventId)}/cancel`, { method: "POST", body }),
    onSuccess: (data) => {
      if (data?.event) qc.setQueryData(pk.event(orgId, eventId), data.event);
      void qc.invalidateQueries({ queryKey: pk.eventsAll(orgId) });
      void qc.invalidateQueries({ queryKey: pk.dashboard(orgId) });
      void qc.invalidateQueries({ queryKey: pk.summary(orgId, eventId) });
      void qc.invalidateQueries({ queryKey: pk.refundsAll(orgId) });
      void qc.invalidateQueries({ queryKey: pk.participantsAll(orgId, eventId) });
    },
  });
}

/* Poster event (BL-68). */

/** Batas klien sama dengan server (poster.MaxBytes = 2 MiB). */
export const POSTER_MAX_BYTES = 2 * 1024 * 1024;
export const POSTER_TYPES = ["image/jpeg", "image/png"] as const;

async function problemFrom(res: Response): Promise<ApiError> {
  let problem: Partial<Problem> = {};
  try {
    problem = (await res.json()) as Partial<Problem>;
  } catch {
    // badan bukan JSON (mis. 413 dari gateway)
  }
  return new ApiError(res.status, problem);
}

/** Ambil rendisi penuh poster panel (semua status, termasuk draf) sebagai Blob. */
export async function fetchPosterBlob(orgId: string, eventId: string): Promise<Blob> {
  let res: Response;
  try {
    res = await authFetch(
      new Request(`${origin()}${API}${ev(orgId, eventId)}/poster`, {
        headers: { Accept: "image/*, application/problem+json" },
        credentials: "include",
      }),
    );
  } catch {
    throw new ApiError(0, { code: "NETWORK", detail: t("err.offline") });
  }
  if (!res.ok) throw await problemFrom(res);
  return res.blob();
}

/** URL objek poster panel; dicabut saat berganti versi atau komponen dilepas. */
export function usePosterUrl(orgId: string, eventId: string, poster: EventPoster | null) {
  const authed = useAuthed();
  const version = poster ? `${poster.id}:${poster.updated_at}` : "none";
  return useQuery({
    queryKey: ek.poster(orgId, eventId, version),
    queryFn: async () => URL.createObjectURL(await fetchPosterBlob(orgId, eventId)),
    enabled: authed && Boolean(poster && orgId && eventId),
    staleTime: Number.POSITIVE_INFINITY,
    gcTime: 0,
    refetchOnWindowFocus: false,
  });
}

export async function uploadPoster(orgId: string, eventId: string, file: File) {
  let res: Response;
  try {
    res = await authFetch(
      new Request(`${origin()}${API}${ev(orgId, eventId)}/poster`, {
        method: "PUT",
        body: file,
        headers: {
          Accept: "application/json",
          "Content-Type": file.type || "application/octet-stream",
        },
        credentials: "include",
      }),
    );
  } catch {
    throw new ApiError(0, { code: "NETWORK", detail: t("err.offline") });
  }
  if (!res.ok) throw await problemFrom(res);
  return (await res.json()) as EventPoster;
}

export function useUploadPoster(orgId: string, eventId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (file: File) => uploadPoster(orgId, eventId, file),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pk.event(orgId, eventId) });
      void qc.invalidateQueries({ queryKey: pk.eventsAll(orgId) });
      // Halaman publik (qk.events / qk.event) memakai poster yang sama.
      void qc.invalidateQueries({ queryKey: ["events"] });
      void qc.invalidateQueries({ queryKey: ["event"] });
    },
  });
}

export function useDeletePoster(orgId: string, eventId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => panelRequest<void>(`${ev(orgId, eventId)}/poster`, { method: "DELETE" }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pk.event(orgId, eventId) });
      void qc.invalidateQueries({ queryKey: pk.eventsAll(orgId) });
      // Halaman publik (qk.events / qk.event) memakai poster yang sama.
      void qc.invalidateQueries({ queryKey: ["events"] });
      void qc.invalidateQueries({ queryKey: ["event"] });
    },
  });
}

/* Sertifikat event (BL-85). */

export function useEventCertificates(
  orgId: string,
  eventId: string,
  needsCheck: boolean,
  q: string,
) {
  const authed = useAuthed();
  return useInfiniteQuery({
    queryKey: ek.certificates(orgId, eventId, needsCheck, q),
    queryFn: ({ pageParam }) =>
      panelRequest<EventCertificateList>(`${ev(orgId, eventId)}/certificates`, {
        query: {
          needs_check: needsCheck ? "true" : undefined,
          q: q || undefined,
          cursor: pageParam,
          limit: 50,
        },
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.pagination?.next_cursor ?? undefined,
    enabled: authed && Boolean(orgId && eventId),
    placeholderData: keepPreviousData,
  });
}

export type ReissueInput = { id: string; reason_code: ReissueReason; recipient_name?: string };

export function useReissueCertificate(orgId: string, eventId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: ReissueInput) =>
      panelRequest<CertificateReissueResult>(
        `${org(orgId)}/certificates/${encodeURIComponent(id)}/reissue`,
        { method: "POST", body },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ek.certificatesAll(orgId, eventId) });
      void qc.invalidateQueries({ queryKey: pk.closeInfo(orgId, eventId) });
      void qc.invalidateQueries({ queryKey: pk.participantsAll(orgId, eventId) });
    },
  });
}
