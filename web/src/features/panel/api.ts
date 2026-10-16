import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { ApiError, authFetch, downloadWithAuth } from "@/api/client";
import type { Problem } from "@/api/types";
import { useAuth } from "@/auth/store";
import { t } from "@/copy/id";
import type {
  AdminOrg,
  AttendanceSummary,
  AuditFilter,
  AuditList,
  CloseInfo,
  DashboardSummary,
  Device,
  DeviceCreated,
  EventInput,
  EventPatch,
  EventStatus,
  LedgerList,
  ManualEntryInput,
  OrgEvent,
  Pagination,
  PanelMe,
  Participant360,
  ParticipantRow,
  RecentScan,
  Refund,
  RegStatus,
  StreamTicket,
} from "@/features/panel/types";

/**
 * Klien panel terketik lokal. Memakai authFetch (Bearer + refresh) dari klien bersama tanpa
 * mengubahnya; dipakai karena beberapa endpoint backend belum/berbeda di OpenAPI (close info,
 * ledger sponsor/expense, refunds mark-completed, stream ticket org).
 */

const API = "/api/v1";

function origin(): string {
  return typeof window === "undefined" ? "" : window.location.origin;
}

type Query = Record<string, string | number | undefined | null>;

function withQuery(path: string, query?: Query): string {
  if (!query) return path;
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined && v !== null && v !== "") params.set(k, String(v));
  }
  const qs = params.toString();
  return qs ? `${path}?${qs}` : path;
}

/** Panggil API core: JSON masuk/keluar, galat RFC 9457 dilempar sebagai ApiError. */
export async function panelRequest<T>(
  path: string,
  init: { method?: string; body?: unknown; query?: Query } = {},
): Promise<T> {
  const headers = new Headers({ Accept: "application/json" });
  let body: string | undefined;
  if (init.body !== undefined) {
    headers.set("Content-Type", "application/json");
    body = JSON.stringify(init.body);
  }
  let res: Response;
  try {
    res = await authFetch(
      new Request(`${origin()}${withQuery(`${API}${path}`, init.query)}`, {
        method: init.method ?? "GET",
        headers,
        body,
        credentials: "include",
      }),
    );
  } catch {
    throw new ApiError(0, { code: "NETWORK", detail: t("err.offline") });
  }
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  let data: unknown;
  try {
    data = text ? JSON.parse(text) : undefined;
  } catch {
    data = undefined;
  }
  if (!res.ok) {
    const problem = (data && typeof data === "object" ? data : {}) as Partial<Problem>;
    throw new ApiError(res.status, problem);
  }
  return data as T;
}

/** Ambil PDF/berkas biner sebagai Blob (POST pratinjau sertifikat). */
export async function panelBlob(path: string, body?: unknown): Promise<Blob> {
  const headers = new Headers({ Accept: "application/pdf, application/problem+json" });
  if (body !== undefined) headers.set("Content-Type", "application/json");
  const res = await authFetch(
    new Request(`${origin()}${API}${path}`, {
      method: "POST",
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      credentials: "include",
    }),
  );
  if (!res.ok) {
    let problem: Partial<Problem> = {};
    try {
      problem = (await res.json()) as Partial<Problem>;
    } catch {
      // bukan JSON
    }
    throw new ApiError(res.status, problem);
  }
  return res.blob();
}

const org = (orgId: string) => `/orgs/${encodeURIComponent(orgId)}`;
const ev = (orgId: string, eventId: string) =>
  `${org(orgId)}/events/${encodeURIComponent(eventId)}`;

export const pk = {
  me: ["panel", "me"] as const,
  adminOrgs: ["panel", "admin-orgs"] as const,
  dashboard: (o: string) => ["panel", o, "dashboard"] as const,
  events: (o: string, status: string) => ["panel", o, "events", status] as const,
  eventsAll: (o: string) => ["panel", o, "events"] as const,
  event: (o: string, e: string) => ["panel", o, "event", e] as const,
  participants: (o: string, e: string, status: string, q: string) =>
    ["panel", o, "event", e, "participants", status, q] as const,
  participantsAll: (o: string, e: string) => ["panel", o, "event", e, "participants"] as const,
  p360: (o: string, u: string) => ["panel", o, "p360", u] as const,
  gates: (o: string, e: string) => ["panel", o, "event", e, "gates"] as const,
  scans: (o: string, e: string) => ["panel", o, "event", e, "scans"] as const,
  summary: (o: string, e: string) => ["panel", o, "event", e, "summary"] as const,
  closeInfo: (o: string, e: string) => ["panel", o, "event", e, "close"] as const,
  ledger: (o: string, e: string) => ["panel", o, "ledger", e] as const,
  ledgerAll: (o: string) => ["panel", o, "ledger"] as const,
  refunds: (o: string, s: string) => ["panel", o, "refunds", s] as const,
  refundsAll: (o: string) => ["panel", o, "refunds"] as const,
  audit: (o: string, f: AuditFilter) => ["panel", o, "audit", f] as const,
};

