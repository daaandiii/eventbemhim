import type { components } from "@/api/schema";
import type { LedgerEntry } from "@/features/panel/types";

/*
 * Tipe keuangan panel (fase 2b) diturunkan dari schema.d.ts (openapi worktree prod-ready). Enum
 * yang bisa bertambah setelah review backend dilonggarkan ke string agar nilai tak dikenal tetap
 * dirender netral, bukan memecah tipe.
 */

type S = components["schemas"];

/** Bentuk pagination bersama; total dan next_cursor bisa hilang pada respons lama. */
export type FinancePagination = {
  next_cursor?: string | null;
  limit?: number;
  total?: number | null;
};

export type RefundCase = Omit<
  S["Refund"],
  "status" | "reason" | "registration_status" | "payment_status"
> & {
  status: S["Refund"]["status"] | (string & {});
  reason: S["Refund"]["reason"] | (string & {});
  registration_status?: S["Refund"]["registration_status"] | (string & {});
  payment_status?: S["Refund"]["payment_status"] | (string & {});
};

export type RefundCaseList = { items: RefundCase[]; pagination?: FinancePagination };

export type RefundStatusFilter = "pending" | "completed" | "declined";

export type RefundDecisionInput = S["RefundDecision"];
export type RefundDecisionResult = S["RefundDecisionResult"];

export type ReviewAction = S["PaymentReviewAction"]["action"];

export type PaymentReviewItem = Omit<S["PaymentReviewItem"], "status" | "allowed_actions"> & {
  status: S["PaymentReviewItem"]["status"] | (string & {});
  allowed_actions: (ReviewAction | (string & {}))[];
};

export type PaymentReviewList = { items: PaymentReviewItem[]; pagination?: FinancePagination };

export type PaymentReviewResult = Omit<S["PaymentReviewResult"], "item"> & {
  item?: PaymentReviewItem;
};

export type FinanceSummary = S["FinanceSummary"];
export type FinanceSummaryEntry = S["FinanceSummaryEntry"];

export type PaymentReceipt = Omit<S["PaymentReceipt"], "status" | "source"> & {
  status: S["PaymentReceipt"]["status"] | (string & {});
  source: S["PaymentReceipt"]["source"] | (string & {});
};

export type LedgerReconciliation = S["LedgerReconciliation"];
export type ReconciliationCheck = LedgerReconciliation["checks"][number];

export type FundsSource = "merchant" | "manual";

export type PayoutInput = {
  amount: number;
  description: string;
  event_id?: string;
  occurred_at?: string;
  funds_source: FundsSource;
};

export type PayoutResult = S["LedgerManualResult"];

/** Entri buku kas panel lama + funds_source (hanya payout dan pembaliknya). */
export type FinanceLedgerEntry = LedgerEntry & { funds_source?: FundsSource | (string & {}) };
