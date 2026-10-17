import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { ApiError, authFetch, requestJson } from "@/api/client";
import type { components } from "@/api/schema";

/**
 * Klien admin `/api/v1/admin/…`. Tipe lama diketik manual dari kode backend (internal/admin,
 * internal/ops, internal/auditapi); tipe fase 2b diturunkan dari schema.d.ts dengan enum
 * dilonggarkan ke string agar nilai baru dari server tetap dirender netral.
 */

export type CursorPage<T> = {
  items: T[];
  pagination: { next_cursor: string | null; limit: number; total?: number | null };
};

export type AdminUser = {
  id: string;
  email: string;
  full_name: string;
  npm: string | null;
  role: "participant" | "admin";
  email_verified: boolean;
  has_password: boolean;
  google_linked: boolean;
  is_demo: boolean;
  created_at: string;
  erased_at: string | null;
};

export type AdminOrg = {
  id: string;
  slug: string;
  name: string;
  short_code: string;
  logo_url: string | null;
  member_count: number;
  created_at: string;
};

export type OrgMember = {
  org_id: string;
  user_id: string;
  email: string;
  full_name: string;
  /** Peran panitia (BL-60). */
  role?: string;
  added_by: string | null;
  added_at: string;
};

export type HealthCheck = {
  name: string;
  status: "ok" | "degraded" | "down" | "disabled";
  detail?: string;
  latency_ms: number;
};

export type HealthReport = {
  status: "ok" | "degraded";
  checked_at: string;
  checks: HealthCheck[];
  config: {
    mail_delivery: string;
    tripay_callback_verify: string;
    db_least_privilege: boolean | null;
  };
};

export type QueueInfo = {
  name: string;
  type: string;
  state: string;
  messages: number;
  messages_ready: number;
  messages_unacknowledged: number;
  consumers: number;
  is_dlq: boolean;
  original_queue?: string;
};

export type QueuesResponse = { queues: QueueInfo[]; checked_at: string };

export type DlqMessage = {
  message_id: string;
  type: string;
  correlation_id?: string;
  attempt: number;
  origin_queue?: string;
  last_error?: string;
  death_reason?: string;
  timestamp?: string;
  payload: Record<string, unknown> | null;
};

export type DlqPeek = { queue: string; dlq: string; messages: DlqMessage[] };

export type RequeueResult = {
  queue: string;
  requeued: number;
  message_ids: string[];
  warning?: string;
};

export type FlowCheck = { key: string; label: string; count: number };

type S = components["schemas"];

/** Rincian email 24 jam per status + suppress_reason (BL-41); status dibiarkan string (toleran). */
export type EmailReasonCount = Omit<S["EmailReasonCount"], "status" | "level"> & {
  status: string;
  level: string;
};
export type EmailWarning = Omit<S["EmailWarning"], "level"> & { level: string };

export type FlowsResponse = {
  checked_at: string;
  flows: FlowCheck[];
  emails_24h: Record<string, number>;
  email_breakdown_24h?: EmailReasonCount[];
  email_warnings?: EmailWarning[];
  config: { mail_delivery?: string; tripay_callback_verify?: string };
};

/** Permintaan hak subjek UU PDP (BL-80); kind/status toleran terhadap nilai baru. */
export type DsrKind = S["DsrRequest"]["kind"];
export type DsrStatus = S["DsrRequest"]["status"];
export type DsrRequest = Omit<S["DsrRequest"], "kind" | "status"> & {
  kind: DsrKind | (string & {});
  status: DsrStatus | (string & {});
};
export type DsrList = {
  items: DsrRequest[];
  pagination: { next_cursor: string | null; limit: number; total?: number | null };
  summary: { open: number; overdue: number };
};
export type DsrCreate = Omit<S["DsrRequestCreate"], "kind"> & { kind: string };
export type DsrUpdate = { status?: string; note?: string | null };
export type DsrFilter = "open" | "received" | "in_progress" | "completed" | "rejected" | "";

export type PaymentReviewItem = S["PaymentReviewItem"];
export type PaymentReviewPage = {
  items: PaymentReviewItem[];
  pagination: { next_cursor: string | null; limit: number; total?: number | null };
};
export type PaymentReviewFilter = { org_id: string; state: "open" | "resolved"; event_id: string };

