import { useQuery } from "@tanstack/react-query";
import { useCallback, useEffect, useImperativeHandle, useRef, useState } from "react";
import { ApiError, api, errorMessage, unwrap } from "@/api/client";
import type { components } from "@/api/schema";
import { t } from "@/copy/id";

/**
 * Pelindung rute pengirim email (BL-40): konfigurasi publik GET /auth/config, widget Cloudflare
 * Turnstile yang dimuat dinamis hanya di halaman yang membutuhkannya, dan pembacaan Retry-After
 * untuk 429 RATE_LIMITED.
 */

export type AuthConfig = components["schemas"]["AuthConfig"];

/** Gagal memuat konfigurasi: anggap Turnstile mati dan Google tetap tampil (server tetap menjaga). */
const FALLBACK_CONFIG: AuthConfig = { turnstile_site_key: null, google_enabled: true };

export function useAuthConfig(): { config: AuthConfig; ready: boolean } {
  const query = useQuery({
    queryKey: ["auth", "config"],
    queryFn: () => unwrap(api.GET("/api/v1/auth/config")),
    staleTime: 10 * 60_000,
    retry: false,
  });
  return {
    config: query.data ?? FALLBACK_CONFIG,
    ready: query.isSuccess || query.isError,
  };
}

// ---------------------------------------------------------------------------
// Skrip Turnstile
// ---------------------------------------------------------------------------

export const TURNSTILE_SRC =
  "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";

type TurnstileRenderOptions = {
  sitekey: string;
  callback?: (token: string) => void;
  "expired-callback"?: () => void;
  "error-callback"?: () => void;
  "timeout-callback"?: () => void;
  language?: string;
  theme?: "light" | "dark" | "auto";
  size?: "normal" | "flexible" | "compact";
};

export type TurnstileApi = {
  render: (container: HTMLElement, options: TurnstileRenderOptions) => string | undefined;
  reset: (widgetId?: string) => void;
  remove: (widgetId?: string) => void;
};

declare global {
  interface Window {
    turnstile?: TurnstileApi;
  }
}

let loading: Promise<TurnstileApi> | null = null;

/**
 * Muat api.js sekali per halaman. Nonce CSP gateway tidak pernah diekspos ke JS, jadi skrip ini
 * hanya bisa jalan bila https://challenges.cloudflare.com ada di script-src dan frame-src
 * (lihat docs/decisions/web-2b-akun.md, Ops followups).
 */
export function loadTurnstile(): Promise<TurnstileApi> {
  if (window.turnstile) return Promise.resolve(window.turnstile);
  if (loading) return loading;
  loading = new Promise<TurnstileApi>((resolve, reject) => {
    const script = document.createElement("script");
    script.src = TURNSTILE_SRC;
    script.async = true;
    script.onload = () => {
      if (window.turnstile) resolve(window.turnstile);
      else {
        loading = null;
        reject(new Error("turnstile tidak tersedia"));
      }
    };
    script.onerror = () => {
      loading = null;
      script.remove();
      reject(new Error("turnstile gagal dimuat"));
    };
    document.head.appendChild(script);
  });
  return loading;
}

/** Lebar minimum widget ukuran flexible menurut Cloudflare. */
const FLEXIBLE_MIN_WIDTH = 300;

/** Ukuran widget dari lebar wadah. Lebar 0 (belum tata letak, mis. jsdom) tetap flexible. */
export function compactSize(width: number): "flexible" | "compact" {
  return width > 0 && width < FLEXIBLE_MIN_WIDTH ? "compact" : "flexible";
}

export type TurnstileHandle = { reset: () => void };

/**
 * Widget Turnstile. Tanpa siteKey tidak merender apa pun. onToken(null) dipanggil saat token
 * kedaluwarsa, galat, atau reset (token sekali pakai: reset setelah setiap respons server).
 */
export function TurnstileWidget({
  siteKey,
  onToken,
  error,
  ref,
}: {
  siteKey: string | null;
  onToken: (token: string | null) => void;
  error?: string;
  ref?: React.Ref<TurnstileHandle>;
}) {
  const box = useRef<HTMLDivElement>(null);
  const widgetId = useRef<string | undefined>(undefined);
  const onTokenRef = useRef(onToken);
  const [state, setState] = useState<"loading" | "ready" | "failed">("loading");
  const [size, setSize] = useState<"flexible" | "compact">("flexible");

  useEffect(() => {
    onTokenRef.current = onToken;
  }, [onToken]);

  useEffect(() => {
    if (!siteKey) return;
    let cancelled = false;
    setState("loading");
    loadTurnstile()
      .then((ts) => {
        if (cancelled || !box.current) return;
        // flexible minimal 300px; kartu auth di layar 320px hanya ~240px, jadi pakai compact.
        const chosen = compactSize(box.current.clientWidth);
        setSize(chosen);
        widgetId.current = ts.render(box.current, {
          sitekey: siteKey,
          language: "id",
          theme: "light",
          size: chosen,
          callback: (token) => onTokenRef.current(token),
          "expired-callback": () => onTokenRef.current(null),
          "timeout-callback": () => onTokenRef.current(null),
          "error-callback": () => onTokenRef.current(null),
        });
        setState("ready");
      })
      .catch(() => {
        if (!cancelled) setState("failed");
      });
    return () => {
      cancelled = true;
      if (widgetId.current !== undefined) window.turnstile?.remove(widgetId.current);
      widgetId.current = undefined;
    };
  }, [siteKey]);

  useImperativeHandle(
    ref,
    () => ({
      reset: () => {
        onTokenRef.current(null);
        if (widgetId.current !== undefined) window.turnstile?.reset(widgetId.current);
      },
    }),
    [],
  );

  if (!siteKey) return null;
  const errorId = error ? "turnstile-error" : undefined;
  return (
    <fieldset aria-describedby={errorId} className="flex min-w-0 flex-col gap-1.5">
      <legend className="sr-only">{t("auth.turnstile.label")}</legend>
      {state === "loading" ? (
        <p role="status" className="text-sm text-muted-foreground">
          {t("auth.turnstile.loading")}
        </p>
      ) : null}
      {state === "failed" ? (
        <p role="alert" className="text-sm text-destructive">
          {t("auth.turnstile.loadFailed")}
        </p>
      ) : null}
      <div
        ref={box}
        data-testid="turnstile"
        data-size={size}
        className={size === "compact" ? "min-h-[140px] w-full" : "min-h-[65px] w-full"}
      />
      {error ? (
        <p id={errorId} role="alert" className="text-sm text-destructive">
          {error}
        </p>
      ) : null}
    </fieldset>
  );
}

