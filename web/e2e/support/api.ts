import { type APIRequestContext, expect, request } from "@playwright/test";
import { API_URL, accounts, demoPassword } from "./env";

/**
 * Fixture API (bukan bagian alur UI yang diuji): login token, klon event berbayar, polling.
 * Pola sama dengan scripts/e2e/vertical-slice.sh agar Event A hasil seed tetap utuh untuk demo.
 */
export async function apiContext(): Promise<APIRequestContext> {
  return request.newContext({
    baseURL: API_URL,
    extraHTTPHeaders: { Accept: "application/json" },
  });
}

export async function apiLogin(api: APIRequestContext, email: string): Promise<string> {
  const res = await api.post("/api/v1/auth/login", {
    data: { email, password: demoPassword() },
  });
  expect(res.status(), `login API untuk ${email}`).toBe(200);
  const body = (await res.json()) as { access_token?: string };
  expect(body.access_token, "access_token").toBeTruthy();
  return body.access_token as string;
}

function auth(token: string) {
  return { Authorization: `Bearer ${token}` };
}

export async function orgIdFor(api: APIRequestContext, token: string, slug: string) {
  const res = await api.get("/api/v1/me", { headers: auth(token) });
  expect(res.status(), "GET /me").toBe(200);
  const me = (await res.json()) as {
    memberships?: { org_id: string; org_slug: string; org_name?: string }[];
  };
  const m = me.memberships?.find((x) => x.org_slug === slug);
  expect(m, `${accounts.panitia} anggota ${slug}`).toBeTruthy();
  return { id: m?.org_id as string, name: m?.org_name ?? "" };
}

export type E2EEvent = { id: string; slug: string; title: string };

/** Klon Event A: berbayar Rp25.000, mulai 1 jam lalu, selesai 8 jam lagi, dipublikasikan. */
export async function createPaidEvent(
  api: APIRequestContext,
  token: string,
  orgId: string,
  tag: string,
): Promise<E2EEvent> {
  const now = Date.now();
  const slug = `e2e-ui-${tag}-${now.toString(36)}`;
  // Judul unik per run (jam WIB) agar asersi teks tidak tertukar dengan run lain; tanpa label
  // project untuk report-shots supaya gambar laporan bersih.
  const jam = new Intl.DateTimeFormat("id-ID", {
    timeZone: "Asia/Jakarta",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hourCycle: "h23",
  })
    .format(now)
    .replace(/[:.]/g, ".");
  const title = `Seminar Integrasi Sistem ${jam}${tag === "reportsh" ? "" : ` (${tag})`}`;
  const created = await api.post(`/api/v1/orgs/${orgId}/events`, {
    headers: auth(token),
    data: {
      slug,
      title,
      summary: "Klon Event A untuk uji e2e UI Playwright.",
      venue: "Aula Utama UNIPI",
      starts_at: new Date(now - 3600_000).toISOString().replace(/\.\d{3}Z$/, "Z"),
      ends_at: new Date(now + 8 * 3600_000).toISOString().replace(/\.\d{3}Z$/, "Z"),
      timezone: "Asia/Jakarta",
      capacity: 150,
      price_idr: 25000,
      cert_title: "Sertifikat Peserta",
      cert_signatories: [{ name: "Ketua Pelaksana", title: "Ketua Pelaksana" }],
    },
  });
  expect(created.status(), `buat event: ${await created.text()}`).toBe(201);
  const ev = (await created.json()) as { id: string; version: number };
  const published = await api.patch(`/api/v1/orgs/${orgId}/events/${ev.id}`, {
    headers: auth(token),
    data: { status: "published", version: ev.version },
  });
  expect(published.status(), `publikasi event: ${await published.text()}`).toBe(200);
  return { id: ev.id, slug, title };
}

/** Bersih-bersih setelah run: tutup event klon yang masih published (idempoten, best effort). */
export async function closeIfOpen(
  api: APIRequestContext,
  token: string,
  orgId: string,
  event: E2EEvent,
) {
  const res = await api.get(`/api/v1/events/${event.slug}`);
  if (res.status() !== 200) return;
  const ev = (await res.json()) as { status?: string };
  if (ev.status !== "published") return;
  await api.post(`/api/v1/orgs/${orgId}/events/${event.id}/close`, {
    headers: auth(token),
    data: {},
  });
}

