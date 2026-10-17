/**
 * Pembantu tautan publik halaman event. Semua tautan yang berasal dari isian panitia divalidasi
 * di sini sebelum dirender: hanya http/https (tanpa kredensial di URL), mailto untuk email yang
 * berbentuk wajar, dan wa.me untuk nomor E.164. Nilai lain dirender sebagai teks biasa.
 */

/** URL http/https yang aman ditautkan; null untuk skema lain, URL rusak, atau berisi kredensial. */
export function safeHttpUrl(raw: string | null | undefined, opts: { httpsOnly?: boolean } = {}) {
  if (!raw) return null;
  let url: URL;
  try {
    url = new URL(raw.trim());
  } catch {
    return null;
  }
  const allowed = opts.httpsOnly ? ["https:"] : ["http:", "https:"];
  if (!allowed.includes(url.protocol)) return null;
  if (url.username || url.password) return null;
  return url.href;
}

/** Tautan wa.me dari nomor E.164 (+628...). null bila nomor tidak berbentuk E.164. */
export function whatsappUrl(e164: string | null | undefined): string | null {
  if (!e164) return null;
  const compact = e164.replace(/[\s-]/g, "");
  if (!/^\+[1-9]\d{7,14}$/.test(compact)) return null;
  return `https://wa.me/${compact.slice(1)}`;
}

/** mailto: untuk alamat email berbentuk wajar; null selain itu. */
export function mailtoUrl(email: string | null | undefined): string | null {
  if (!email) return null;
  const v = email.trim();
  if (!/^[^\s@<>"'()[\]\\,;:]+@[^\s@<>"'()[\]\\,;:]+\.[^\s@<>"'()[\]\\,;:]+$/.test(v)) return null;
  return `mailto:${v}`;
}

/** Path poster relatif same-origin (/api/v1/posters/...). URL luar atau protocol-relative ditolak. */
export function posterSrc(url: string | null | undefined): string | null {
  if (!url?.startsWith("/") || url.startsWith("//")) return null;
  return url;
}

export type TextSegment =
  | { type: "text"; value: string; start: number }
  | { type: "link"; value: string; href: string; start: number };

const URL_IN_TEXT = /\bhttps?:\/\/[^\s<>"'`]+/gi;
const TRAILING_PUNCT = /[.,;:!?'"\]}>]$/;

/** Buang tanda baca penutup kalimat dari ujung URL; ")" dibuang hanya bila tidak berpasangan. */
function trimUrl(candidate: string): string {
  let url = candidate;
  for (;;) {
    if (TRAILING_PUNCT.test(url)) {
      url = url.slice(0, -1);
      continue;
    }
    if (url.endsWith(")")) {
      const open = url.split("(").length - 1;
      const close = url.split(")").length - 1;
      if (close > open) {
        url = url.slice(0, -1);
        continue;
      }
    }
    return url;
  }
}

/**
 * Pecah teks menjadi potongan teks dan tautan. Hanya http/https yang menjadi tautan; teks lain
 * tidak pernah ditafsirkan sebagai HTML atau Markdown.
 */
export function linkify(text: string): TextSegment[] {
  const out: TextSegment[] = [];
  let last = 0;
  for (const m of text.matchAll(URL_IN_TEXT)) {
    const start = m.index ?? 0;
    const raw = trimUrl(m[0]);
    const href = safeHttpUrl(raw);
    if (!href) continue;
    if (start > last) out.push({ type: "text", value: text.slice(last, start), start: last });
    out.push({ type: "link", value: raw, href, start });
    last = start + raw.length;
  }
  if (last < text.length) out.push({ type: "text", value: text.slice(last), start: last });
  return out;
}

/** Paragraf deskripsi: dipisah baris kosong; baris tunggal dipertahankan lewat whitespace-pre-line. */
export function paragraphs(text: string): { text: string; start: number }[] {
  const normalized = text.replace(/\r\n?/g, "\n");
  const out: { text: string; start: number }[] = [];
  let offset = 0;
  for (const chunk of normalized.split(/(\n{2,})/)) {
    if (!/^\n+$/.test(chunk)) {
      const trimmed = chunk.replace(/^\n+|\s+$/g, "");
      if (trimmed.trim()) out.push({ text: trimmed, start: offset });
    }
    offset += chunk.length;
  }
  return out;
}
