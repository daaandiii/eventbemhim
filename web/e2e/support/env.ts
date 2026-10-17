import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

/** Akar repo (web/e2e/support -> repo). */
export const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "../../..");

/** Origin UI yang diuji; default gateway compose lokal. */
export const BASE_URL = process.env.E2E_BASE_URL ?? "http://127.0.0.1:3017";
/** Origin API untuk fixture dan callback tripaysim; default sama dengan UI. */
export const API_URL = process.env.E2E_API_URL ?? BASE_URL;

let dotenvCache: Record<string, string> | undefined;

/**
 * Membaca .env di akar repo secara internal. Nilai tidak pernah dicetak atau dilampirkan ke laporan.
 * Env proses menang bila diisi.
 */
function dotenv(): Record<string, string> {
  if (dotenvCache) return dotenvCache;
  const out: Record<string, string> = {};
  try {
    const text = readFileSync(resolve(REPO_ROOT, ".env"), "utf8");
    for (const raw of text.split(/\r?\n/)) {
      const line = raw.trim();
      if (!line || line.startsWith("#")) continue;
      const m = /^(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)=(.*)$/.exec(line);
      if (!m) continue;
      let value = m[2].trim();
      const quoted =
        (value.startsWith('"') && value.endsWith('"')) ||
        (value.startsWith("'") && value.endsWith("'"));
      if (quoted && value.length >= 2) value = value.slice(1, -1);
      out[m[1]] = value;
    }
  } catch {
    // .env opsional bila semua nilai sudah ada di env proses.
  }
  dotenvCache = out;
  return out;
}

export function envValue(key: string): string {
  return process.env[key] ?? dotenv()[key] ?? "";
}

/** Sandi akun demo (DEMO_PASSWORD). Tidak pernah dicetak. */
export function demoPassword(): string {
  const value = envValue("DEMO_PASSWORD");
  if (!value) throw new Error("DEMO_PASSWORD kosong: isi .env atau env proses.");
  return value;
}

/** Akun demo hasil seed (backend/cmd/seed/main.go). */
export const accounts = {
  peserta: process.env.E2E_PESERTA_EMAIL ?? "peserta@example.com",
  pesertaName: process.env.E2E_PESERTA_NAME ?? "Peserta Demo",
  panitia: process.env.E2E_PANITIA_EMAIL ?? "panitia.bem@example.com",
  orgSlug: process.env.E2E_ORG_SLUG ?? "bem-unipi",
  admin(): string {
    return (envValue("ADMIN_EMAILS").split(",")[0] ?? "").trim();
  },
};

/** Event A hasil seed (berbayar, sedang berlangsung). Hanya dibaca, tidak dimutasi. */
export const SEED_EVENT_SLUG = process.env.E2E_SEED_EVENT_SLUG ?? "seminar-nasional-bem";

/** Masker untuk pesan galat: tampilkan awalan pendek dan panjang saja. */
export function mask(value: string | undefined | null): string {
  if (!value) return "-";
  return `${value.slice(0, 4)}...(${value.length})`;
}
