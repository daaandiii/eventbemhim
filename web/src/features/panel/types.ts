import type { Journey } from "@/api/types";

/**
 * Tipe respons panel panitia, ditulis dari handler backend yang sebenarnya
 * (backend/internal/{registration,events,attendance,certificate,ledger,auditapi,stream}).
 * Beberapa endpoint belum ada atau berbeda di schema.d.ts (lihat docs/decisions/w-panel.md).
 */

export type OrgRef = { id: string; slug: string; name: string; short_code?: string };

export type Membership = {
  org_id: string;
  org_slug: string;
  org_name: string;
  /** Peran panitia (BL-60): ketua | bendahara | sekretaris | gerbang | anggota. */
  role?: string;
  added_at: string;
};

export type PanelMe = {
  id: string;
  email: string;
  full_name: string;
  is_admin: boolean;
  is_demo: boolean;
  memberships: Membership[] | null;
};

export type AdminOrg = {
  id: string;
  slug: string;
  name: string;
  short_code: string;
  member_count: number;
};

export type Milestone =
  | "registered"
  | "paid"
  | "ticket_issued"
  | "checked_in"
  | "certificate_issued";

export type FunnelStep = { milestone: Milestone; count: number };

export type EventStatus = "draft" | "published" | "closed" | "cancelled";

export type UpcomingEvent = {
  id: string;
  org: OrgRef;
  slug: string;
  title: string;
  status: EventStatus;
  starts_at: string;
  ends_at: string;
  timezone: string;
  capacity: number;
  seats_taken: number;
  seats_available: number;
  price_idr: number;
  is_free: boolean;
};

export type StuckStage = {
  stage: "payment_hold_lapsed" | "ticket_pending" | "pass_unsynced" | string;
  count: number;
};

export type DashboardSummary = {
  org: OrgRef;
  events_active: number;
  registrations_total: number;
  confirmed_total: number;
  checked_in_total: number;
  certificates_total: number;
  revenue_net_idr: number;
  funnel: FunnelStep[];
  upcoming_events: UpcomingEvent[];
  stuck: StuckStage[];
};

export type Signatory = { name: string; title: string };

export type OrgEvent = UpcomingEvent & {
  summary: string | null;
  description: string | null;
  venue: string | null;
  registration_opens_at: string | null;
  registration_closes_at: string | null;
  close_grace_minutes: number;
  cert_title: string;
  cert_signatories: Signatory[] | null;
  requires_npm: boolean;
  allow_minors: boolean;
  version: number;
  created_at: string;
  updated_at: string;
  closed_at: string | null;
};

export type Pagination = { next_cursor: string | null; limit: number; total?: number | null };

export type EventInput = {
  slug?: string;
  title?: string;
  summary?: string | null;
  description?: string | null;
  venue?: string | null;
  starts_at?: string;
  ends_at?: string;
  timezone?: string;
  capacity?: number;
  price_idr?: number;
  cert_title?: string;
  cert_signatories?: Signatory[];
  requires_npm?: boolean;
  allow_minors?: boolean;
};

export type EventPatch = EventInput & {
  version: number;
  status?: "draft" | "published" | "cancelled";
};

export type RegStatus = "pending_payment" | "confirmed" | "expired" | "cancelled" | "refunded";

export type ParticipantRow = {
  registration_id: string;
  user_id: string;
  full_name: string;
  email_masked: string;
  status: RegStatus;
  journey: Journey;
  certificate_name: string | null;
  checked_in_at: string | null;
  registered_at: string;
};

export type SourceSystem = "core" | "absensi" | "tripay" | "worker";

export type TimelineItem = {
  at: string;
  action: string;
  title: string;
  source_system: SourceSystem | string;
  request_id: string | null;
  correlation_id: string | null;
  audit_seq: number | null;
};

export type P360Payment = {
  id: string;
  status: string;
  method: string;
  amount_idr: number;
  total_idr: number;
  merchant_ref: string;
  expires_at: string | null;
  paid_at: string | null;
  simulated: boolean;
  created_at: string;
};

