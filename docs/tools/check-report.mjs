#!/usr/bin/env node
// check-report.mjs: gerbang PDF laporan (PLAN.md §10.4).
//   node check-report.mjs [--pdf <berkas>] [--final]
// GAGAL bila: halaman > 20 (atau > 19 bila PDF tidak dirender Word), struktur/judul tidak lengkap atau tidak
// berurutan, ada bagian terlarang, cover < 4 unsur, URL repo tidak ada, PDF > 5 MB, bukan A4.
// PERINGATAN: selisih anggaran per bab, placeholder [[ISI, "belum diukur", nomor gambar/tabel tidak urut.
// --final menjadikan placeholder dan "belum diukur" sebagai galat.
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { FINAL_DIR as FINAL_BASE, REPO, groupFileName, loadIdentity, outDir } from './lib/common.mjs';
import { assembleReport } from './lib/report.mjs';
import { runsText } from './lib/markdown.mjs';

export const EXPECTED_HEADINGS = [
  'DAFTAR ISI',
  'BAB I PENDAHULUAN', '1.1 Latar Belakang', '1.2 Tujuan',
  'BAB II ANALISIS MASALAH', '2.1 Current State', '2.2 Pain Points',
  'BAB III ARSITEKTUR INTEGRASI', '3.1 High-Level Diagram', '3.2 Component Design', '3.3 Technology Stack',
  '3.4 Integration Patterns', '3.5 Security Framework', '3.6 Monitoring and Observability',
  'BAB IV IMPLEMENTASI DAN MIGRASI', '4.1 Roadmap', '4.2 Bukti Implementasi', '4.3 Risk Assessment',
  'BAB V KESIMPULAN DAN REKOMENDASI',
  'DAFTAR PUSTAKA', 'LAMPIRAN',
];
export const FORBIDDEN = ['KATA PENGANTAR', 'ABSTRAK', 'ABSTRACT', 'DAFTAR GAMBAR', 'DAFTAR TABEL', 'DAFTAR SINGKATAN', 'DAFTAR LAMPIRAN'];
export const BUDGET = { 'BAB I PENDAHULUAN': 1, 'BAB II ANALISIS MASALAH': 3, 'BAB III ARSITEKTUR INTEGRASI': 6, 'BAB IV IMPLEMENTASI DAN MIGRASI': 4, 'BAB V KESIMPULAN DAN REKOMENDASI': 1, 'DAFTAR PUSTAKA': 1, LAMPIRAN: 1 };
export const REPO_URL = 'https://github.com/daaandiii/eventbemhim';

const norm = (s) => s.replace(/\s+/g, ' ').trim();

