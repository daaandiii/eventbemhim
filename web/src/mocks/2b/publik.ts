import type { HttpHandler } from "msw";
import { HttpResponse, http } from "msw/http";
import type { EventDetail } from "@/api/types";

/**
 * Handler MSW fase 2b jalur "publik". Dipasang sebelum handler dasar (mocks/handlers.ts) sehingga
 * menang untuk path yang sama. Ikuti kontrak openapi.yaml dan kode galat handler Go.
 *
 * Isi: GET /api/v1/events dan /api/v1/events/{slug} dengan field baru (poster, contact,
 * cancelled_at, cancel_reason), satu event contoh yang dibatalkan, dan GET /api/v1/posters/{id}
 * (+ /og) yang mengembalikan PNG contoh. Semua data fiktif dan berlabel contoh.
 *
 * Keadaan dasar (db) dimuat lewat import() dinamis di dalam handler agar tidak terjadi impor
 * melingkar dengan mocks/handlers.ts saat modul dievaluasi.
 */

const p = (path: string) => `*${path}`;
const iso = (offsetMs: number) => new Date(Date.now() + offsetMs).toISOString();
const DAY = 24 * 60 * 60 * 1000;
const HOUR = 60 * 60 * 1000;

const POSTER_ID = "60000000-0000-4000-8000-000000000001";
const posterWorkshop: NonNullable<EventDetail["poster"]> = {
  id: POSTER_ID,
  url: `/api/v1/posters/${POSTER_ID}`,
  og_url: `/api/v1/posters/${POSTER_ID}/og`,
  content_type: "image/png",
  width: 1080,
  height: 1350,
  size_bytes: 182_344,
  updated_at: "2026-10-10T03:00:00Z",
};

/** Field tambahan per slug di atas data dasar. */
const extras: Record<string, Partial<EventDetail>> = {
  "demo-seminar-integrasi-sistem": {
    contact_name: "Rani Putri (narahubung contoh)",
    contact_whatsapp: "+6281200000001",
    contact_email: "seminar.contoh@example.com",
    group_link: "https://chat.whatsapp.com/ContohGrupSeminar",
    contact: {
      name: "Rani Putri (narahubung contoh)",
      whatsapp: "+6281200000001",
      whatsapp_url: "https://wa.me/6281200000001",
      email: "seminar.contoh@example.com",
      group_link: "https://chat.whatsapp.com/ContohGrupSeminar",
    },
  },
  "demo-workshop-desain-antarmuka": {
    poster: posterWorkshop,
    contact: {
      name: "Sekretariat HIMA SI (contoh)",
      whatsapp: null,
      whatsapp_url: null,
      email: "hima.contoh@example.com",
      group_link: null,
    },
  },
};

/** Event contoh yang dibatalkan panitia (tidak tampil di daftar, bisa dibuka lewat slug). */
function cancelledEvent(): Omit<EventDetail, "viewer"> {
  return {
    id: "20000000-0000-4000-8000-0000000000c1",
    org: {
      id: "10000000-0000-4000-8000-000000000001",
      slug: "demo-bem",
      name: "BEM UNIPI (contoh)",
    },
    slug: "demo-malam-keakraban",
    title: "Malam Keakraban Mahasiswa Baru",
    summary: "Malam keakraban mahasiswa baru (data contoh).",
    description:
      "Acara keakraban untuk mahasiswa baru.\nSusunan acara: pembukaan, permainan, dan penutupan.\n\nInformasi lengkap: https://example.com/makrab-contoh.",
    venue: "Lapangan Kampus UNIPI",
    status: "cancelled",
    starts_at: iso(10 * DAY),
    ends_at: iso(10 * DAY + 4 * HOUR),
    timezone: "Asia/Jakarta",
    registration_opens_at: iso(-5 * DAY),
    registration_closes_at: iso(9 * DAY),
    capacity: 200,
    seats_taken: 0,
    seats_available: 0,
    price_idr: 15000,
    is_free: false,
    is_demo: true,
    poster: null,
    cert_title: "Sertifikat Peserta",
    requires_npm: false,
    allow_minors: false,
    version: 3,
    cancelled_at: iso(-1 * DAY),
    cancel_reason: "Lokasi tidak tersedia pada tanggal tersebut karena dipakai kegiatan kampus.",
    contact: {
      name: "Panitia Makrab (contoh)",
      whatsapp: "+6281200000002",
      whatsapp_url: "https://wa.me/6281200000002",
      email: null,
      group_link: null,
    },
  };
}