export type ReconciliationItem = Omit<
  S["PaymentReconciliationItem"],
  "kind" | "severity" | "action"
> & { kind: string; severity: string; action: string };
export type Reconciliation = Omit<
  S["PaymentReconciliation"],
  "status" | "items" | "source" | "payment_mode" | "summary"
> & {
  status: S["PaymentReconciliation"]["status"] | (string & {});
  source: string;
  payment_mode: string;
  items: ReconciliationItem[];
  /** other_mode ada di backend (reconcile.go) tapi belum di openapi; semua angka toleran hilang. */
  summary: Partial<S["PaymentReconciliation"]["summary"]> & { other_mode?: number };
};
export type ReconciliationList = { items: Reconciliation[] };
export type ReconciliationStarted = S["PaymentReconciliationStarted"];

export type AuditEntry = {
  seq: number;
  ts: string;
  actor_type: string;
  actor_id: string | null;
  source_system: string;
  action: string;
  entity_type: string | null;
  entity_id: string | null;
  subject_user_id: string | null;
  org_id: string | null;
  event_id: string | null;
  request_id: string | null;
  correlation_id: string | null;
  ip_trunc?: string | null;
  details: unknown;
};

export type AuditPage = { items: AuditEntry[]; next_before_seq: number | null };

export type AuditVerify = {
  valid: boolean;
  valid_until_seq: number;
  first_broken_seq: number | null;
  head: { seq: number; last_mac: string };
  checkpoint_ok: boolean;
  checkpoint_seq: number;
  checked_at: string;
};

export type AuditFilter = { action?: string; entity_type?: string; source_system?: string };

const A = "/api/v1/admin";

export const adminKeys = {
  users: (q: string, role: string) => ["admin", "users", q, role] as const,
  orgs: ["admin", "orgs"] as const,
  members: (orgId: string) => ["admin", "orgs", orgId, "members"] as const,
  health: ["admin", "health"] as const,
  queues: ["admin", "queues"] as const,
  dlq: (queue: string) => ["admin", "dlq", queue] as const,
  flows: ["admin", "flows"] as const,
  audit: (f: AuditFilter) =>
    ["admin", "audit", f.action ?? "", f.entity_type ?? "", f.source_system ?? ""] as const,
  verify: ["admin", "audit-verify"] as const,
  dsrAll: ["admin", "dsr"] as const,
  dsrList: (status: DsrFilter) => ["admin", "dsr", "list", status] as const,
  dsr: (id: string) => ["admin", "dsr", "item", id] as const,
  reviews: (f: PaymentReviewFilter) =>
    ["admin", "payment-review", f.org_id, f.state, f.event_id] as const,
  reconciliations: ["admin", "reconciliations"] as const,
};

export function useAdminUsers(q: string, role: string) {
  return useInfiniteQuery({
    queryKey: adminKeys.users(q, role),
    initialPageParam: "",
    queryFn: ({ pageParam }) =>
      requestJson<CursorPage<AdminUser>>(`${A}/users`, {
        query: { q, role, cursor: pageParam, limit: "50" },
      }),
    getNextPageParam: (last) => last.pagination.next_cursor ?? undefined,
    placeholderData: keepPreviousData,
  });
}

export function useAdminOrgs() {
  return useQuery({
    queryKey: adminKeys.orgs,
    queryFn: () => requestJson<CursorPage<AdminOrg>>(`${A}/orgs`, { query: { limit: "200" } }),
  });
}

export function useCreateOrg() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: { name: string; slug: string; short_code: string }) =>
      requestJson<AdminOrg>(`${A}/orgs`, { method: "POST", body }),
    onSuccess: () => client.invalidateQueries({ queryKey: adminKeys.orgs }),
  });
}

export function useOrgMembers(orgId: string) {
  return useQuery({
    queryKey: adminKeys.members(orgId),
    queryFn: () =>
      requestJson<CursorPage<OrgMember>>(`${A}/orgs/${encodeURIComponent(orgId)}/members`),
    enabled: orgId !== "",
  });
}

