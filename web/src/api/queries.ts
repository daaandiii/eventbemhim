import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useRef } from "react";
import { api, unwrap } from "@/api/client";
import type { Registration } from "@/api/types";
import { useAuth } from "@/auth/store";
import { pollInterval } from "@/features/journey/journey";

/** Kunci query terpusat agar invalidasi konsisten. */
export const qk = {
  events: (q: string, org: string) => ["events", q, org] as const,
  event: (slug: string, authed: boolean) => ["event", slug, authed] as const,
  verify: (code: string) => ["verify", code] as const,
  channels: (amount: number) => ["channels", amount] as const,
  me: ["me"] as const,
  registrations: ["me", "registrations"] as const,
  registration: (id: string) => ["me", "registrations", id] as const,
  tickets: ["me", "tickets"] as const,
  certificates: ["me", "certificates"] as const,
  activity: ["me", "activity"] as const,
  ticketQr: (id: string) => ["ticket-qr", id] as const,
};

export function useEvents(q = "", org = "") {
  return useQuery({
    queryKey: qk.events(q, org),
    queryFn: () =>
      unwrap(
        api.GET("/api/v1/events", {
          params: { query: { q: q || undefined, org: org || undefined, limit: 50 } },
        }),
      ),
    placeholderData: keepPreviousData,
  });
}

export function useEvent(slug: string) {
  const { status } = useAuth();
  const authed = status === "authenticated";
  return useQuery({
    queryKey: qk.event(slug, authed),
    queryFn: () => unwrap(api.GET("/api/v1/events/{slug}", { params: { path: { slug } } })),
    enabled: status !== "unknown",
    retry: (count, error) => (error as { status?: number }).status !== 404 && count < 1,
  });
}

export function useVerify(code: string) {
  return useQuery({
    queryKey: qk.verify(code),
    queryFn: () => unwrap(api.GET("/api/v1/verify/{code}", { params: { path: { code } } })),
    retry: false,
  });
}

export function useChannels(amount: number, enabled = true) {
  return useQuery({
    queryKey: qk.channels(amount),
    queryFn: () => unwrap(api.GET("/api/v1/payments/channels", { params: { query: { amount } } })),
    enabled,
    staleTime: 5 * 60_000,
  });
}

export function useMe() {
  const { status } = useAuth();
  return useQuery({
    queryKey: qk.me,
    queryFn: () => unwrap(api.GET("/api/v1/me")),
    enabled: status === "authenticated",
  });
}

export function useRegistrations() {
  const { status } = useAuth();
  return useQuery({
    queryKey: qk.registrations,
    queryFn: () =>
      unwrap(api.GET("/api/v1/me/registrations", { params: { query: { limit: 50 } } })),
    enabled: status === "authenticated",
    staleTime: 0,
    refetchOnWindowFocus: "always",
  });
}

/**
 * Detail pendaftaran dengan polling sebagai jalur utama (PLAN §4g): 5 dtk saat menunggu bayar,
 * 2 dtk saat tiket diproses, turun ke 15 dtk setelah ±3 menit.
 */
export function useRegistration(id: string) {
  const { status } = useAuth();
  const since = useRef(Date.now());
  const lastCode = useRef<string | undefined>(undefined);
  return useQuery({
    queryKey: qk.registration(id),
    queryFn: () =>
      unwrap(
        api.GET("/api/v1/me/registrations/{registrationId}", {
          params: { path: { registrationId: id } },
        }),
      ),
    enabled: status === "authenticated",
    staleTime: 0,
    refetchOnWindowFocus: "always",
    refetchInterval: (query) => {
      const data = query.state.data as Registration | undefined;
      const code = data?.journey.code;
      if (code !== lastCode.current) {
        lastCode.current = code;
        since.current = Date.now();
      }
      return pollInterval(code, Date.now() - since.current);
    },
  });
}

export function useTickets() {
  const { status } = useAuth();
  return useQuery({
    queryKey: qk.tickets,
    queryFn: () => unwrap(api.GET("/api/v1/me/tickets", { params: { query: { limit: 50 } } })),
    enabled: status === "authenticated",
  });
}

export function useTicketQr(ticketId: string | undefined, enabled: boolean) {
  return useQuery({
    queryKey: qk.ticketQr(ticketId ?? ""),
    queryFn: () =>
      unwrap(
        api.GET("/api/v1/tickets/{ticketId}/qr", {
          params: { path: { ticketId: ticketId ?? "" } },
        }),
      ),
    enabled: Boolean(ticketId) && enabled,
    // Isi QR tidak disimpan permanen di klien: buang dari cache segera setelah tidak dipakai.
    gcTime: 0,
    staleTime: 60_000,
  });
}

export function useCertificates() {
  const { status } = useAuth();
  return useQuery({
    queryKey: qk.certificates,
    queryFn: () => unwrap(api.GET("/api/v1/me/certificates", { params: { query: { limit: 50 } } })),
    enabled: status === "authenticated",
  });
}

export function useActivity() {
  const { status } = useAuth();
  return useQuery({
    queryKey: qk.activity,
    queryFn: () => unwrap(api.GET("/api/v1/me/activity", { params: { query: { limit: 50 } } })),
    enabled: status === "authenticated",
  });
}