/** Token Turnstile + handle reset untuk satu formulir. */
export function useTurnstileToken() {
  const ref = useRef<TurnstileHandle>(null);
  const [token, setToken] = useState<string | null>(null);
  const reset = useCallback(() => ref.current?.reset(), []);
  return { ref, token, setToken, reset };
}

// ---------------------------------------------------------------------------
// 429 RATE_LIMITED + Retry-After
// ---------------------------------------------------------------------------

/** Retry-After maksimal yang dihormati (batas per jam di server). */
const MAX_RETRY_SECONDS = 3600;

/** Detik dari header Retry-After (angka detik atau tanggal HTTP); null bila tidak ada. */
export function parseRetryAfter(value: string | null, now = Date.now()): number | null {
  if (!value) return null;
  const trimmed = value.trim();
  let seconds: number;
  if (/^\d+$/.test(trimmed)) seconds = Number(trimmed);
  else {
    const at = Date.parse(trimmed);
    if (Number.isNaN(at)) return null;
    seconds = Math.ceil((at - now) / 1000);
  }
  if (!Number.isFinite(seconds) || seconds <= 0) return null;
  return Math.min(seconds, MAX_RETRY_SECONDS);
}

/**
 * Seperti unwrap(), tetapi menyimpan Retry-After (detik) di problem.retry_after_seconds agar
 * halaman bisa menampilkan sisa menit dan mengunci tombol.
 */
export async function unwrapWithRetry<T>(
  promise: Promise<{ data?: T; error?: unknown; response: Response }>,
): Promise<T> {
  let result: { data?: T; error?: unknown; response: Response };
  try {
    result = await promise;
  } catch {
    throw new ApiError(0, { code: "NETWORK", detail: t("err.offline") });
  }
  const { data, error, response } = result;
  if (response.ok) return data as T;
  const problem = (error && typeof error === "object" ? error : {}) as Record<string, unknown>;
  const retry = parseRetryAfter(response.headers.get("Retry-After"));
  throw new ApiError(response.status, {
    ...problem,
    ...(retry ? { retry_after_seconds: retry } : {}),
  });
}

export function retryAfterSeconds(error: unknown): number | null {
  if (!(error instanceof ApiError) || error.status !== 429) return null;
  const value = Number(error.problem.retry_after_seconds);
  return Number.isFinite(value) && value > 0 ? value : null;
}

const minutesOf = (seconds: number) => Math.max(1, Math.ceil(seconds / 60));

/** Pesan galat rute auth: RATE_LIMITED memakai sisa menit dari Retry-After. */
export function authErrorMessage(error: unknown): string {
  if (error instanceof ApiError && error.status === 429 && error.code === "RATE_LIMITED") {
    return t("auth.rateLimited", { n: minutesOf(retryAfterSeconds(error) ?? 60) });
  }
  if (error instanceof ApiError && error.code === "TURNSTILE_FAILED") {
    return error.problem.detail || t("auth.turnstile.failed");
  }
  return errorMessage(error);
}

export function isTurnstileFailure(error: unknown): boolean {
  return error instanceof ApiError && error.code === "TURNSTILE_FAILED";
}

/**
 * Kunci tombol sampai Retry-After habis. secondsLeft 0 = tidak terkunci; label tombol memakai
 * sisa menit (dibulatkan ke atas).
 */
export function useRetryLock() {
  const [until, setUntil] = useState(0);
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (until <= Date.now()) return;
    const handle = window.setInterval(() => {
      const current = Date.now();
      setNow(current);
      if (current >= until) window.clearInterval(handle);
    }, 1000);
    return () => window.clearInterval(handle);
  }, [until]);
  const secondsLeft = Math.max(0, Math.ceil((until - now) / 1000));
  const lockFrom = useCallback((error: unknown) => {
    const seconds = retryAfterSeconds(error);
    if (!seconds) return;
    const current = Date.now();
    setNow(current);
    setUntil(current + seconds * 1000);
  }, []);
  return {
    locked: secondsLeft > 0,
    secondsLeft,
    minutesLeft: minutesOf(secondsLeft),
    lockFrom,
  };
}
