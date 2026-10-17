import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { downloadWithAuth } from "@/api/client";
import { useAuth } from "@/auth/store";
import { panelRequest, pk } from "@/features/panel/api";
import type {
  FinanceSummary,
  LedgerReconciliation,
  PaymentReceipt,
  PaymentReviewList,
  PaymentReviewResult,
  PayoutInput,
  PayoutResult,
  RefundCaseList,
  RefundDecisionInput,
  RefundDecisionResult,
  RefundStatusFilter,
  ReviewAction,
} from "@/features/panel/finance/types";

/*
 * Klien keuangan panel fase 2b: kasus refund, tinjauan pembayaran, ringkasan keuangan event,
 * setoran ke bendahara, rekonsiliasi, dan kuitansi. Memakai panelRequest (Bearer + refresh) dari
 * klien panel bersama. Kunci kueri refund dan ledger memakai awalan pk agar invalidasi halaman
 * lama (Dana, Dasbor) tetap berlaku.
 */

const API = "/api/v1";
const org = (orgId: string) => `/orgs/${encodeURIComponent(orgId)}`;
const ev = (orgId: string, eventId: string) =>
  `${org(orgId)}/events/${encodeURIComponent(eventId)}`;

export const fk = {
  refunds: (o: string, s: string) => [...pk.refundsAll(o), "cases", s] as const,
  refundCount: (o: string, s: string) => [...pk.refundsAll(o), "count", s] as const,
  reviewsAll: (o: string) => ["panel", o, "payment-review"] as const,
  reviews: (o: string, state: string, eventId: string) =>
    ["panel", o, "payment-review", state, eventId] as const,
  reviewCount: (o: string) => ["panel", o, "payment-review", "count"] as const,
  finance: (o: string, e: string) => ["panel", o, "event", e, "finance-summary"] as const,
  reconciliation: (o: string) => [...pk.ledgerAll(o), "reconciliation"] as const,
  receipt: (o: string, p: string) => ["panel", o, "receipt", p] as const,
};

function useAuthed(): boolean {
  return useAuth().status === "authenticated";
}

export const REFUND_PAGE_SIZE = 50;

