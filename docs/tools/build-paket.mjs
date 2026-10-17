#!/usr/bin/env node
// build-paket.mjs: docs/slides/outline.json + docs/slides/QA.md -> docs/slides/timing.md dan
// docs/slides/paket-anggota/<Nama>.md (PLAN.md §10.6). Pembagian pembicara berstatus USULAN pembagian
// presentasi, bukan klaim siapa menulis kode atau teks. Angka {{m.*}}/{{c.*}}/{{i.*}} diganti nilai dari
// metrics.json, constants.json, dan identitas, sama seperti build-slides.
//
//   node build-paket.mjs
import fs from 'node:fs';
import path from 'node:path';
import { REPO, SLIDES, ensureDir, loadConstants, loadIdentity, loadMetrics, readJson } from './lib/common.mjs';
import { assembleReport } from './lib/report.mjs';
import { makeResolver, validateOutline } from './build-slides.mjs';

/** "m:ss" dari detik. */
export function mmss(sec) {
  return `${Math.floor(sec / 60)}:${String(sec % 60).padStart(2, '0')}`;
}

/** Pertanyaan QA.md: { no, teks, pemilik, pendukung[], isi[] } dari pola **Qn. teks** (Pemilik, didukung X). */
export function parseQA(md) {
  const out = [];
  let cur = null;
  for (const line of md.split('\n')) {
    const q = line.match(/^\*\*Q(\d+)\.\s*(.+?)\*\*\s*\(([^)]*)\)\s*$/);
    if (q) {
      const [pemilik, ...rest] = q[3].split(',').map((s) => s.trim());
      const pendukung = rest.map((s) => s.replace(/^didukung\s+/i, '').trim()).filter(Boolean);
      cur = { no: Number(q[1]), teks: q[2].trim(), pemilik, pendukung, isi: [] };
      out.push(cur);
      continue;
    }
    if (/^#{1,6}\s/.test(line)) cur = null;
    else if (cur && /^\s*- /.test(line)) cur.isi.push(line.replace(/^\s*- /, '').trim());
  }
  return out;
}

export function timingTable(slides) {
  let t = 0;
  const rows = slides.map((s) => {
    t += s.durasi_detik || 0;
    return `| ${s.no} | ${s.judul} | ${s.pembicara} | ${s.durasi_detik} | ${mmss(t)} | ${s.bab} |`;
  });
  return ['| Slide | Judul | Pembicara (usulan) | Durasi (detik) | Kumulatif | Bab |', '|---|---|---|---|---|---|', ...rows].join('\n');
}

function main() {
  const outline = readJson(path.join(SLIDES, 'outline.json'));
  const { errors, total } = validateOutline(outline);
  if (errors.length) throw new Error(`outline.json tidak memenuhi aturan slide: ${errors.join('; ')}`);
  const warnings = [];
  const report = assembleReport();
  const resolve = makeResolver({ identity: loadIdentity(), constants: loadConstants(), metrics: loadMetrics(), citationOrder: report.citationOrder }, warnings);
  const slides = outline.slides.map((s) => ({ ...s, judul: resolve(s.judul), poin: (s.poin || []).map(resolve), notes: resolve(s.notes || '') }));
  const qa = parseQA(fs.readFileSync(path.join(SLIDES, 'QA.md'), 'utf8')).map((q) => ({ ...q, teks: resolve(q.teks), isi: q.isi.map(resolve) }));
  const cadangan = outline._meta?.cadangan_detik ?? 0;
  const header = 'Dibangkitkan `docs/tools/build-paket.mjs` dari `docs/slides/outline.json` dan `docs/slides/QA.md`; jangan disunting manual. Pembagian pembicara berstatus USULAN pembagian presentasi, bukan klaim siapa menulis kode atau teks.';

  const timing = [
    '# Jadwal Waktu Presentasi Kelompok 3',
    '',
    header,
    '',
    `Total ${total} detik (${mmss(total)}) ditambah cadangan ${cadangan} detik (${mmss(total + cadangan)}). Video demo diputar di slide 11 sebagai berkas MP4 terpisah dari PPTX.`,
    '',
    timingTable(slides),
    '',
  ].join('\n');
  fs.writeFileSync(path.join(SLIDES, 'timing.md'), timing);

  const dir = path.join(SLIDES, 'paket-anggota');
  ensureDir(dir);
  const names = [...new Set(slides.map((s) => s.pembicara))];
  for (const name of names) {
    const own = slides.filter((s) => s.pembicara === name);
    const dur = own.reduce((a, s) => a + (s.durasi_detik || 0), 0);
    const utama = qa.filter((q) => q.pemilik === name);
    const dukung = qa.filter((q) => q.pendukung.includes(name));
    const lines = [`# Paket Presentasi: ${name} (USULAN)`, '', header, '', `Slide ${own.map((s) => s.no).join(', ')}; durasi ${dur} detik (${mmss(dur)}).`, ''];
    for (const s of own) {
      lines.push(`## Slide ${s.no}: ${s.judul}`, '', `Durasi ${s.durasi_detik} detik; bab ${s.bab}.`, '');
      for (const p of s.poin) lines.push(`- ${p}`);
      lines.push('', `Naskah: ${s.notes.replace(new RegExp(`^${name}:\\s*`), '')}`, '');
    }
    lines.push('## Tanya jawab', '');
    if (!utama.length && !dukung.length) lines.push('Tidak ada pertanyaan berpemilik; siap untuk pertanyaan umum (lihat `QA.md`).', '');
    for (const q of utama) {
      lines.push(`**Q${q.no}. ${q.teks}** (pemilik)`, '');
      for (const b of q.isi) lines.push(`- ${b}`);
      lines.push('');
    }
    if (dukung.length) lines.push(`Pendukung untuk: ${dukung.map((q) => `Q${q.no} (pemilik ${q.pemilik})`).join(', ')}.`, '');
    lines.push('## Cek sebelum tampil', '', '- Baca label wajib: Tripay "transaksi sandbox nyata + callback ditandatangani tripaysim"; Google "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi".', '- Angka hanya dari slide (sumber `metrics.json`); jangan menyebut angka lain.', '- Jangan menampilkan sandi, token, isi `.env`, atau alamat surel asli di layar.', '');
    fs.writeFileSync(path.join(dir, `${name}.md`), lines.join('\n'));
  }
  console.log(`build:paket: ${path.relative(REPO, path.join(SLIDES, 'timing.md'))} + ${names.length} paket di ${path.relative(REPO, dir)} (durasi ${total} detik, ${qa.length} pertanyaan)`);
  for (const w of [...new Set(warnings)]) console.log(`  PERINGATAN: ${w}`);
}

if (import.meta.url === `file://${process.argv[1]}`) main();