function useAuthed(): boolean {
  return useAuth().status === "authenticated";
}

export function usePanelMe() {
  const authed = useAuthed();
  return useQuery({
    queryKey: pk.me,
    queryFn: () => panelRequest<PanelMe>("/me"),
    enabled: authed,
  });
}

/** Admin boleh membuka semua org (akses lintas org diaudit backend). */
export function useAdminOrgs(enabled: boolean) {
  return useQuery({
    queryKey: pk.adminOrgs,
    queryFn: () => panelRequest<{ items: AdminOrg[] }>("/admin/orgs", { query: { limit: 200 } }),
    enabled,
  });
}

export function useDashboard(orgId: string) {
  const authed = useAuthed();
  return useQuery({
    queryKey: pk.dashboard(orgId),
    queryFn: () => panelRequest<DashboardSummary>(`${org(orgId)}/dashboard`),
    enabled: authed && Boolean(orgId),
    refetchInterval: 30_000,
  });
}

export function useOrgEvents(orgId: string, status: EventStatus | "" = "") {
  const authed = useAuthed();
  return useQuery({
    queryKey: pk.events(orgId, status),
    queryFn: () =>
      panelRequest<{ items: OrgEvent[]; pagination: Pagination }>(`${org(orgId)}/events`, {
        query: { status: status || undefined, limit: 200 },
      }),
    enabled: authed && Boolean(orgId),
    placeholderData: keepPreviousData,
  });
}

export function useOrgEvent(orgId: string, eventId: string) {
  const authed = useAuthed();
  return useQuery({
    queryKey: pk.event(orgId, eventId),
    queryFn: () => panelRequest<OrgEvent>(ev(orgId, eventId)),
    enabled: authed && Boolean(orgId && eventId),
  });
}

export function useCreateEvent(orgId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: EventInput) =>
      panelRequest<OrgEvent>(`${org(orgId)}/events`, { method: "POST", body: input }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pk.eventsAll(orgId) });
      void qc.invalidateQueries({ queryKey: pk.dashboard(orgId) });
    },
  });
}

export function useUpdateEvent(orgId: string, eventId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (patch: EventPatch) =>
      panelRequest<OrgEvent>(ev(orgId, eventId), { method: "PATCH", body: patch }),
    onSuccess: (data) => {
      qc.setQueryData(pk.event(orgId, eventId), data);
      void qc.invalidateQueries({ queryKey: pk.eventsAll(orgId) });
      void qc.invalidateQueries({ queryKey: pk.dashboard(orgId) });
    },
  });
}

export function useParticipants(orgId: string, eventId: string, status: RegStatus | "", q: string) {
  const authed = useAuthed();
  return useInfiniteQuery({
    queryKey: pk.participants(orgId, eventId, status, q),
    queryFn: ({ pageParam }) =>
      panelRequest<{ items: ParticipantRow[]; pagination: Pagination }>(
        `${ev(orgId, eventId)}/participants`,
        { query: { status: status || undefined, q: q || undefined, cursor: pageParam, limit: 50 } },
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.pagination.next_cursor ?? undefined,
    enabled: authed && Boolean(orgId && eventId),
    placeholderData: keepPreviousData,
  });
}

export function useParticipant360(orgId: string, userId: string) {
  const authed = useAuthed();
  return useQuery({
    queryKey: pk.p360(orgId, userId),
    queryFn: () => panelRequest<Participant360>(`${org(orgId)}/participants/${userId}/360`),
    enabled: authed && Boolean(orgId && userId),
    // Setiap pembukaan diaudit backend: jangan refetch diam-diam saat fokus.
    refetchOnWindowFocus: false,
    staleTime: 60_000,
  });
}

export function useGates(orgId: string, eventId: string, enabled = true) {
  const authed = useAuthed();
  return useQuery({
    queryKey: pk.gates(orgId, eventId),
    queryFn: () => panelRequest<{ items: Device[] }>(`${ev(orgId, eventId)}/gates`),
    enabled: authed && enabled && Boolean(orgId && eventId),
    retry: false,
  });
}

export function useCreateGate(orgId: string, eventId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { label: string; valid_from?: string; valid_until?: string }) =>
      panelRequest<DeviceCreated>(`${ev(orgId, eventId)}/gates`, { method: "POST", body: input }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: pk.gates(orgId, eventId) }),
  });
}

export function useRevokeGate(orgId: string, eventId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (deviceId: string) =>
      panelRequest<void>(`${ev(orgId, eventId)}/gates/${encodeURIComponent(deviceId)}`, {
        method: "DELETE",
      }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: pk.gates(orgId, eventId) }),
  });
}

export function useRecentScans(orgId: string, eventId: string, enabled = true) {
  const authed = useAuthed();
  return useQuery({
    queryKey: pk.scans(orgId, eventId),
    queryFn: () =>
      panelRequest<{ items: RecentScan[] }>(`${ev(orgId, eventId)}/gates/scans`, {
        query: { limit: 20 },
      }),
    enabled: authed && enabled && Boolean(orgId && eventId),
    refetchInterval: 10_000,
    retry: false,
  });
}

