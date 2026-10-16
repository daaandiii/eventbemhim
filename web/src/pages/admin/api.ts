import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { requestJson } from "@/api/client";

/**
 * Klien admin `/api/v1/admin/…`. Bentuk respons diketik manual dari kode backend
 * (internal/admin, internal/ops, internal/auditapi) karena schema.d.ts milik agen lain.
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

export type FlowsResponse = {
  checked_at: string;
  flows: FlowCheck[];
  emails_24h: Record<string, number>;
  config: { mail_delivery: string; tripay_callback_verify: string };
};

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
    mutationFn: (email: string) =>
      requestJson<OrgMember>(`${A}/orgs/${encodeURIComponent(orgId)}/members`, {
        method: "POST",
        body: { email },
      }),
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
