import createClient from "openapi-fetch";
import { detailFirstCodes, problemCodeCopy } from "@/api/errors";
import type { paths } from "@/api/schema";
import type { Problem } from "@/api/types";
import { authStore, refresh } from "@/auth/store";
import { type CopyKey, t } from "@/copy/id";

/** Endpoint auth yang tidak boleh memicu refresh otomatis saat 401. */
const NO_REFRESH =
  /^\/api\/v1\/auth\/(login|register|refresh|logout|verify-email|resend-verification|forgot-password|reset-password)$/;

/**
 * fetch dengan Bearer dari memori. Bila 401, refresh single-flight lalu ulangi sekali.
 * `fetch` global dibaca saat dipanggil (bukan saat impor) agar MSW di tes bisa mencegat.
 */
export async function authFetch(request: Request): Promise<Response> {
  const retry = request.clone();
  const token = authStore.getToken();
  if (token && !request.headers.has("Authorization")) {
    request.headers.set("Authorization", `Bearer ${token}`);
  }
  const res = await fetch(request);
  const path = new URL(request.url).pathname;
  if (res.status !== 401 || NO_REFRESH.test(path)) return res;
  const fresh = await refresh();
  if (!fresh) return res;
  retry.headers.set("Authorization", `Bearer ${fresh}`);
  return fetch(retry);
}

export const api = createClient<paths>({
  baseUrl: typeof window === "undefined" ? "" : window.location.origin,
  fetch: authFetch,
  credentials: "include",
});

/** Galat API berbentuk RFC 9457. */
export class ApiError extends Error {
  readonly status: number;
  readonly problem: Partial<Problem>;
  constructor(status: number, problem: Partial<Problem>) {
    super(problem.detail || problem.title || `HTTP ${status}`);
    this.name = "ApiError";
    this.status = status;
    this.problem = problem;
  }
  get code(): string | undefined {
    return this.problem.code;
  }
}

/**
 * Bungkus hasil openapi-fetch: kembalikan data atau lempar ApiError (untuk TanStack Query).
 */
export async function unwrap<T>(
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
  const problem = (error && typeof error === "object" ? error : {}) as Partial<Problem>;
  throw new ApiError(response.status, problem);
}

const statusCopy: Record<number, CopyKey> = {
  0: "err.offline",
  401: "err.401",
  403: "err.403",
  404: "err.404.body",
  409: "err.409",
  422: "err.422",
  500: "err.500",
  502: "err.503",
  503: "err.503",
  504: "err.timeout",
};

/**
 * Pesan galat untuk pengguna: penyebab + tindakan, tanpa jargon (MICROCOPY §19).
 * Urutan: kode backend yang dikenal (api/errors.ts), detail server, lalu pesan per status.
 */
export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    const code = error.code;
    const detail = error.problem.detail;
    // Peran panitia tidak cukup (BL-60): selalu salinan baku agar pesannya seragam di semua aksi.
    if (code === "FORBIDDEN_ROLE") return t("err.forbiddenRole");
    if (code && detailFirstCodes.has(code) && detail) return detail;
    const mapped = code ? problemCodeCopy[code] : undefined;
    if (mapped) return t(mapped);
    if (error.status === 429) {
      const retry = Number(error.problem.retry_after_minutes ?? 1);
      return t("err.429", { n: Number.isFinite(retry) ? retry : 1 });
    }
    if (error.status >= 500 || error.status === 0) return t(statusCopy[error.status] ?? "err.500");
    if (detail) return detail;
    return t(statusCopy[error.status] ?? "err.500");
  }
  return t("err.500");
}

/**
 * Permintaan JSON ber-Bearer untuk endpoint yang bentuk responsnya diketik manual
 * (mis. admin/ops yang belum lengkap di schema.d.ts). Melempar ApiError seperti unwrap.
 */
export async function requestJson<T>(
  path: string,
  init: { method?: string; body?: unknown; query?: Record<string, string | undefined> } = {},
): Promise<T> {
  const base = typeof window === "undefined" ? "http://localhost" : window.location.origin;
  const url = new URL(path, base);
  for (const [key, value] of Object.entries(init.query ?? {})) {
    if (value !== undefined && value !== "") url.searchParams.set(key, value);
  }
  const headers: Record<string, string> = { Accept: "application/json" };
  if (init.body !== undefined) headers["Content-Type"] = "application/json";
  let res: Response;
  try {
    res = await authFetch(
      new Request(url.toString(), {
        method: init.method ?? "GET",
        headers,
        credentials: "include",
        body: init.body === undefined ? undefined : JSON.stringify(init.body),
      }),
    );
  } catch {
    throw new ApiError(0, { code: "NETWORK", detail: t("err.offline") });
  }
  if (res.status === 204) return undefined as T;
  let payload: unknown = null;
  try {
    payload = await res.json();
  } catch {
    payload = null;
  }
  if (!res.ok) {
    const problem = (payload && typeof payload === "object" ? payload : {}) as Partial<Problem>;
    throw new ApiError(res.status, problem);
  }
  return payload as T;
}

/** Kode referensi untuk galat server (err.ref), bila ada. */
export function errorRef(error: unknown): string | undefined {
  if (error instanceof ApiError && error.status >= 500 && error.problem.request_id) {
    return t("err.ref", { request_id: error.problem.request_id });
  }
  return undefined;
}

/** Idempotency-Key untuk POST pembayaran (klik ganda mengembalikan attempt yang sama). */
export function idempotencyKey(): string {
  return typeof crypto !== "undefined" && "randomUUID" in crypto
    ? crypto.randomUUID()
    : `${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

/** Unduhan biner (PDF/JSON) lewat fetch + Bearer, lalu simpan sebagai berkas (PLAN §7). */
export async function downloadWithAuth(path: string, filename: string): Promise<void> {
  const url = `${typeof window === "undefined" ? "" : window.location.origin}${path}`;
  const res = await authFetch(new Request(url, { credentials: "include" }));
  if (!res.ok) {
    let problem: Partial<Problem> = {};
    try {
      problem = (await res.json()) as Partial<Problem>;
    } catch {
      // badan bukan JSON
    }
    throw new ApiError(res.status, problem);
  }
  const blob = await res.blob();
  const href = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = href;
  link.download = filename;
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(href), 1000);
}