export function useAddMember(orgId: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: string | { email: string; role?: string }) => {
      const body = typeof input === "string" ? { email: input } : input;
      return requestJson<OrgMember>(`${A}/orgs/${encodeURIComponent(orgId)}/members`, {
        method: "POST",
        // Tanpa role: server memilih ketua bila org belum punya ketua, selain itu anggota.
        body: body.role ? body : { email: body.email },
      });
    },
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: adminKeys.members(orgId) });
      void client.invalidateQueries({ queryKey: adminKeys.orgs });
    },
  });
}

export function useRemoveMember(orgId: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (userId: string) =>
      requestJson<void>(
        `${A}/orgs/${encodeURIComponent(orgId)}/members/${encodeURIComponent(userId)}`,
        { method: "DELETE" },
      ),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: adminKeys.members(orgId) });
      void client.invalidateQueries({ queryKey: adminKeys.orgs });
    },
  });
}

export function useHealth() {
  return useQuery({
    queryKey: adminKeys.health,
    queryFn: () => requestJson<HealthReport>(`${A}/system/health`),
    refetchInterval: 30_000,
  });
}

export function useQueues() {
  return useQuery({
    queryKey: adminKeys.queues,
    queryFn: () => requestJson<QueuesResponse>(`${A}/queues`),
    refetchInterval: 15_000,
    retry: false,
  });
}

export function useDlqPeek(queue: string | null) {
  return useQuery({
    queryKey: adminKeys.dlq(queue ?? ""),
    queryFn: () =>
      requestJson<DlqPeek>(`${A}/queues/${encodeURIComponent(queue ?? "")}/dlq`, {
        query: { limit: "20" },
      }),
    enabled: queue !== null,
    staleTime: 0,
    gcTime: 0,
  });
}

export function useRequeue(queue: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (messageIds: string[] | null) =>
      requestJson<RequeueResult>(`${A}/queues/${encodeURIComponent(queue)}/requeue`, {
        method: "POST",
        body: messageIds ? { message_ids: messageIds } : { limit: 100 },
      }),
    onSettled: () => {
      void client.invalidateQueries({ queryKey: adminKeys.dlq(queue) });
      void client.invalidateQueries({ queryKey: adminKeys.queues });
      void client.invalidateQueries({ queryKey: adminKeys.flows });
    },
  });
}

export function useFlows() {
  return useQuery({
    queryKey: adminKeys.flows,
    queryFn: () => requestJson<FlowsResponse>(`${A}/integrations/flows`),
    refetchInterval: 30_000,
  });
}

export function useAudit(filter: AuditFilter) {
  return useInfiniteQuery({
    queryKey: adminKeys.audit(filter),
    initialPageParam: "",
    queryFn: ({ pageParam }) =>
      requestJson<AuditPage>(`${A}/audit`, {
        query: { ...filter, before_seq: pageParam, limit: "50" },
      }),
    getNextPageParam: (last) => (last.next_before_seq ? String(last.next_before_seq) : undefined),
    placeholderData: keepPreviousData,
  });
}

export function useVerifyAudit() {
  return useMutation({
    mutationFn: () => requestJson<AuditVerify>(`${A}/audit/verify`),
  });
}

// ---------------------------------------------------------------------------
// Permintaan hak subjek (DSR, BL-80): /admin/dsr-requests

/** Daftar DSR berhalaman cursor; ringkasan open/overdue dari halaman pertama. */
export function useDsrList(status: DsrFilter) {
  return useInfiniteQuery({
    queryKey: adminKeys.dsrList(status),
    initialPageParam: "",
    queryFn: ({ pageParam }) =>
      requestJson<DsrList>(`${A}/dsr-requests`, {
        query: { status, cursor: pageParam, limit: "50" },
      }),
    getNextPageParam: (last) => last.pagination.next_cursor ?? undefined,
    placeholderData: keepPreviousData,
    // Setiap akses daftar diaudit server (admin.dsr.listed); hindari refetch berulang.
    staleTime: 60_000,
  });
}

export function useDsr(id: string) {
  return useQuery({
    queryKey: adminKeys.dsr(id),
    queryFn: () => requestJson<DsrRequest>(`${A}/dsr-requests/${encodeURIComponent(id)}`),
    enabled: id !== "",
    staleTime: 30_000,
  });
}

