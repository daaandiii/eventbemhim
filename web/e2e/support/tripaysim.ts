import { execFile } from "node:child_process";
import { resolve } from "node:path";
import { API_URL, envValue, REPO_ROOT } from "./env";

function scrub(text: string): string {
  return text
    .replace(/EBH-[A-Za-z0-9-]+/g, "EBH-***")
    .replace(/(DEV-|T)[A-Z0-9]{6,}/g, "$1***")
    .slice(-600);
}

function run(cmd: string, args: string[], cwd: string, env: NodeJS.ProcessEnv) {
  return new Promise<string>((ok, fail) => {
    execFile(
      cmd,
      args,
      { cwd, env, timeout: 240_000, maxBuffer: 4 * 1024 * 1024 },
      (err, stdout, stderr) => {
        const out = `${stdout}\n${stderr}`.trim();
        if (err) fail(new Error(`tripaysim gagal: ${scrub(out || err.message)}`));
        else ok(out);
      },
    );
  });
}

/**
 * Kirim callback Tripay PAID bertanda tangan untuk transaksi sandbox nyata (PLAN §4a, §10.5).
 * Default: `cd backend && go run ./cmd/tripaysim -reference REF -fetch -scenario paid`.
 * E2E_TRIPAYSIM=docker memakai `docker compose --profile tools run --rm -T tripaysim` seperti
 * vertical-slice.sh. Kunci Tripay dibaca dari .env secara internal, tidak pernah dicetak.
 */
export async function tripaysimPaid(reference: string): Promise<string> {
  if (!reference) throw new Error("reference Tripay kosong");
  const mode = process.env.E2E_TRIPAYSIM ?? "go";
  let out: string;
  if (mode === "docker") {
    out = await run(
      "docker",
      [
        "compose",
        "--profile",
        "tools",
        "run",
        "--rm",
        "-T",
        "tripaysim",
        "-reference",
        reference,
        "-fetch",
        "-scenario",
        "paid",
      ],
      REPO_ROOT,
      process.env,
    );
  } else {
    const env: NodeJS.ProcessEnv = {
      ...process.env,
      TZ: "UTC",
      TRIPAY_BASE_URL: envValue("TRIPAY_BASE_URL") || "https://tripay.co.id/api-sandbox",
      TRIPAY_MERCHANT_CODE: envValue("TRIPAY_MERCHANT_CODE"),
      TRIPAY_API_KEY: envValue("TRIPAY_API_KEY"),
      TRIPAY_PRIVATE_KEY: envValue("TRIPAY_PRIVATE_KEY"),
    };
    out = await run(
      "go",
      [
        "run",
        "./cmd/tripaysim",
        "-url",
        `${API_URL}/api/v1/payments/callback/tripay`,
        "-reference",
        reference,
        "-fetch",
        "-scenario",
        "paid",
      ],
      resolve(REPO_ROOT, "backend"),
      env,
    );
  }
  const last = out.split("\n").filter(Boolean).at(-1) ?? "";
  if (!/HTTP 200/.test(last)) throw new Error(`callback tripaysim tidak 200: ${scrub(out)}`);
  return scrub(last).replace(/(HTTP \d+).*/, "$1");
}