function withExtras<T extends { slug: string }>(e: T): T {
  const more = extras[e.slug];
  return more
    ? { ...e, poster: null, contact: null, ...more }
    : { poster: null, contact: null, ...e };
}

async function baseDb() {
  const mod = await import("@/mocks/handlers");
  return mod.db;
}

const TINY_PNG =
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==";

/** PNG poster contoh: digambar di browser (OffscreenCanvas), selain itu PNG 1x1 teal. */
async function posterPng(width: number, height: number): Promise<ArrayBuffer> {
  if (typeof OffscreenCanvas !== "undefined") {
    try {
      const c = new OffscreenCanvas(width, height);
      const ctx = c.getContext("2d");
      if (ctx) {
        ctx.fillStyle = "#07464F";
        ctx.fillRect(0, 0, width, height);
        ctx.strokeStyle = "rgba(212,240,106,0.6)";
        ctx.lineWidth = width * 0.04;
        ctx.beginPath();
        ctx.arc(width * 0.85, height * 0.12, width * 0.3, 0, Math.PI * 2);
        ctx.stroke();
        ctx.fillStyle = "#FFFFFF";
        ctx.font = `800 ${Math.round(width * 0.09)}px sans-serif`;
        ctx.fillText("Workshop", width * 0.08, height * 0.62);
        ctx.fillText("Desain Antarmuka", width * 0.08, height * 0.72);
        ctx.fillStyle = "#D4F06A";
        ctx.font = `700 ${Math.round(width * 0.045)}px sans-serif`;
        ctx.fillText("Poster contoh (data demo)", width * 0.08, height * 0.84);
        const blob = await c.convertToBlob({ type: "image/png" });
        return await blob.arrayBuffer();
      }
    } catch {
      // jatuh ke PNG kecil
    }
  }
  const bin = atob(TINY_PNG);
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return bytes.buffer;
}

function problem(status: number, code: string, title: string, detail?: string) {
  return HttpResponse.json(
    { type: "about:blank", title, status, code, detail, request_id: "req-mock-publik" },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

export const handlers: HttpHandler[] = [
  http.get(p("/api/v1/events"), async ({ request }) => {
    const db = await baseDb();
    const url = new URL(request.url);
    const q = url.searchParams.get("q")?.toLowerCase() ?? "";
    const org = url.searchParams.get("org");
    const items = db.events
      .filter((e) => e.status === "published" || e.status === "closed")
      .filter(
        (e) => !q || e.title.toLowerCase().includes(q) || e.org.name.toLowerCase().includes(q),
      )
      .filter((e) => !org || e.org.slug === org)
      .map((e) => {
        const { cert_title: _c, version: _v, contact: _ct, ...rest } = withExtras(e) as EventDetail;
        return rest;
      });
    return HttpResponse.json({
      items,
      pagination: { next_cursor: null, limit: 50, total: items.length },
    });
  }),
  http.get(p("/api/v1/events/:slug"), async ({ request, params }) => {
    const db = await baseDb();
    const slug = String(params.slug);
    const base =
      db.events.find((x) => x.slug === slug) ??
      (slug === "demo-malam-keakraban" ? cancelledEvent() : undefined);
    if (!base) return problem(404, "NOT_FOUND", "Tidak ditemukan", "Event tidak ditemukan.");
    const authed =
      db.loggedIn && Boolean(request.headers.get("Authorization")?.startsWith("Bearer "));
    let viewer: EventDetail["viewer"] = null;
    if (authed) {
      const reg = [...db.registrations].reverse().find((r) => r.event.id === base.id);
      viewer = reg
        ? { registration_id: reg.id, journey: reg.journey }
        : { registration_id: null, journey: null };
    }
    return HttpResponse.json({ ...withExtras(base), viewer });
  }),
  http.get(p("/api/v1/posters/:posterId/og"), async ({ params }) => {
    if (params.posterId !== POSTER_ID) return problem(404, "NOT_FOUND", "Tidak ditemukan");
    return new HttpResponse(await posterPng(960, 1200), {
      headers: {
        "Content-Type": "image/png",
        "Cache-Control": "public, max-age=31536000, immutable",
      },
    });
  }),
  http.get(p("/api/v1/posters/:posterId"), async ({ params }) => {
    if (params.posterId !== POSTER_ID) return problem(404, "NOT_FOUND", "Tidak ditemukan");
    return new HttpResponse(await posterPng(posterWorkshop.width, posterWorkshop.height), {
      headers: {
        "Content-Type": "image/png",
        "Cache-Control": "public, max-age=31536000, immutable",
      },
    });
  }),
];
