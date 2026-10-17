#!/usr/bin/env node
// build-laporan.mjs: naskah docs/laporan/bab*.md + lampiran.md + identitas -> DOCX (docx-js) dan PDF
// (Chrome headless lewat playwright-core, channel chrome) di docs/laporan/final/Tugas_Kelompok3_<Nama>.{docx,pdf}.
//
//   node build-laporan.mjs [--no-pdf] [--no-docx]
//
// PDF dirender dua kali: lintasan pertama mencari halaman setiap judul (pdftotext), lintasan kedua menulis
// nomor halaman ke Daftar Isi (Daftar Isi tetap satu halaman sehingga nomor tidak bergeser).
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { Packer } from 'docx';
import { estimatePageNumbersWith, layoutDocument } from 'docx/layout';
import { BUILD_DIR, FINAL_DIR as FINAL_BASE, LAPORAN, REPO, ensureDir, groupFileName, outDir } from './lib/common.mjs';
import { assembleReport, tocEntries } from './lib/report.mjs';
import { reportHtml, LAYOUT } from './lib/render-html.mjs';
import { buildDocument } from './lib/render-docx.mjs';
import { compressPng } from './lib/images.mjs';

const args = new Set(process.argv.slice(2));

function resolveLogo(identity) {
  const cand = identity.logo && !String(identity.logo).includes('[[') ? path.resolve(REPO, identity.logo) : path.join(LAPORAN, 'img', 'unipi.png');
  return fs.existsSync(cand) ? cand : null;
}

export function pdfPageTexts(pdf) {
  const txt = execFileSync('pdftotext', ['-layout', pdf, '-'], { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 });
  return txt.split('\f');
}

export function pdfPages(pdf) {
  const info = execFileSync('pdfinfo', [pdf], { encoding: 'utf8' });
  return Number(info.match(/Pages:\s+(\d+)/)[1]);
}

const norm = (s) => s.replace(/\s+/g, ' ').trim();

/** Halaman tempat setiap judul pertama kali muncul (setelah halaman Daftar Isi). */
export function findHeadingPages(pageTexts, entries, tocPage = 2) {
  const pages = {};
  let from = tocPage; // indeks 0-based halaman setelah Daftar Isi
  for (const e of entries) {
    const needle = norm(e.text);
    for (let i = from; i < pageTexts.length; i++) {
      const lines = pageTexts[i].split('\n').map(norm);
      if (lines.some((l) => l === needle || l.startsWith(needle + ' ') || l.endsWith(' ' + needle) || l === needle.toUpperCase())) {
        pages[e.text] = i + 1;
        from = i;
        break;
      }
    }
  }
  return pages;
}

async function renderPdf(html, outPdf) {
  const { chromium } = await import('playwright-core');
  const browser = await chromium.launch({ channel: 'chrome', headless: true });
  try {
    const page = await browser.newPage();
    const htmlPath = outPdf.replace(/\.pdf$/, '.html');
    fs.writeFileSync(htmlPath, html);
    await page.goto(`file://${htmlPath}`, { waitUntil: 'load' });
    await page.emulateMedia({ media: 'print' });
    await page.pdf({ path: outPdf, preferCSSPageSize: true, printBackground: true });
  } finally {
    await browser.close();
  }
}

