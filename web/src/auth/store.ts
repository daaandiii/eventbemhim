import { useSyncExternalStore } from "react";
import type { Me, TokenResponse } from "@/api/types";

/**
 * Sesi SPA: access token hanya di memori (tidak pernah localStorage/sessionStorage).
 * Refresh token ada di cookie HttpOnly __Host-ebh_rt yang dirotasi server, jadi refresh
 * dibuat single-flight: satu promise per tab, satu kunci navigator.locks antartab, dan
 * hasilnya dibagikan lewat BroadcastChannel agar tab lain tidak merotasi ulang (deteksi reuse).
 */

export type AuthStatus = "unknown" | "authenticated" | "anonymous";

export type AuthState = {
  status: AuthStatus;
  token: string | null;
  user: Me | null;
  /** epoch ms saat access token kedaluwarsa */
  expiresAt: number;
};

type Message = { type: "token"; token: string; user: Me; expiresAt: number } | { type: "logout" };

const CHANNEL_NAME = "ebh-auth";
const LOCK_NAME = "ebh-auth-refresh";
/** Refresh proaktif 60 dtk sebelum access token (15 mnt) habis. */
const REFRESH_LEEWAY_MS = 60_000;

let state: AuthState = { status: "unknown", token: null, user: null, expiresAt: 0 };
const listeners = new Set<() => void>();
let inflight: Promise<string | null> | null = null;
let lastRemoteTokenAt = 0;
let timer: ReturnType<typeof setTimeout> | undefined;

const channel: BroadcastChannel | null =
  typeof BroadcastChannel === "undefined" ? null : new BroadcastChannel(CHANNEL_NAME);
// Di Node (tes) kanal tidak boleh menahan proses tetap hidup.
(channel as unknown as { unref?: () => void } | null)?.unref?.();

function emit(): void {
  for (const listener of listeners) listener();
}

function setState(next: Partial<AuthState>): void {
  state = { ...state, ...next };
  emit();
}

function origin(): string {
  return typeof window === "undefined" ? "" : window.location.origin;
}

function schedule(expiresAt: number): void {
  if (timer) clearTimeout(timer);
  const delay = expiresAt - Date.now() - REFRESH_LEEWAY_MS;
  if (delay <= 0) return;
  timer = setTimeout(() => {
    void refresh();
  }, delay);
}

function applyToken(token: string, user: Me, expiresAt: number): void {
  setState({ status: "authenticated", token, user, expiresAt });
  schedule(expiresAt);
}

function clear(): void {
  if (timer) clearTimeout(timer);
  setState({ status: "anonymous", token: null, user: null, expiresAt: 0 });
}

channel?.addEventListener("message", (event: MessageEvent<Message>) => {
  const msg = event.data;
  if (msg.type === "token") {
    lastRemoteTokenAt = Date.now();
    applyToken(msg.token, msg.user, msg.expiresAt);
  } else if (msg.type === "logout") {
    clear();
  }
});

/** Dipanggil setelah login/verifikasi berhasil, atau oleh refresh(). */
export function setSession(body: TokenResponse, broadcast = true): void {
  const expiresAt = Date.now() + (body.expires_in ?? 900) * 1000;
  applyToken(body.access_token, body.user, expiresAt);
  if (broadcast) {
    channel?.postMessage({
      type: "token",
      token: body.access_token,
      user: body.user,
      expiresAt,
    } satisfies Message);
  }
}

export function setUser(user: Me): void {
  setState({ user });
}

async function refreshOnce(startedAt: number): Promise<string | null> {
  // Tab lain sudah merotasi selama kita menunggu kunci: pakai token kiriman mereka.
  if (lastRemoteTokenAt >= startedAt && state.token && state.expiresAt > Date.now()) {
    return state.token;
  }
  try {
    const res = await fetch(`${origin()}/api/v1/auth/refresh`, {
      method: "POST",
      credentials: "include",
      headers: { Accept: "application/json" },
    });
    if (!res.ok) {
      clear();
      return null;
    }
    const body = (await res.json()) as TokenResponse;
    setSession(body);
    return body.access_token;
  } catch {
    // Galat jaringan: jangan keluarkan pengguna yang sudah masuk; sesi baru dianggap tamu.
    if (state.status === "unknown") clear();
    return null;
  }
}

/** Single-flight: semua pemanggil di tab ini berbagi satu promise. */
export function refresh(): Promise<string | null> {
  if (inflight) return inflight;
  const startedAt = Date.now();
  const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
  const run = () => refreshOnce(startedAt);
  inflight = (locks?.request ? locks.request(LOCK_NAME, run) : run()).finally(() => {
    inflight = null;
  });
  return inflight;
}

/** Pulihkan sesi saat aplikasi dibuka (cookie refresh mungkin masih ada). */
export function bootstrapAuth(): Promise<string | null> {
  if (state.status !== "unknown") return Promise.resolve(state.token);
  return refresh();
}

export async function logout(): Promise<void> {
  const token = state.token;
  clear();
  channel?.postMessage({ type: "logout" } satisfies Message);
  try {
    await fetch(`${origin()}/api/v1/auth/logout`, {
      method: "POST",
      credentials: "include",
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
  } catch {
    // Sesi lokal sudah dihapus; cookie akan kedaluwarsa sendiri bila server tidak terjangkau.
  }
}

export const authStore = {
  getState: (): AuthState => state,
  getToken: (): string | null => state.token,
  subscribe(listener: () => void): () => void {
    listeners.add(listener);
    return () => listeners.delete(listener);
  },
  /** Khusus tes: kembalikan ke keadaan awal. */
  reset(next?: Partial<AuthState>): void {
    if (timer) clearTimeout(timer);
    inflight = null;
    lastRemoteTokenAt = 0;
    state = { status: "unknown", token: null, user: null, expiresAt: 0, ...next };
    emit();
  },
};

export function useAuth(): AuthState {
  return useSyncExternalStore(authStore.subscribe, authStore.getState, authStore.getState);
}
