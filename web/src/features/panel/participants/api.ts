import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { ApiError, authFetch } from "@/api/client";
import type { components } from "@/api/schema";
import type { Problem } from "@/api/types";
import { useAuth } from "@/auth/store";
import { t } from "@/copy/id";
import { pk } from "@/features/panel/api";
import type { Pagination, ParticipantRow, RegStatus } from "@/features/panel/types";

/*
 * Klien jalur panel-peserta (fase 2b): daftar dengan filter kehadiran, ekspor CSV/JSON, status
 * email pendaftaran, kirim ulang email tiket, pembayaran manual, dan pendaftaran di tempat.
 * Kontrak: backend/api/openapi.yaml (exportEventParticipants, getRegistrationEmails,
 * resendTicketEmail, confirmManualPayment, createWalkinRegistration).
 */

type Schemas = components["schemas"];

/** Field enum dilonggarkan menjadi string agar nilai baru dari backend tetap bisa dirender netral. */
export type EmailSummary = Omit<Schemas["EmailSummary"], "state" | "level"> & {
  state: string;
  level: string;
};
export type EmailLogItem = Omit<Schemas["EmailLogItem"], "status" | "level"> & {
  status: string;
  level: string;
};
export type TicketResendInfo = Omit<Schemas["TicketResendInfo"], "code"> & { code?: string };
export type RegistrationEmails = {
  registration_id: string;
  ticket: EmailSummary;
  certificate: EmailSummary;
  ticket_resend: TicketResendInfo;
  items: EmailLogItem[];
  generated_at: string;
};
export type TicketEmailResend = Schemas["TicketEmailResend"];
export type ManualPaymentInput = Schemas["ManualPaymentCreate"];
export type ManualPaymentResult = Omit<Schemas["ManualPaymentResult"], "method"> & {
  method: string;
};
export type WalkinInput = Schemas["WalkinCreate"];
export type WalkinResult = Omit<Schemas["WalkinResult"], "account" | "payment" | "registration"> & {
  account: string;
  payment?: ManualPaymentResult | null;
  registration?: { status?: string } | null;
};
export type ParticipantExport = Schemas["ParticipantExport"];
export type ParticipantExportRow = Schemas["ParticipantExportRow"];

export type AttendanceFilter = "" | "none" | "present";

/** Galat API dengan detik Retry-After (429), bila server mengirimkannya. */
export class PesertaApiError extends ApiError {
  readonly retryAfterSec: number | null;
  constructor(status: number, problem: Partial<Problem>, retryAfterSec: number | null) {
    super(status, problem);
    this.retryAfterSec = retryAfterSec;
  }
}

const API = "/api/v1";

function origin(): string {
  return typeof window === "undefined" ? "" : window.location.origin;
}

const org = (orgId: string) => `/orgs/${encodeURIComponent(orgId)}`;
const ev = (orgId: string, eventId: string) =>
  `${org(orgId)}/events/${encodeURIComponent(eventId)}`;
const reg = (orgId: string, registrationId: string) =>
  `${org(orgId)}/registrations/${encodeURIComponent(registrationId)}`;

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

function parseRetryAfter(res: Response): number | null {
  const raw = res.headers.get("Retry-After");
  if (!raw) return null;
  const n = Number(raw);
  if (Number.isFinite(n) && n >= 0) return Math.ceil(n);
  const at = Date.parse(raw);
  return Number.isFinite(at) ? Math.max(1, Math.ceil((at - Date.now()) / 1000)) : null;
}

async function problemFrom(res: Response): Promise<PesertaApiError> {
  let problem: Partial<Problem> = {};
  try {
    const text = await res.text();
    const data: unknown = text ? JSON.parse(text) : undefined;
    if (data && typeof data === "object") problem = data as Partial<Problem>;
  } catch {
    // badan bukan JSON
  }
  return new PesertaApiError(res.status, problem, parseRetryAfter(res));
}

async function send(
  path: string,
  init: { method?: string; body?: unknown; query?: Query; accept?: string },
): Promise<Response> {
  const headers = new Headers({ Accept: init.accept ?? "application/json" });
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
    throw new PesertaApiError(0, { code: "NETWORK", detail: t("err.offline") }, null);
  }
  if (!res.ok) throw await problemFrom(res);
  return res;
}

/** JSON masuk/keluar; galat RFC 9457 dilempar sebagai PesertaApiError. */
export async function pesertaRequest<T>(
  path: string,
  init: { method?: string; body?: unknown; query?: Query } = {},
): Promise<T> {
  return (await pesertaRequestWithStatus<T>(path, init)).data;
}

/** Seperti pesertaRequest, tetapi ikut mengembalikan status HTTP (mis. 200 vs 201 walk-in). */
export async function pesertaRequestWithStatus<T>(
  path: string,
  init: { method?: string; body?: unknown; query?: Query } = {},
): Promise<{ data: T; status: number }> {
  const res = await send(path, init);
  if (res.status === 204) return { data: undefined as T, status: 204 };
  const text = await res.text();
  return { data: (text ? JSON.parse(text) : undefined) as T, status: res.status };
}

function useAuthed(): boolean {
  return useAuth().status === "authenticated";
}

/** Kunci query jalur ini; daftar memakai awalan pk.participantsAll agar invalidasi lama ikut. */
export const ppk = {
  list: (o: string, e: string, status: string, attendance: string, q: string) =>
    [...pk.participantsAll(o, e), "2b", status, attendance, q] as const,
  print: (o: string, e: string, status: string, attended: string) =>
    ["panel", o, "event", e, "participants-print", status, attended] as const,
  emails: (o: string, r: string) => ["panel", o, "registration-emails", r] as const,
};