async function main() {
  const t0 = Date.now();
  const report = assembleReport();
  const { identity, sections, warnings } = report;
  const name = groupFileName(identity);
  const FINAL_DIR = outDir(FINAL_BASE); // IDENTITAS=contoh -> final/identitas-contoh/
  ensureDir(FINAL_DIR);
  const imgDir = path.join(BUILD_DIR, 'img');
  const cache = new Map();
  const resolve = (src) => {
    if (!fs.existsSync(src)) return null;
    // Cuplikan layar -> JPEG (Chrome menyematkan DCT apa adanya); diagram tetap PNG 1.100 px (~200 dpi pada 14 cm).
    const shot = path.dirname(src) === path.join(LAPORAN, 'img') && path.basename(src) !== 'unipi.png';
    if (!cache.has(src)) cache.set(src, compressPng(src, imgDir, shot ? 1000 : 1100, { jpeg: shot }));
    return cache.get(src);
  };
  const logo = resolveLogo(identity);
  const logoSmall = logo ? compressPng(logo, imgDir, 500) : null;
  const toc = tocEntries(sections);
  const out = { name, docx: null, pdf: null, pdfPages: null, docxPagesEstimate: null, pdfBytes: null, warnings };

  if (!args.has('--no-docx')) {
    const docOpts = { identity, sections, logo: logoSmall, resolve, tablePt: LAYOUT.tablePt, title: name };
    let estimate = null;
    try {
      const layout = layoutDocument(buildDocument(docOpts));
      estimate = layout.pages.length + (layout.stoppedAt ? `+ (berhenti di ${layout.stoppedAt})` : '');
    } catch (e) {
      warnings.push(`layoutDocument gagal: ${e.message}`);
    }
    let doc;
    try {
      doc = buildDocument({ ...docOpts, pageNumbers: estimatePageNumbersWith({ guess: true }) });
    } catch (e) {
      warnings.push(`estimatePageNumbersWith gagal: ${e.message}`);
      doc = buildDocument(docOpts);
    }
    const buf = await Packer.toBuffer(doc);
    out.docx = path.join(FINAL_DIR, `${name}.docx`);
    fs.writeFileSync(out.docx, buf);
    out.docxPagesEstimate = estimate;
  }

  if (!args.has('--no-pdf')) {
    ensureDir(BUILD_DIR);
    const pass1 = path.join(BUILD_DIR, 'laporan-pass1.pdf');
    const assets = (abs) => `file://${resolve(abs) || abs}`;
    await renderPdf(reportHtml({ identity, sections, toc, pages: {}, logo: logoSmall, assets, title: name }), pass1);
    const pages = findHeadingPages(pdfPageTexts(pass1), toc);
    const missing = toc.filter((e) => !pages[e.text]).map((e) => e.text);
    if (missing.length) warnings.push(`Halaman judul tidak ditemukan untuk Daftar Isi: ${missing.join('; ')}`);
    out.pdf = path.join(FINAL_DIR, `${name}.pdf`);
    await renderPdf(reportHtml({ identity, sections, toc, pages, logo: logoSmall, assets, title: name }), out.pdf);
    fs.copyFileSync(out.pdf.replace(/\.pdf$/, '.html'), path.join(BUILD_DIR, 'laporan.html'));
    fs.rmSync(out.pdf.replace(/\.pdf$/, '.html'));
    out.pdfPages = pdfPages(out.pdf);
    out.pdfBytes = fs.statSync(out.pdf).size;
    out.headingPages = pages;
    fs.writeFileSync(path.join(BUILD_DIR, 'heading-pages.json'), JSON.stringify(pages, null, 2));
  }

  const rel = (p) => (p ? path.relative(REPO, p) : '-');
  console.log(`build:laporan (${((Date.now() - t0) / 1000).toFixed(1)} dtk) identitas=${identity._sumber}`);
  console.log(`  DOCX: ${rel(out.docx)}${out.docxPagesEstimate ? ` (estimasi layout docx: ${out.docxPagesEstimate} hlm)` : ''}`);
  if (out.pdf) console.log(`  PDF : ${rel(out.pdf)} (${out.pdfPages} hlm, ${(out.pdfBytes / 1024 / 1024).toFixed(2)} MB)`);
  for (const w of warnings) console.log(`  PERINGATAN: ${w}`);
  fs.writeFileSync(path.join(BUILD_DIR, 'build-laporan.json'), JSON.stringify({ ...out, at: new Date().toISOString() }, null, 2));
}

if (import.meta.url === `file://${process.argv[1]}`) {
  main().catch((e) => {
    console.error(`build:laporan GAGAL: ${e.stack || e.message}`);
    process.exit(1);
  });
}
