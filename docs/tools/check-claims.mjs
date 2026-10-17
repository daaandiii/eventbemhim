#!/usr/bin/env node
// check-claims.mjs: integritas angka dan klaim (PLAN.md §10.5).
// 1. Angka di naskah (bab*.md, lampiran.md, slides/outline.json) hanya boleh lewat {{m.*}}, {{c.*}}, {{i.*}}, [@id],
//    ID (T1, FR-01, G3.1, ...), nomor bab/tabel/gambar, nomor peraturan, dan nama versi standar.
// 2. klaim.yaml: status sah; label wajib Google/Tripay; setiap FR/NFR punya klaim; bukti uji ada dan lulus di
//    metrics.json (klaim implemented); berkas bukti ada.
// 3. constants.json: nilai cocok dengan berkas sumbernya (pola "cek").
// 4. risiko.yaml: label mitigasi sah; "Terimplementasi" merujuk klaim yang ada dan tidak not_implemented.
import fs from 'node:fs';
import path from 'node:path';
import { Lexer } from 'marked';
import { LAPORAN, REPO, SLIDES, CHAPTER_FILES, APPENDIX_FILE, loadConstantsRaw, readJson, readYaml } from './lib/common.mjs';

export const STATUSES = ['implemented', 'partial', 'simulated', 'pending_manual', 'not_implemented'];
export const REQUIRED_LABELS = {
  google: 'diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi',
  tripay: 'transaksi sandbox nyata + callback ditandatangani tripaysim',
};