export function useAttendanceSummary(orgId: string, eventId: string, intervalMs: number) {
  const authed = useAuthed();
  return useQuery({
    queryKey: pk.summary(orgId, eventId),
    queryFn: () => panelRequest<AttendanceSummary>(`${ev(orgId, eventId)}/attendance-summary`),
    enabled: authed && Boolean(orgId && eventId),
    refetchInterval: intervalMs,
    staleTime: 0,
  });
}

export function useManualCheckin(orgId: string, eventId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { registration_id: string; reason: string }) =>
      panelRequest<{ attendance_id: string; ticket_id: string }>(
        `${ev(orgId, eventId)}/attendances/manual`,
        { method: "POST", body: input },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pk.summary(orgId, eventId) });
      void qc.invalidateQueries({ queryKey: pk.participantsAll(orgId, eventId) });
    },
  });
}

export function useCloseInfo(orgId: string, eventId: string, enabled: boolean) {
  return useQuery({
    queryKey: pk.closeInfo(orgId, eventId),
    queryFn: () => panelRequest<CloseInfo>(`${ev(orgId, eventId)}/close`),
    enabled: enabled && Boolean(orgId && eventId),
    staleTime: 0,
  });
}

export function useCloseEvent(orgId: string, eventId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => panelRequest<CloseInfo>(`${ev(orgId, eventId)}/close`, { method: "POST" }),
    onSuccess: (data) => {
      qc.setQueryData(pk.closeInfo(orgId, eventId), data);
      void qc.invalidateQueries({ queryKey: pk.event(orgId, eventId) });
      void qc.invalidateQueries({ queryKey: pk.eventsAll(orgId) });
      void qc.invalidateQueries({ queryKey: pk.dashboard(orgId) });
      void qc.invalidateQueries({ queryKey: pk.summary(orgId, eventId) });
    },
  });
}

export function previewCertificate(
  orgId: string,
  eventId: string,
  body: { recipient_name?: string },
): Promise<Blob> {
  return panelBlob(`${ev(orgId, eventId)}/certificate/preview`, body);
}

export function useLedger(orgId: string, eventId: string) {
  const authed = useAuthed();
  return useInfiniteQuery({
    queryKey: pk.ledger(orgId, eventId),
    queryFn: ({ pageParam }) =>
      panelRequest<LedgerList>(`${org(orgId)}/ledger`, {
        query: { event_id: eventId || undefined, before: pageParam, limit: 50 },
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_before ?? undefined,
    enabled: authed && Boolean(orgId),
  });
}

export function useAddLedgerEntry(orgId: string, kind: "sponsor" | "expense") {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ManualEntryInput) =>
      panelRequest<{ id: string }>(`${org(orgId)}/ledger/${kind}`, { method: "POST", body: input }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pk.ledgerAll(orgId) });
      void qc.invalidateQueries({ queryKey: pk.dashboard(orgId) });
    },
  });
}

export function exportLedger(orgId: string, eventId: string): Promise<void> {
  const qs = eventId ? `?event_id=${encodeURIComponent(eventId)}` : "";
  const stamp = new Date().toISOString().slice(0, 10).replaceAll("-", "");
  return downloadWithAuth(`${API}${org(orgId)}/ledger/export${qs}`, `buku-kas-${stamp}.csv`);
}

export function useRefunds(orgId: string, status: "pending" | "completed") {
  const authed = useAuthed();
  return useQuery({
    queryKey: pk.refunds(orgId, status),
    queryFn: () =>
      panelRequest<{ items: Refund[] }>(`${org(orgId)}/refunds`, { query: { status } }),
    enabled: authed && Boolean(orgId),
  });
}

export function useCompleteRefund(orgId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { id: string; note: string; method?: string }) =>
      panelRequest<{ id: string; status: string }>(
        `${org(orgId)}/refunds/${encodeURIComponent(input.id)}/mark-completed`,
        { method: "POST", body: { note: input.note, method: input.method || undefined } },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pk.refundsAll(orgId) });
      void qc.invalidateQueries({ queryKey: pk.ledgerAll(orgId) });
    },
  });
}

export function useOrgAudit(orgId: string, filter: AuditFilter) {
  const authed = useAuthed();
  return useInfiniteQuery({
    queryKey: pk.audit(orgId, filter),
    queryFn: ({ pageParam }) =>
      panelRequest<AuditList>(`${org(orgId)}/audit`, {
        query: { ...filter, before_seq: pageParam, limit: 50 },
      }),
    initialPageParam: undefined as number | undefined,
    getNextPageParam: (last) => last.next_before_seq ?? undefined,
    enabled: authed && Boolean(orgId),
  });
}

/** Tiket SSE sekali pakai untuk stream org (akselerator; polling tetap jalur utama). */
export function requestOrgStreamTicket(orgId: string): Promise<StreamTicket> {
  return panelRequest<StreamTicket>(`${org(orgId)}/stream/ticket`, { method: "POST" });
}