type MyRegistration = {
  id: string;
  status: string;
  created_at?: string;
  event?: { slug?: string };
  payment?: {
    status?: string;
    provider_ref?: string | null;
    expires_at?: string | null;
    superseded_at?: string | null;
  } | null;
};

/**
 * Backend membatasi 2 pendaftaran menunggu bayar per pengguna (MaxPendingUser). Sisa run e2e
 * yang gagal di tengah dibereskan: milik project ini (slug e2e-ui-<tag>-) atau run e2e UI lain
 * yang lebih tua dari 15 menit. Tanpa kode bayar aktif: dibatalkan. Dengan kode aktif: dilunasi
 * lewat tripaysim PAID (transaksi sandbox) agar slot kembali. Event seed tidak pernah disentuh.
 */
export async function settleStalePending(
  api: APIRequestContext,
  token: string,
  tag: string,
  payStale: (reference: string) => Promise<unknown>,
) {
  const res = await api.get("/api/v1/me/registrations?limit=100", { headers: auth(token) });
  if (res.status() !== 200) return [];
  const items = ((await res.json()) as { items?: MyRegistration[] }).items ?? [];
  const now = Date.now();
  const settled: string[] = [];
  for (const reg of items) {
    const slug = reg.event?.slug ?? "";
    if (reg.status !== "pending_payment" || !slug.startsWith("e2e-ui-")) continue;
    const age = reg.created_at ? now - new Date(reg.created_at).getTime() : 0;
    if (!slug.startsWith(`e2e-ui-${tag}-`) && age < 15 * 60_000) continue;
    const p = reg.payment;
    const active =
      p &&
      (p.status === "UNPAID" || p.status === "CREATING") &&
      !p.superseded_at &&
      (!p.expires_at || new Date(p.expires_at).getTime() > now);
    if (active && p?.provider_ref) {
      await payStale(p.provider_ref).catch(() => undefined);
      settled.push(`${slug}:paid`);
    } else if (!active) {
      const c = await api.post(`/api/v1/registrations/${reg.id}/cancel`, { headers: auth(token) });
      settled.push(`${slug}:cancel ${c.status()}`);
    }
  }
  return settled;
}

/** Tunggu tiket terbit dan pass tersinkron ke Absensi (ready_to_scan). */
export async function waitTicketReady(
  api: APIRequestContext,
  token: string,
  registrationId: string,
  timeoutMs = 120_000,
) {
  await expect
    .poll(
      async () => {
        const res = await api.get(`/api/v1/me/registrations/${registrationId}`, {
          headers: auth(token),
        });
        if (res.status() !== 200) return `HTTP ${res.status()}`;
        const reg = (await res.json()) as { ticket?: { ready_to_scan?: boolean } | null };
        return reg.ticket?.ready_to_scan ? "ready" : "pending";
      },
      { timeout: timeoutMs, intervals: [1000, 2000] },
    )
    .toBe("ready");
}

/** Tunggu sertifikat peserta untuk event terbit; kembalikan kode verifikasi. */
export async function waitCertificate(
  api: APIRequestContext,
  token: string,
  eventId: string,
  timeoutMs = 120_000,
): Promise<string> {
  let code = "";
  await expect
    .poll(
      async () => {
        const res = await api.get("/api/v1/me/certificates", { headers: auth(token) });
        if (res.status() !== 200) return "";
        const body = (await res.json()) as {
          items?: { event_id?: string; event?: { id?: string }; verify_code?: string }[];
        };
        const hit = body.items?.find(
          (c) => (c.event_id ?? c.event?.id) === eventId && Boolean(c.verify_code),
        );
        code = hit?.verify_code ?? "";
        return code;
      },
      { timeout: timeoutMs, intervals: [1000, 2000] },
    )
    .not.toBe("");
  return code;
}