// Pola yang boleh memuat angka (dihapus sebelum mencari digit tersisa).
const ALLOWED = [
  /<!--[\s\S]*?-->/g,
  /\{\{[^}]*\}\}/g,
  /\[@[A-Za-z0-9_.-]+\]/g,
  /\[\[ISI[^\]]*\]\]/g,
  /`[^`]*`/g,
  /https?:\/\/\S+/g,
  /\b(?:T|K|R|P|PP|FR|NFR|L|G|API|ADR|K-FR|K-NFR)-?\d+(?:\.\d+)?[a-c]?\b/g, // ID
  /\bL\.\d\b/g,
  /^#{1,6} \d+(?:\.\d+)*/gm, // nomor judul
  /\b(?:Tabel|Gambar|subbab|Subbab|Bab|fase|Fase|Pasal)\s+[\dL]+(?:\.\d+)?(?:\s*(?:dan|,)\s*(?:Tabel\s+)?\d+(?:\.\d+)?)*/g,
  /\bNomor \d+ Tahun \d{4}\b/g,
  /\bUU \d+\/\d{4}\b/g,
  /\bCSF 2\.0\b/g,
  /\b10th Edition\b/g,
  /\bSP 800-30(?: Rev\. 1)?\b/g,
  /\b360-degree\b/g,
  /\bOAuth2\b/g,
  /\bKelompok \d\b/g,
  /\b[1-6]\.[1-9]\b/g, // rujukan subbab bebas (mis. "penilaian risiko 4.3")
];

/** Kembalikan daftar { line, text } yang masih memuat digit setelah pola yang diizinkan dihapus. */
export function findStrayNumbers(md) {
  const hits = [];
  // Sel kolom bernama "No" atau "Pasal" pada tabel boleh berisi angka.
  const skipCells = new Set();
  const tokens = new Lexer({ gfm: true }).lex(md);
  for (const t of tokens) {
    if (t.type !== 'table') continue;
    t.header.forEach((h, i) => {
      if (/^(No|Pasal)$/i.test(h.text.trim())) for (const r of t.rows) skipCells.add(r[i].text.trim());
    });
  }
  md.split('\n').forEach((raw, idx) => {
    let s = raw;
    if (s.trim().startsWith('|')) {
      s = s
        .split('|')
        .map((c) => (skipCells.has(c.trim()) ? '' : c))
        .join('|');
    }
    for (const re of ALLOWED) s = s.replace(re, ' ');
    if (/\d/.test(s)) hits.push({ line: idx + 1, text: raw.trim().slice(0, 120) });
  });
  return hits;
}

export function checkClaims(claims, { tests = null, metricsKnown = false } = {}) {
  const errors = [];
  const warnings = [];
  const ids = new Set();
  for (const c of claims) {
    if (!c.id) errors.push('klaim tanpa id');
    if (ids.has(c.id)) errors.push(`id klaim ganda: ${c.id}`);
    ids.add(c.id);
    if (!STATUSES.includes(c.status)) errors.push(`${c.id}: status tidak sah "${c.status}"`);
    const text = `${c.klaim} ${c.label || ''}`.toLowerCase();
    if (/google/.test(text) && c.label !== REQUIRED_LABELS.google) errors.push(`${c.id}: label Google wajib "${REQUIRED_LABELS.google}"`);
    if (/tripay/.test(text) && c.label !== REQUIRED_LABELS.tripay) errors.push(`${c.id}: label Tripay wajib "${REQUIRED_LABELS.tripay}"`);
    for (const b of c.bukti || []) {
      if (b.jenis === 'go-test') {
        if (!tests) {
          warnings.push(`${c.id}: ${b.nama} tidak dapat dicek (metrics.json tanpa daftar uji)`);
          continue;
        }
        const st = tests[b.nama];
        if (!st) (c.status === 'implemented' ? errors : warnings).push(`${c.id}: uji ${b.nama} tidak ada di artefak`);
        else if (st !== 'pass') (c.status === 'implemented' ? errors : warnings).push(`${c.id}: uji ${b.nama} berstatus ${st}`);
      } else if (b.jenis === 'berkas' || b.jenis === 'skrip') {
        if (!fs.existsSync(path.join(REPO, b.berkas))) errors.push(`${c.id}: berkas bukti tidak ada: ${b.berkas}`);
        if (b.metrik && metricsKnown && metricsKnown[b.metrik] == null) warnings.push(`${c.id}: metrik ${b.metrik} belum diukur`);
      } else errors.push(`${c.id}: jenis bukti tidak dikenal "${b.jenis}"`);
    }
    if (c.status === 'implemented' && !(c.bukti || []).length) errors.push(`${c.id}: implemented tanpa bukti`);
  }
  for (const pfx of ['FR', 'NFR']) {
    for (let i = 1; i <= 7; i++) {
      const id = `${pfx}-0${i}`;
      if (!claims.some((c) => (c.kebutuhan || []).includes(id))) errors.push(`${id} tidak punya klaim`);
    }
  }
  return { errors, warnings };
}

export function checkConstants(raw, repo = REPO) {
  const errors = [];
  for (const [k, v] of Object.entries(raw)) {
    if (k.startsWith('_') || !v || !v.cek) continue;
    const f = path.join(repo, v.cek.berkas);
    if (!fs.existsSync(f)) {
      errors.push(`c.${k}: berkas sumber tidak ada (${v.cek.berkas})`);
      continue;
    }
    const m = fs.readFileSync(f, 'utf8').match(new RegExp(v.cek.pola));
    if (!m) errors.push(`c.${k}: pola tidak ditemukan di ${v.cek.berkas}`);
    else if (String(m[1]) !== String(v.nilai)) errors.push(`c.${k}: nilai ${v.nilai} berbeda dengan sumber (${m[1]} di ${v.cek.berkas})`);
  }
  return errors;
}

export function checkRisks(risks, claims) {
  const errors = [];
  const byId = new Map(claims.map((c) => [c.id, c]));
  for (const r of risks) {
    for (const m of r.mitigasi || []) {
      if (!['Terimplementasi', 'Rencana'].includes(m.label)) errors.push(`${r.id}: label mitigasi tidak sah "${m.label}"`);
      if (m.label === 'Terimplementasi') {
        const refs = [...m.teks.matchAll(/K-[A-Z]+\d+[a-c]?/g)].map((x) => x[0]);
        if (!refs.length) errors.push(`${r.id}: mitigasi Terimplementasi tanpa rujukan klaim`);
        for (const id of refs) {
          const c = byId.get(id);
          if (!c) errors.push(`${r.id}: klaim ${id} tidak ada`);
          else if (c.status === 'not_implemented') errors.push(`${r.id}: klaim ${id} belum diimplementasikan`);
        }
      }
    }
  }
  return errors;
}

function main() {
  const errors = [];
  const warnings = [];
  for (const f of [...CHAPTER_FILES, APPENDIX_FILE]) {
    const md = fs.readFileSync(path.join(LAPORAN, f), 'utf8');
    for (const h of findStrayNumbers(md)) errors.push(`${f}:${h.line}: angka di luar {{m.*}}/{{c.*}}/[@id]: ${h.text}`);
    for (const m of md.matchAll(/\{\{\s*m\.([A-Za-z0-9_]+)\s*\}\}/g)) {
      const metrics = readJson(path.join(LAPORAN, 'metrics.json')).m || {};
      if (!(m[1] in metrics)) errors.push(`${f}: kunci metrics tidak dikenal m.${m[1]}`);
    }
  }
  const outline = readJson(path.join(SLIDES, 'outline.json'));
  for (const s of outline.slides) {
    for (const t of [s.judul, ...(s.poin || [])]) for (const h of findStrayNumbers(t)) errors.push(`slide ${s.no}: angka di luar placeholder: ${h.text}`);
  }
  const claims = readYaml(path.join(LAPORAN, 'klaim.yaml')).klaim || [];
  const metricsDoc = fs.existsSync(path.join(LAPORAN, 'metrics.json')) ? readJson(path.join(LAPORAN, 'metrics.json')) : {};
  const c = checkClaims(claims, { tests: metricsDoc.tests || null, metricsKnown: metricsDoc.m || false });
  errors.push(...c.errors);
  warnings.push(...c.warnings);
  errors.push(...checkConstants(loadConstantsRaw()));
  errors.push(...checkRisks(readYaml(path.join(LAPORAN, 'risiko.yaml')).risiko || [], claims));
  if (metricsDoc.source_commit) console.log(`check:claims metrics.json commit ${metricsDoc.source_commit.slice(0, 12)} diukur ${metricsDoc.measured_at}`);
  for (const w of warnings) console.log(`  PERINGATAN: ${w}`);
  for (const e of errors) console.log(`  GALAT: ${e}`);
  console.log(`check:claims ${claims.length} klaim: ${errors.length ? 'GAGAL' : 'LULUS'}`);
  process.exit(errors.length ? 1 : 0);
}

if (import.meta.url === `file://${process.argv[1]}`) main();