/** Kasus refund per status, berhalaman cursor (50 per halaman). */
export function useRefundCases(orgId: string, status: RefundStatusFilter) {
  const authed = useAuthed();
  return useInfiniteQuery({
    queryKey: fk.refunds(orgId, status),
    queryFn: ({ pageParam }) =>
      panelRequest<RefundCaseList>(`${org(orgId)}/refunds`, {
        query: { status, limit: REFUND_PAGE_SIZE, cursor: pageParam },
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.pagination?.next_cursor ?? undefined,
    enabled: authed && Boolean(orgId),
  });
}

/** Jumlah kasus untuk lencana tab (limit=1, cukup membaca pagination.total). */
export function useRefundCount(orgId: string, status: RefundStatusFilter) {
  const authed = useAuthed();
  return useQuery({
    queryKey: fk.refundCount(orgId, status),
    queryFn: () =>
      panelRequest<RefundCaseList>(`${org(orgId)}/refunds`, { query: { status, limit: 1 } }),
    select: (d) => (typeof d.pagination?.total === "number" ? d.pagination.total : null),
    enabled: authed && Boolean(orgId),
  });
}

function useInvalidateMoney(orgId: string) {
  const qc = useQueryClient();
  return () => {
    void qc.invalidateQueries({ queryKey: pk.refundsAll(orgId) });
    void qc.invalidateQueries({ queryKey: pk.ledgerAll(orgId) });
    void qc.invalidateQueries({ queryKey: pk.dashboard(orgId) });
    void qc.invalidateQueries({ queryKey: fk.reviewsAll(orgId) });
    void qc.invalidateQueries({
      predicate: (q) =>
        q.queryKey[0] === "panel" &&
        q.queryKey[1] === orgId &&
        q.queryKey.includes("finance-summary"),
    });
  };
}

/** Putuskan kasus: refunded (dikembalikan di luar sistem) atau not_refunded (dengan alasan). */
export function useDecideRefund(orgId: string) {
  const invalidate = useInvalidateMoney(orgId);
  return useMutation({
    mutationFn: (input: { id: string } & RefundDecisionInput) =>
      panelRequest<RefundDecisionResult>(
        `${org(orgId)}/refunds/${encodeURIComponent(input.id)}/decide`,
        {
          method: "POST",
          body: {
            decision: input.decision,
            note: input.note,
            ...(input.decision === "refunded" && input.method ? { method: input.method } : {}),
          },
        },
      ),
    onSettled: invalidate,
  });
}

/** Kasus yang sudah diputuskan tidak dikembalikan lalu ternyata dikembalikan: mark-completed. */
export function useMarkRefundCompleted(orgId: string) {
  const invalidate = useInvalidateMoney(orgId);
  return useMutation({
    mutationFn: (input: { id: string; note: string; method?: string }) =>
      panelRequest<{ id: string; status: string }>(
        `${org(orgId)}/refunds/${encodeURIComponent(input.id)}/mark-completed`,
        {
          method: "POST",
          body: { note: input.note, ...(input.method ? { method: input.method } : {}) },
        },
      ),
    onSettled: invalidate,
  });
}

export const REVIEW_PAGE_SIZE = 50;

/** Antrean tinjauan pembayaran org: state open|resolved, filter event opsional. */
export function usePaymentReviews(orgId: string, state: "open" | "resolved", eventId: string) {
  const authed = useAuthed();
  return useInfiniteQuery({
    queryKey: fk.reviews(orgId, state, eventId),
    queryFn: ({ pageParam }) =>
      panelRequest<PaymentReviewList>(`${org(orgId)}/payments/review`, {
        query: {
          state,
          event_id: eventId || undefined,
          limit: REVIEW_PAGE_SIZE,
          cursor: pageParam,
        },
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.pagination?.next_cursor ?? undefined,
    enabled: authed && Boolean(orgId),
  });
}

export function useReviewAction(orgId: string) {
  const invalidate = useInvalidateMoney(orgId);
  return useMutation({
    mutationFn: (input: { paymentId: string; action: ReviewAction; note?: string }) =>
      panelRequest<PaymentReviewResult>(
        `${org(orgId)}/payments/${encodeURIComponent(input.paymentId)}/review`,
        {
          method: "POST",
          body:
            input.action === "recheck"
              ? { action: "recheck" }
              : { action: input.action, note: input.note },
        },
      ),
    onSettled: invalidate,
  });
}

export function useFinanceSummary(orgId: string, eventId: string) {
  const authed = useAuthed();
  return useQuery({
    queryKey: fk.finance(orgId, eventId),
    queryFn: () => panelRequest<FinanceSummary>(`${ev(orgId, eventId)}/finance-summary`),
    enabled: authed && Boolean(orgId) && Boolean(eventId),
  });
}

function stamp(): string {
  return new Date().toISOString().slice(0, 10).replaceAll("-", "");
}

/** Unduh laporan pembayaran event (CSV untuk spreadsheet, JSON untuk arsip). */
export function exportPayments(
  orgId: string,
  eventId: string,
  format: "csv" | "json",
): Promise<void> {
  return downloadWithAuth(
    `${API}${ev(orgId, eventId)}/payments/export?format=${format}`,
    `pembayaran-${stamp()}.${format}`,
  );
}

export function useRecordPayout(orgId: string) {
  const invalidate = useInvalidateMoney(orgId);
  return useMutation({
    mutationFn: (input: PayoutInput) =>
      panelRequest<PayoutResult>(`${org(orgId)}/ledger/payout`, { method: "POST", body: input }),
    onSuccess: invalidate,
  });
}

export function useReverseEntry(orgId: string) {
  const invalidate = useInvalidateMoney(orgId);
  return useMutation({
    mutationFn: (input: { id: string; note: string }) =>
      panelRequest<{ id: string; reverses_entry_id: string }>(
        `${org(orgId)}/ledger/${encodeURIComponent(input.id)}/reverse`,
        { method: "POST", body: { note: input.note } },
      ),
    onSettled: invalidate,
  });
}

export function useReconciliation(orgId: string) {
  const authed = useAuthed();
  return useQuery({
    queryKey: fk.reconciliation(orgId),
    queryFn: () => panelRequest<LedgerReconciliation>(`${org(orgId)}/ledger/reconciliation`),
    enabled: authed && Boolean(orgId),
  });
}

/** Kuitansi untuk panitia; tiap tampilan diaudit server, jadi tidak diulang otomatis. */
export function useOrgReceipt(orgId: string, paymentId: string) {
  const authed = useAuthed();
  return useQuery({
    queryKey: fk.receipt(orgId, paymentId),
    queryFn: () =>
      panelRequest<PaymentReceipt>(
        `${org(orgId)}/payments/${encodeURIComponent(paymentId)}/receipt`,
      ),
    enabled: authed && Boolean(orgId) && Boolean(paymentId),
    staleTime: Infinity,
    refetchOnWindowFocus: false,
    // Menimpa retry global: tiap permintaan menulis entri audit, jadi galat tidak diulang.
    retry: false,
  });
}