export type P360Attendance = {
  id: string;
  ticket_id: string;
  source: string;
  entry_method: string;
  external_scan_id: string | null;
  scanned_at: string;
  received_at: string;
};

export type P360Registration = {
  registration: {
    id: string;
    event: {
      id: string;
      slug: string;
      title: string;
      starts_at: string;
      ends_at: string;
      status: string;
    };
    status: RegStatus;
    amount_idr: number;
    certificate_name: string | null;
    journey: Journey;
    ticket: {
      id: string;
      status: string;
      version: number;
      ready_to_scan: boolean;
      issued_at: string;
    } | null;
    certificate: {
      id: string;
      serial: string;
      issued_at: string;
      revoked_at: string | null;
      verify_url?: string;
    } | null;
    created_at: string;
  };
  payments: P360Payment[];
  attendance: P360Attendance | null;
};

export type Participant360 = {
  user: { id: string; full_name: string; email_masked: string; npm_masked: string | null };
  registrations: P360Registration[];
  timeline: TimelineItem[];
  generated_at: string;
};

export type DeviceStatus = "pending_enroll" | "active" | "revoked" | "expired";

export type Device = {
  id: string;
  event_ref: string;
  label: string;
  status: DeviceStatus | string;
  valid_from: string;
  valid_until: string;
  revoked_at: string | null;
  last_seen_at: string | null;
  created_at: string;
};

export type DeviceCreated = {
  device: Device;
  enroll_token: string;
  enroll_code: string;
  enroll_expires_at: string;
  enroll_url: string;
};

export type ScanResult =
  | "VALID"
  | "ALREADY_RECORDED"
  | "DUPLIKAT"
  | "SALAH_EVENT"
  | "DICABUT"
  | "BELUM_DIBUKA"
  | "KEDALUWARSA"
  | "TIDAK_DIKENAL"
  | "INVALID_FORMAT";

export type RecentScan = {
  scan_id: string;
  ticket_ref: string | null;
  event_ref: string;
  device_id: string;
  device_label: string;
  result: ScanResult | string;
  reason: string | null;
  entry_method: string;
  scanned_at: string;
  received_at: string;
};

export type AttendanceSummary = {
  event_id: string;
  event_status: EventStatus;
  confirmed: number;
  attended: number;
  not_attended: number;
  rejections: number;
  tickets_unsynced: number;
  certificates: number;
  last_scan_at: string | null;
  by_entry_method: Record<string, number> | null;
  generated_at: string;
};

export type CloseInfo = {
  event_id: string;
  status: EventStatus;
  closed_at: string | null;
  ends_at: string;
  auto_close_at: string;
  attended: number;
  absent: number;
  names_to_check: number;
  tickets_unsynced: number;
  certificates_issued: number;
  messages: string[] | null;
};

export type LedgerKind = "ticket_income" | "fee" | "sponsor" | "expense" | "refund" | string;

export type LedgerEntry = {
  id: string;
  org_id: string;
  event_id: string | null;
  event_title?: string | null;
  amount: number;
  direction: "in" | "out";
  kind: LedgerKind;
  source_type: string;
  source_id: string;
  reverses_entry_id: string | null;
  reversed_by?: string | null;
  description: string;
  occurred_at: string;
  created_at: string;
};

export type LedgerList = {
  items: LedgerEntry[];
  summary: { total_in: number; total_out: number; net: number };
  next_before: string | null;
};

export type ManualEntryInput = {
  amount: number;
  description: string;
  event_id?: string;
  occurred_at?: string;
};

export type Refund = {
  id: string;
  payment_id: string;
  registration_id: string;
  event_id: string;
  event_title: string;
  participant_name: string;
  merchant_ref: string;
  payment_method: string;
  amount: number;
  reason: string;
  status: "pending" | "completed" | string;
  method: string | null;
  note: string | null;
  completed_at: string | null;
  created_at: string;
};

export type AuditItem = {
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
  details: unknown;
};

export type AuditList = { items: AuditItem[]; next_before_seq: number | null };

export type AuditFilter = {
  action?: string;
  source_system?: string;
  event_id?: string;
  subject_user_id?: string;
};

export type StreamTicket = { ticket: string; expires_at: string; url: string };
