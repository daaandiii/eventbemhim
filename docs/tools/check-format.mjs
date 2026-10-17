#!/usr/bin/env node
// check-format.mjs: format DOCX dan PDF laporan (PLAN.md §10.8, format dosen).
//   node check-format.mjs [--docx <berkas>] [--pdf <berkas>]
// DOCX: A4 11906x16838 twip; margin kiri 2268, kanan/atas/bawah 1701; TNR size 24; line 360; heading TNR 12
// bold hitam keepNext/keepLines; H1 rata tengah + pageBreakBefore; baris tabel cantSplit; Daftar Isi level 1-2.
// PDF: A4, font Times New Roman tertanam (Courier New hanya untuk kode).
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { FINAL_DIR as FINAL_BASE, REPO, groupFileName, loadIdentity, outDir } from './lib/common.mjs';

function unzipEntry(file, entry) {
  return execFileSync('unzip', ['-p', file, entry], { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 });
}

/** Pemeriksaan murni atas XML document.xml dan styles.xml. */
export function checkDocxXml(documentXml, stylesXml) {
  const errors = [];
  const pgSz = [...documentXml.matchAll(/<w:pgSz [^>]*w:w="(\d+)"[^>]*w:h="(\d+)"/g)];
  if (!pgSz.length) errors.push('pgSz tidak ada');
  for (const m of pgSz) if (m[1] !== '11906' || m[2] !== '16838') errors.push(`ukuran halaman ${m[1]}x${m[2]} (wajib 11906x16838)`);
  const mars = [...documentXml.matchAll(/<w:pgMar ([^>]*)\/>/g)];
  if (!mars.length) errors.push('pgMar tidak ada');
  for (const m of mars) {
    const a = Object.fromEntries([...m[1].matchAll(/w:(\w+)="(-?\d+)"/g)].map((x) => [x[1], x[2]]));
    if (a.left !== '2268' || a.right !== '1701' || a.top !== '1701' || a.bottom !== '1701') errors.push(`margin ${JSON.stringify(a)} (wajib kiri 2268, kanan/atas/bawah 1701)`);
  }
  const defaults = (stylesXml.match(/<w:docDefaults>[\s\S]*?<\/w:docDefaults>/) || [''])[0];
  if (!/w:ascii="Times New Roman"/.test(defaults)) errors.push('font bawaan bukan Times New Roman');
  if (!/<w:sz w:val="24"\/>/.test(defaults)) errors.push('ukuran huruf bawaan bukan 12 pt (size 24)');
  if (!/w:line="360"/.test(defaults)) errors.push('spasi bawaan bukan 1,5 (line 360)');
  for (let lv = 1; lv <= 3; lv++) {
    const st = (stylesXml.match(new RegExp(`<w:style [^>]*w:styleId="Heading${lv}"[\\s\\S]*?</w:style>`)) || [''])[0];
    if (!st) {
      errors.push(`gaya Heading${lv} tidak ada`);
      continue;
    }
    if (!/w:ascii="Times New Roman"/.test(st)) errors.push(`Heading${lv} bukan Times New Roman`);
    if (!/<w:b\/>|<w:b w:val="true"\/>/.test(st)) errors.push(`Heading${lv} tidak tebal`);
    if (!/<w:sz w:val="24"\/>/.test(st)) errors.push(`Heading${lv} bukan 12 pt`);
    if (!/<w:color w:val="000000"\/>/.test(st)) errors.push(`Heading${lv} bukan hitam`);
    if (!/<w:keepNext\/>/.test(st) || !/<w:keepLines\/>/.test(st)) errors.push(`Heading${lv} tanpa keepNext/keepLines`);
    if (lv === 1 && (!/<w:jc w:val="center"\/>/.test(st) || !/<w:pageBreakBefore\/>/.test(st))) errors.push('Heading1 tidak rata tengah atau tanpa pageBreakBefore');
  }
  const rows = (documentXml.match(/<w:tr[ >]/g) || []).length;
  const cant = (documentXml.match(/<w:cantSplit\/>/g) || []).length;
  if (rows && cant < rows * 0.5) errors.push(`hanya ${cant} dari ${rows} baris tabel bertanda cantSplit`);
  if (!/TOC[^<]*\\o (?:&quot;|")1-2(?:&quot;|")/.test(documentXml)) errors.push('Daftar Isi (TOC \\o "1-2") tidak ada');
  else if (!/PAGEREF _Toc\d+ \\h[\s\S]{0,400}?<w:t[^>]*>\d+<\/w:t>/.test(documentXml)) errors.push('Daftar Isi tanpa nomor halaman');
  if (!/w:firstLine="709"/.test(documentXml)) errors.push('indentasi baris pertama 1,25 cm (709) tidak ditemukan');
  return errors;
}

export function checkPdfFonts(pdffontsOut) {
  const errors = [];
  const names = pdffontsOut.split('\n').slice(2).map((l) => l.trim().split(/\s+/)[0]).filter(Boolean);
  if (!names.some((n) => /TimesNewRoman/.test(n))) errors.push('font Times New Roman tidak tertanam di PDF');
  const other = names.filter((n) => !/TimesNewRoman|CourierNew/.test(n));
  if (other.length) errors.push(`font lain di PDF: ${[...new Set(other)].join(', ')}`);
  return errors;
}

function main() {
  const args = process.argv.slice(2);
  const name = groupFileName(loadIdentity());
  const get = (f, d) => (args.includes(f) ? path.resolve(args[args.indexOf(f) + 1]) : d);
  const docx = get('--docx', path.join(outDir(FINAL_BASE), `${name}.docx`));
  const pdf = get('--pdf', path.join(outDir(FINAL_BASE), `${name}.pdf`));
  const errors = [];
  if (fs.existsSync(docx)) errors.push(...checkDocxXml(unzipEntry(docx, 'word/document.xml'), unzipEntry(docx, 'word/styles.xml')).map((e) => `DOCX: ${e}`));
  else errors.push(`DOCX tidak ada: ${path.relative(REPO, docx)}`);
  if (fs.existsSync(pdf)) {
    const info = execFileSync('pdfinfo', [pdf], { encoding: 'utf8' });
    if (!/\(A4\)/.test(info)) errors.push('PDF: ukuran halaman bukan A4');
    errors.push(...checkPdfFonts(execFileSync('pdffonts', [pdf], { encoding: 'utf8' })).map((e) => `PDF: ${e}`));
  } else errors.push(`PDF tidak ada: ${path.relative(REPO, pdf)}`);
  for (const e of errors) console.log(`  GALAT: ${e}`);
  console.log(`check:format ${path.relative(REPO, docx)} + PDF: ${errors.length ? 'GAGAL' : 'LULUS'}`);
  process.exit(errors.length ? 1 : 0);
}

if (import.meta.url === `file://${process.argv[1]}`) main();