export function useCreateDsr() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: DsrCreate) =>
      requestJson<DsrRequest>(`${A}/dsr-requests`, { method: "POST", body }),
    onSuccess: (row) => {
      client.setQueryData(adminKeys.dsr(row.id), row);
      void client.invalidateQueries({ queryKey: adminKeys.dsrAll });
    },
  });
}

function useDsrWrite<V>(id: string, fn: (vars: V) => Promise<DsrRequest>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (row) => {
      client.setQueryData(adminKeys.dsr(id), row);
      void client.invalidateQueries({ queryKey: ["admin", "dsr", "list"] });
    },
  });
}

export function useUpdateDsr(id: string) {
  return useDsrWrite(id, (body: DsrUpdate) =>
    requestJson<DsrRequest>(`${A}/dsr-requests/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body,
    }),
  );
}

export function useEraseDsr(id: string) {
  return useDsrWrite(id, () =>
    requestJson<DsrRequest>(`${A}/dsr-requests/${encodeURIComponent(id)}/erase`, {
      method: "POST",
      body: { confirm: "HAPUS" },
    }),
  );
}

/** Nama berkas dari Content-Disposition (filename*= atau filename=), atau cadangan. */
export function filenameFromDisposition(header: string | null, fallback: string): string {
  if (!header) return fallback;
  const star = /filename\*\s*=\s*(?:UTF-8'')?([^;]+)/i.exec(header);
  if (star?.[1]) {
    try {
      return decodeURIComponent(star[1].trim().replace(/^"|"$/g, ""));
    } catch {
      // jatuh ke filename=
    }
  }
  const plain = /filename\s*=\s*"?([^";]+)"?/i.exec(header);
  const name = plain?.[1]?.trim();
  // Hanya nama dasar: buang komponen path bila ada.
  return name ? (name.split(/[\\/]/).pop() ?? fallback) : fallback;
}

/** Unduh ekspor data subjek (JSON ber-Bearer); nama berkas dari Content-Disposition. */
export async function downloadDsrExport(id: string): Promise<string> {
  const base = typeof window === "undefined" ? "http://localhost" : window.location.origin;
  let res: Response;
  try {
    res = await authFetch(
      new Request(`${base}${A}/dsr-requests/${encodeURIComponent(id)}/export`, {
        headers: { Accept: "application/json" },
        credentials: "include",
      }),
    );
  } catch {
    throw new ApiError(0, { code: "NETWORK" });
  }
  if (!res.ok) {
    let problem = {};
    try {
      problem = (await res.json()) as object;
    } catch {
      // badan bukan JSON
    }
    throw new ApiError(res.status, problem);
  }
  const filename = filenameFromDisposition(
    res.headers.get("Content-Disposition"),
    `data-pribadi-dsr-${id.slice(0, 8)}.json`,
  );
  const blob = await res.blob();
  if (typeof URL.createObjectURL === "function") {
    const href = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = href;
    link.download = filename;
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(href), 1000);
  }
  return filename;
}

// ---------------------------------------------------------------------------
// Tinjauan pembayaran semua org dan rekonsiliasi Tripay (BL-58)

export function useAdminPaymentReviews(filter: PaymentReviewFilter) {
  return useInfiniteQuery({
    queryKey: adminKeys.reviews(filter),
    initialPageParam: "",
    queryFn: ({ pageParam }) =>
      requestJson<PaymentReviewPage>(`${A}/payments/review`, {
        query: { ...filter, cursor: pageParam, limit: "50" },
      }),
    getNextPageParam: (last) => last.pagination.next_cursor ?? undefined,
    placeholderData: keepPreviousData,
  });
}

export function useReconciliations() {
  return useQuery({
    queryKey: adminKeys.reconciliations,
    queryFn: () =>
      requestJson<ReconciliationList>(`${A}/payments/reconciliations`, {
        query: { limit: "14" },
      }),
  });
}

export function useRunReconciliation() {
  return useMutation({
    /** null: days tidak dikirim, server memakai PAYMENT_RECONCILE_DAYS. */
    mutationFn: (days: number | null) =>
      requestJson<ReconciliationStarted>(`${A}/payments/reconciliations`, {
        method: "POST",
        query: { days: days === null ? undefined : String(days) },
      }),
  });
}
