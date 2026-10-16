import { type QueryClient, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { requestJson } from "@/api/client";
import { useAuth } from "@/auth/store";

/**
 * Klien SSE sebagai akselerator (PLAN §4g): polling tetap jalur utama, sinyal SSE hanya
 * mempercepat invalidasi query. Alur: POST tiket sekali pakai (60 dtk) lalu EventSource
 * `/api/v1/stream?ticket=...`. Tiket tidak bisa dipakai ulang, jadi reconnect bawaan
 * EventSource dimatikan (close) dan diganti tiket baru dengan backoff eksponensial.
 */

/** Payload sinyal dari backend/internal/stream (event: invalidate). */
export type LiveSignal = { type: string; id: string; v: number };

type TicketResponse = { ticket: string; expires_at: string; url?: string };

export type LiveOptions = {
  /** Endpoint tiket, default peserta. Panel memakai /api/v1/orgs/{orgId}/stream/ticket. */
  ticketPath?: string;
  onSignal: (signal: LiveSignal) => void;
  onStatus?: (live: boolean) => void;
  /** Batas percobaan sambung ulang beruntun sebelum menyerah (polling tetap jalan). */
  maxAttempts?: number;
};

const STREAM_PATH = "/api/v1/stream";

/** URL stream dari respons tiket; hanya path relatif same-origin yang dipercaya. */
export function streamUrl(ticket: TicketResponse): string {
  if (ticket.url?.startsWith(`${STREAM_PATH}?`)) return ticket.url;
  return `${STREAM_PATH}?ticket=${encodeURIComponent(ticket.ticket)}`;
}

/** Sambungkan stream; kembalikan fungsi pemutus. Aman dipanggil di lingkungan tanpa EventSource. */
export function connectLive(options: LiveOptions): () => void {
  const { ticketPath = "/api/v1/stream/ticket", onSignal, onStatus, maxAttempts = 6 } = options;
  let closed = false;
  let source: EventSource | null = null;
  let attempts = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  const retry = () => {
    if (closed) return;
    attempts += 1;
    if (attempts > maxAttempts) return;
    const delay = Math.min(30_000, 1_000 * 2 ** attempts);
    timer = setTimeout(() => {
      void open();
    }, delay);
  };

  const open = async () => {
    if (closed || typeof EventSource === "undefined") return;
    try {
      const ticket = await requestJson<TicketResponse>(ticketPath, { method: "POST" });
      if (closed) return;
      const es = new EventSource(streamUrl(ticket));
      source = es;
      es.addEventListener("open", () => {
        attempts = 0;
        onStatus?.(true);
      });
      es.addEventListener("invalidate", (event) => {
        try {
          const data = JSON.parse((event as MessageEvent<string>).data) as LiveSignal;
          if (data && typeof data.type === "string") onSignal(data);
        } catch {
          // payload rusak diabaikan; polling tetap menyusul
        }
      });
      es.addEventListener("error", () => {
        es.close();
        if (source === es) source = null;
        onStatus?.(false);
        retry();
      });
    } catch {
      onStatus?.(false);
      retry();
    }
  };

  void open();
  return () => {
    closed = true;
    if (timer) clearTimeout(timer);
    source?.close();
    source = null;
  };
}

/** Kunci query peserta yang perlu disegarkan untuk satu sinyal. */
export function participantKeysFor(signal: LiveSignal): (readonly string[])[] {
  const type = signal.type;
  if (type.startsWith("certificate."))
    return [
      ["me", "certificates"],
      ["me", "registrations"],
    ];
  if (type.startsWith("ticket.") || type.startsWith("pass.")) {
    return [
      ["me", "tickets"],
      ["me", "registrations"],
    ];
  }
  if (type.startsWith("attendance."))
    return [
      ["me", "registrations"],
      ["me", "activity"],
    ];
  return [["me"]];
}

function invalidate(client: QueryClient, keys: (readonly string[])[]): void {
  for (const queryKey of keys) void client.invalidateQueries({ queryKey });
}

/**
 * Pasang stream untuk pengguna yang sudah masuk dan invalidasi query terkait.
 * Mengembalikan status koneksi langsung (true = tersambung).
 */
export function useLiveInvalidation(
  options: { ticketPath?: string; keysFor?: (signal: LiveSignal) => (readonly string[])[] } = {},
): boolean {
  const client = useQueryClient();
  const { status } = useAuth();
  const [live, setLive] = useState(false);
  const { ticketPath, keysFor = participantKeysFor } = options;
  // Disimpan di ref agar fungsi inline dari pemanggil tidak memicu sambung ulang tiap render.
  const keysRef = useRef(keysFor);
  keysRef.current = keysFor;
  useEffect(() => {
    if (status !== "authenticated") return;
    const stop = connectLive({
      ticketPath,
      onSignal: (signal) => invalidate(client, keysRef.current(signal)),
      onStatus: setLive,
    });
    return () => {
      stop();
      setLive(false);
    };
  }, [client, status, ticketPath]);
  return live;
}