/** Analisis teks per halaman (hasil pdftotext, dipisah \f). Fungsi murni agar bisa diuji. */
export function analyzePages(pages, { identity, maxPages = 19, final = false } = {}) {
  const errors = [];
  const warnings = [];
  const n = pages.length;
  if (n > maxPages) errors.push(`jumlah halaman ${n} > ${maxPages}`);
  const lines = pages.map((p) => p.split('\n').map(norm).filter(Boolean));
  // Struktur: judul muncul berurutan; Daftar Isi dicari di halaman 2, selebihnya setelah halaman Daftar Isi.
  const found = {};
  let tocPage = lines.findIndex((ls) => ls.some((l) => l === 'DAFTAR ISI'));
  if (tocPage < 0) errors.push('Daftar Isi tidak ditemukan');
  else found['DAFTAR ISI'] = tocPage;
  let cursor = Math.max(tocPage + 1, 1);
  for (const h of EXPECTED_HEADINGS.slice(1)) {
    let at = -1;
    for (let i = cursor; i < n && at < 0; i++) if (lines[i].some((l) => l === h || l.startsWith(`${h} `) && /^\d/.test(h) === false)) at = i;
    if (at < 0) {
      errors.push(`judul tidak ditemukan atau tidak berurutan: "${h}"`);
      continue;
    }
    found[h] = at;
    cursor = at;
    if (!/^\d/.test(h)) {
      const first = lines[at][0] || '';
      if (first !== h) warnings.push(`"${h}" tidak berada di awal halaman ${at + 1}`);
    }
  }
  // Bagian terlarang (sebagai baris judul berdiri sendiri).
  for (let i = 0; i < n; i++) for (const f of FORBIDDEN) if (lines[i].includes(f)) errors.push(`bagian terlarang "${f}" di halaman ${i + 1}`);
  // Cover: 4 unsur.
  const cover = (pages[0] || '').replace(/\s+/g, ' ');
  const unsur = {
    'nama kelompok': /Kelompok\s+\d+\s*:\s*\S+/.test(cover),
    'anggota + NPM': /\bNPM\b/.test(cover) && (identity?.anggota || []).some((a) => cover.includes(a.nama)),
    'studi kasus': /Studi Kasus/i.test(cover),
    tanggal: /Tanggal\s*:/.test(cover),
  };
  const ada = Object.entries(unsur).filter(([, v]) => v).map(([k]) => k);
  if (ada.length < 4) errors.push(`cover hanya memuat ${ada.length} dari 4 unsur (kurang: ${Object.keys(unsur).filter((k) => !unsur[k]).join(', ')})`);
  if (/\[NPM\]|\[\[ISI/.test(cover)) (final ? errors : warnings).push('cover masih memuat placeholder (NPM/tanggal/nama kelompok)');
  // URL repo.
  const all = pages.join('\n');
  if (!all.replace(/\s+/g, '').includes(REPO_URL)) errors.push(`URL repo ${REPO_URL} tidak ditemukan`);
  // Placeholder dan metrik belum diukur.
  const isi = (all.match(/\[\[ISI/g) || []).length;
  if (isi) (final ? errors : warnings).push(`${isi} placeholder [[ISI ...]] tersisa`);
  const bd = (all.match(/belum diukur/g) || []).length;
  if (bd) (final ? errors : warnings).push(`${bd} metrik "belum diukur"`);
  // Anggaran per bab (peringatan).
  const order = Object.keys(BUDGET);
  const pagesOf = {};
  order.forEach((h, i) => {
    if (found[h] === undefined) return;
    const next = order.slice(i + 1).map((x) => found[x]).find((x) => x !== undefined);
    pagesOf[h] = (next === undefined ? n : next) - found[h];
    if (pagesOf[h] > BUDGET[h]) warnings.push(`anggaran ${h}: ${pagesOf[h]} hlm (anggaran ${BUDGET[h]})`);
  });
  return { errors: [...new Set(errors)], warnings: [...new Set(warnings)], pages: n, headingPages: found, chapterPages: pagesOf };
}

/** Nomor judul tabel dan gambar dari model naskah harus berurutan per bab (Tabel 2.1, 2.2, ...). */
export function captionNumbering(sections) {
  const warnings = [];
  const seq = { Tabel: {}, Gambar: {} };
  for (const s of sections) {
    for (const b of s.blocks) {
      let text = null;
      if (b.type === 'table' && b.caption) text = runsText(b.caption);
      if ((b.type === 'figure' || b.type === 'grid') && b.captionText) text = b.captionText;
      if (!text) continue;
      const m = text.match(/^(Tabel|Gambar) (\d+|L)\.(\d+)/);
      if (!m) {
        warnings.push(`judul tanpa nomor: "${text.slice(0, 40)}"`);
        continue;
      }
      const list = (seq[m[1]][m[2]] = seq[m[1]][m[2]] || []);
      list.push(Number(m[3]));
    }
  }
  for (const [kind, byCh] of Object.entries(seq)) {
    for (const [ch, ks] of Object.entries(byCh)) if (ks.some((k, i) => k !== i + 1)) warnings.push(`${kind} ${ch}.x tidak berurutan: ${ks.join(', ')}`);
  }
  return warnings;
}

function main() {
  const args = process.argv.slice(2);
  const identity = loadIdentity();
  const i = args.indexOf('--pdf');
  const pdf = path.resolve(i >= 0 ? args[i + 1] : path.join(outDir(FINAL_BASE), `${groupFileName(identity)}.pdf`));
  const final = args.includes('--final');
  if (!fs.existsSync(pdf)) {
    console.error(`check:report GAGAL: PDF tidak ada (${path.relative(REPO, pdf)}); jalankan npm run build:laporan`);
    process.exit(1);
  }
  const info = execFileSync('pdfinfo', [pdf], { encoding: 'utf8' });
  const producer = (info.match(/Producer:\s+(.*)/) || [])[1] || '';
  const byWord = /Word/i.test(producer);
  const maxPages = byWord ? 20 : 19;
  const text = execFileSync('pdftotext', ['-layout', pdf, '-'], { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 });
  const pages = text.split('\f').filter((p, idx, arr) => idx < arr.length - 1 || p.trim());
  const r = analyzePages(pages, { identity, maxPages, final });
  const model = assembleReport();
  r.warnings.push(...captionNumbering(model.sections));
  // "belum diukur" dihitung dari model naskah (di PDF kata bisa terpotong baris sel tabel).
  const modelText = model.sections.flatMap((sec) => sec.blocks.flatMap((b) => [b.runs, b.caption, ...(b.rows || []).flat(), ...(b.items || [])].filter(Boolean).map((x) => (Array.isArray(x) ? runsText(x) : '')))).join('\n');
  const unmeasured = (modelText.match(/belum diukur/g) || []).length;
  if (unmeasured && !r.warnings.some((w) => w.includes('belum diukur'))) (final ? r.errors : r.warnings).push(`${unmeasured} metrik "belum diukur"`);
  const size = fs.statSync(pdf).size;
  if (size > 5 * 1024 * 1024) r.errors.push(`PDF ${(size / 1024 / 1024).toFixed(2)} MB > 5 MB`);
  const sz = (info.match(/Page size:\s+([\d.]+) x ([\d.]+)/) || []).slice(1).map(Number);
  if (!(Math.abs(sz[0] - 595) < 2 && Math.abs(sz[1] - 842) < 2)) r.errors.push(`ukuran halaman bukan A4 (${sz.join(' x ')} pt)`);
  console.log(`check:report ${path.relative(REPO, pdf)}: ${r.pages} hlm (batas ${maxPages}, renderer: ${producer || 'tidak diketahui'}), ${(size / 1024 / 1024).toFixed(2)} MB`);
  console.log(`  halaman per bagian: ${Object.entries(r.chapterPages).map(([k, v]) => `${k.replace(/^BAB (\w+) .*/, 'BAB $1')}=${v}`).join(', ')}`);
  for (const w of r.warnings) console.log(`  PERINGATAN: ${w}`);
  for (const e of r.errors) console.log(`  GALAT: ${e}`);
  console.log(r.errors.length ? 'check:report GAGAL' : 'check:report LULUS');
  process.exit(r.errors.length ? 1 : 0);
}

if (import.meta.url === `file://${process.argv[1]}`) main();
