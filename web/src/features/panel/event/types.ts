import type { components } from "@/api/schema";
import type { CloseInfo, EventInput, OrgEvent } from "@/features/panel/types";

/**
 * Tipe fase 2b jalur panel-event, diturunkan dari schema.d.ts (openapi worktree prod-ready)
 * tetapi dilonggarkan: enum yang bisa bertambah setelah review backend dibaca sebagai string
 * agar nilai tak dikenal dirender netral, dan field baru dibuat opsional.
 */
type S = components["schemas"];

export type EventPoster = S["EventPoster"];
export type EventContact = S["EventContact"];

/** Peringatan non-blokir pada respons POST/PATCH event; kode tak dikenal tetap ditampilkan. */
export type EventWarning = { code: S["EventWarning"]["code"] | (string & {}); message: string };

export type ContactValues = {
  contact_name?: string | null;
  contact_whatsapp?: string | null;
  contact_email?: string | null;
  group_link?: string | null;
};

/** Event panel plus field fase 1 prod-ready (semua opsional: backend lama tidak mengirimnya). */
export type OrgEventX = OrgEvent &
  ContactValues & {
    contact?: EventContact | null;
    poster?: EventPoster | null;
    warnings?: EventWarning[];
    cancelled_at?: string | null;
    cancel_reason?: string | null;
  };

export type OrgContact = ContactValues & { updated_at?: string | null };

export type CloseInfoX = CloseInfo & {
  starts_at?: string;
  can_close?: boolean;
  early_close?: boolean;
};

export type EventCancelInfo = S["EventCancelInfo"];
export type EventCancelResult = Omit<S["EventCancelResult"], "event"> & { event: OrgEventX };

export type EventCertificate = Omit<S["EventCertificate"], "status"> & {
  status: S["EventCertificate"]["status"] | (string & {});
};

export type EventCertificateList = {
  items: EventCertificate[];
  pagination: { next_cursor: string | null; limit: number; total?: number | null };
  total_count?: number;
  needs_check_count?: number;
};

export type ReissueReason = S["CertificateReissue"]["reason_code"];

export type CertificateReissueResult = {
  certificate_id: string;
  version: number;
  certificate?: EventCertificate;
};

/** Masukan POST/PATCH event fase 2b: EventInput + kontak + jendela pendaftaran. */
export type EventInputX = EventInput &
  ContactValues & {
    registration_opens_at?: string | null;
    registration_closes_at?: string | null;
  };
