#!/usr/bin/env node
// check-refs.mjs: referensi yang disitasi naskah (PLAN.md §10.5).
//   node check-refs.mjs [--offline] [--strict]
// - URL: 2xx = OK; 404/410/DNS = GALAT; 401/403/429/5xx = PERINGATAN.
// - Kutipan pendukung harus ada di sumber (teks halaman dinormalisasi). Tidak ditemukan = PERINGATAN
//   (GALAT dengan --strict) karena sebagian halaman dirender JavaScript.
// - Tumpang-tindih >= 10 kata berurutan antara naskah (di luar tanda kutip) dan kutipan/teks sumber = GALAT,
//   kecuali rangkaian kata itu adalah judul sumber (nama peraturan/standar).
// - Aturan sumber: peraturan dari JDIH resmi (*.go.id); TOGAF disebut "10th Edition"; P1-P5 disitasi; <= 12 entri.
import { assembleReport } from './lib/report.mjs';
import { runsText } from './lib/markdown.mjs';

const UA = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) eventbemhim-check-refs/0.1';

export function normalizeText(s, { html = true } = {}) {
  let t = String(s);
  if (html) t = t.replace(/<script[\s\S]*?<\/script>|<style[\s\S]*?<\/style>/gi, ' ').replace(/<[^>]+>/g, ' ');
  return t
    .replace(/&nbsp;|&#160;/g, ' ')
    .replace(/&amp;/g, '&')
    .replace(/&quot;|&#34;/g, '"')
    .replace(/&#39;|&rsquo;|&lsquo;/g, "'")
    .replace(/[®™]/g, '')
    .replace(/[‘’]/g, "'")
    .replace(/[“”]/g, '"')
    .replace(/\s+/g, ' ')
    .trim()
    .toLowerCase();
}

export function words(s) {
  return normalizeText(s).replace(/[^\p{L}\p{N}\s-]/gu, ' ').split(/\s+/).filter(Boolean);
}

/** Rangkaian >= n kata yang sama antara teks a dan b (mengembalikan contoh pertama atau null). */
export function overlapNgrams(a, b, n = 10, exclude = []) {
  const wa = words(a);
  const wb = words(b);
  if (wa.length < n || wb.length < n) return null;
  const set = new Set();
  for (let i = 0; i + n <= wb.length; i++) set.add(wb.slice(i, i + n).join(' '));
  const ex = exclude.map((e) => words(e).join(' '));
  for (let i = 0; i + n <= wa.length; i++) {
    const g = wa.slice(i, i + n).join(' ');
    if (set.has(g) && !ex.some((e) => e.includes(g))) return g;
  }
  return null;
}

/** Teks naskah tanpa bagian bertanda kutip ("..."). */
export function stripQuoted(s) {
  return s.replace(/"[^"]*"|“[^”]*”/g, ' ');
}

async function fetchText(url, timeoutMs = 20000) {
  const ctrl = new AbortController();
  const t = setTimeout(() => ctrl.abort(), timeoutMs);
  try {
    const res = await fetch(url, { headers: { 'User-Agent': UA, Accept: 'text/html,application/xhtml+xml,text/plain;q=0.9,*/*;q=0.5' }, redirect: 'follow', signal: ctrl.signal });
    const type = res.headers.get('content-type') || '';
    const body = /pdf/i.test(type) ? '' : await res.text();
    return { status: res.status, body, type };
  } catch (e) {
    return { status: 0, body: '', error: e.cause?.code || e.name || e.message };
  } finally {
    clearTimeout(t);
  }
}

export function classify(status) {
  if (status >= 200 && status < 300) return 'ok';
  if (status === 404 || status === 410 || status === 0) return 'error';
  return 'warning';
}

async function main() {
  const args = new Set(process.argv.slice(2));
  const report = assembleReport();
  const { ctx, citationOrder, sections } = report;
  const errors = [];
  const warnings = [];
  const naskah = stripQuoted(sections.filter((s) => s.file !== 'daftar-pustaka').flatMap((s) => s.blocks.map((b) => (b.runs ? runsText(b.runs) : b.captionText || ''))).join('\n'));
  if (citationOrder.length > 12) errors.push(`Daftar Pustaka ${citationOrder.length} entri (> 12)`);
  for (const p of ['p1', 'p2', 'p3', 'p4', 'p5']) if (!citationOrder.includes(p)) errors.push(`materi kuliah ${p} tidak disitasi`);
  const results = await Promise.all(
    citationOrder.map(async (id) => {
      const ref = ctx.refs.byId.get(id);
      const out = { id, status: 'luring', notes: [] };
      if (ref.jenis === 'peraturan' && !/\.go\.id\//.test(ref.url || '')) errors.push(`${id}: peraturan bukan dari JDIH resmi (${ref.url})`);
      if (id === 'togaf10' && !/10th Edition/.test(ref.judul)) errors.push('togaf10: judul wajib menyebut 10th Edition');
      const quote = ref.kutipan_pendukung || '';
      const hit = overlapNgrams(naskah, quote, 10, [ref.judul]);
      if (hit) errors.push(`${id}: naskah tumpang-tindih >= 10 kata dengan kutipan sumber: "${hit}"`);
      if (!ref.url || args.has('--offline')) return out;
      const r = await fetchText(ref.url);
      const cls = classify(r.status);
      out.status = r.status || r.error;
      if (cls === 'error') errors.push(`${id}: URL ${ref.url} -> ${r.status || r.error}`);
      else if (cls === 'warning') warnings.push(`${id}: URL ${ref.url} -> ${r.status}`);
      if (cls === 'ok' && quote) {
        const page = normalizeText(r.body, { html: /html/i.test(r.type || '') });
        const q = normalizeText(quote).replace(/`/g, '').replace(/[.;,]+$/, '');
        if (page && !page.replace(/`/g, '').includes(q)) (args.has('--strict') ? errors : warnings).push(`${id}: kutipan pendukung tidak ditemukan di halaman (periksa manual; mungkin dirender JavaScript)`);
        else if (page) out.notes.push('kutipan ditemukan');
        const big = overlapNgrams(naskah, r.body, 10, [ref.judul]);
        if (big) errors.push(`${id}: naskah tumpang-tindih >= 10 kata dengan teks sumber: "${big}"`);
      }
      return out;
    }),
  );
  for (const r of results) console.log(`  [${citationOrder.indexOf(r.id) + 1}] ${r.id}: ${r.status}${r.notes.length ? ` (${r.notes.join(', ')})` : ''}`);
  for (const w of warnings) console.log(`  PERINGATAN: ${w}`);
  for (const e of errors) console.log(`  GALAT: ${e}`);
  console.log(`check:refs ${citationOrder.length} entri: ${errors.length ? 'GAGAL' : 'LULUS'}`);
  process.exit(errors.length ? 1 : 0);
}

if (import.meta.url === `file://${process.argv[1]}`) main();