export function useParticipantList(
  orgId: string,
  eventId: string,
  filter: { status: RegStatus | ""; attendance: AttendanceFilter; q: string },
) {
  const authed = useAuthed();
  return useInfiniteQuery({
    queryKey: ppk.list(orgId, eventId, filter.status, filter.attendance, filter.q),
    queryFn: ({ pageParam }) =>
      pesertaRequest<{ items: ParticipantRow[]; pagination: Pagination }>(
        `${ev(orgId, eventId)}/participants`,
        {
          query: {
            status: filter.status || undefined,
            attendance: filter.attendance || undefined,
            q: filter.q || undefined,
            cursor: pageParam,
            limit: 50,
          },
        },
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.pagination?.next_cursor ?? undefined,
    enabled: authed && Boolean(orgId && eventId),
    placeholderData: keepPreviousData,
  });
}

/** Parameter ekspor dari filter layar: kehadiran present/none dipetakan ke attended true/false. */
export function exportQuery(status: RegStatus | "", attendance: AttendanceFilter): Query {
  return {
    status: status || undefined,
    attended: attendance === "present" ? "true" : attendance === "none" ? "false" : undefined,
  };
}

/** Nama berkas dari Content-Disposition (filename* RFC 5987 diutamakan). */
export function filenameFromDisposition(header: string | null): string | null {
  if (!header) return null;
  const star = /filename\*\s*=\s*(?:UTF-8|utf-8)''([^;]+)/.exec(header);
  if (star?.[1]) {
    try {
      return decodeURIComponent(star[1].trim().replace(/^"|"$/g, ""));
    } catch {
      // jatuh ke filename biasa
    }
  }
  const plain = /filename\s*=\s*"?([^";]+)"?/.exec(header);
  return plain?.[1]?.trim() || null;
}

function stamp(): string {
  const d = new Date();
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}${p(d.getMonth() + 1)}${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}`;
}

/**
 * Unduh ekspor peserta (CSV atau JSON) lewat fetch ber-Bearer lalu Blob; tautan biasa tidak
 * membawa token. Setiap unduhan diaudit backend (participants.exported).
 */
export async function downloadParticipantExport(
  orgId: string,
  eventId: string,
  slug: string,
  format: "csv" | "json",
  query: Query,
): Promise<void> {
  const res = await send(`${ev(orgId, eventId)}/participants/export`, {
    query: { ...query, format },
    accept: format === "csv" ? "text/csv, application/problem+json" : "application/json",
  });
  const blob = await res.blob();
  const filename =
    filenameFromDisposition(res.headers.get("Content-Disposition")) ??
    `peserta-${slug || "event"}-${stamp()}.${format}`;
  const href = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = href;
  link.download = filename;
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(href), 1000);
}

/** Sumber tampilan cetak daftar hadir (format=json). Diaudit tiap muat: jangan refetch diam-diam. */
export function usePrintExport(
  orgId: string,
  eventId: string,
  query: { status: string; attended?: string },
  enabled: boolean,
) {
  const authed = useAuthed();
  return useQuery({
    queryKey: ppk.print(orgId, eventId, query.status, query.attended ?? ""),
    queryFn: () =>
      pesertaRequest<ParticipantExport>(`${ev(orgId, eventId)}/participants/export`, {
        query: { status: query.status || undefined, attended: query.attended, format: "json" },
      }),
    enabled: enabled && authed && Boolean(orgId && eventId),
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    // Tiap buka pratinjau = aksi eksplisit: selalu muat daftar terbaru (walk-in/bayar manual baru).
    staleTime: 0,
    gcTime: 0,
    retry: false,
  });
}

export function useRegistrationEmails(orgId: string, registrationId: string) {
  const authed = useAuthed();
  return useQuery({
    queryKey: ppk.emails(orgId, registrationId),
    queryFn: () => pesertaRequest<RegistrationEmails>(`${reg(orgId, registrationId)}/emails`),
    enabled: authed && Boolean(orgId && registrationId),
    refetchOnWindowFocus: false,
    staleTime: 30_000,
  });
}

export function useResendTicketEmail(orgId: string, registrationId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () =>
      pesertaRequest<TicketEmailResend>(`${reg(orgId, registrationId)}/emails/ticket/resend`, {
        method: "POST",
      }),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: ppk.emails(orgId, registrationId) });
    },
  });
}

export function useManualPayment(orgId: string, eventId?: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { registrationId: string; body: ManualPaymentInput }) =>
      pesertaRequest<ManualPaymentResult>(`${reg(orgId, input.registrationId)}/manual-payment`, {
        method: "POST",
        body: input.body,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["panel", orgId, "p360"] });
      if (eventId) {
        void qc.invalidateQueries({ queryKey: pk.participantsAll(orgId, eventId) });
        void qc.invalidateQueries({ queryKey: pk.summary(orgId, eventId) });
      } else {
        void qc.invalidateQueries({ queryKey: ["panel", orgId, "event"] });
      }
    },
  });
}

export function useWalkin(orgId: string, eventId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: WalkinInput) => {
      const res = await pesertaRequestWithStatus<WalkinResult>(`${ev(orgId, eventId)}/walkins`, {
        method: "POST",
        body,
      });
      // 200 = pendaftaran online menunggu bayar dikonfirmasi lewat pembayaran manual; 201 = baru.
      return { result: res.data, confirmedPending: res.status === 200 };
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pk.participantsAll(orgId, eventId) });
      void qc.invalidateQueries({ queryKey: pk.summary(orgId, eventId) });
      void qc.invalidateQueries({ queryKey: pk.event(orgId, eventId) });
    },
  });
}
