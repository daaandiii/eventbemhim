#!/usr/bin/env node
// build-slides.mjs: docs/slides/outline.json -> PPTX 16:9 (pptxgenjs 4.0.1) di
// docs/slides/final/Tugas_Kelompok3_<Nama>.pptx. Aturan PLAN.md §10.6: 15 slide, Calibri, aksen 0A6370,
// <= 30 kata per slide (judul + poin), PNG sama dengan laporan, notes berisi nama pembicara + naskah,
// nomor slide, tanpa slide tersembunyi.
import fs from 'node:fs';
import path from 'node:path';
import PptxGenJS from 'pptxgenjs';
import { BUILD_DIR, REPO, SLIDES, SLIDES_FINAL_DIR, ensureDir, groupFileName, loadConstants, loadIdentity, loadMetrics, outDir, readJson, substitutePlaceholders } from './lib/common.mjs';
import { substituteIdentity, assembleReport } from './lib/report.mjs';
import { compressPng, pngSize } from './lib/images.mjs';

export const ACCENT = '0A6370';
const FONT = 'Calibri';
const W = 10;
const H = 5.625;
export const MAX_WORDS = 30;

export function countWords(texts) {
  return texts
    .join(' ')
    .replace(/\{\{[^}]+\}\}/g, 'X')
    .split(/\s+/)
    .filter((w) => /[\p{L}\p{N}]/u.test(w)).length;
}

/** Ganti placeholder dan sitasi (nomor sama dengan Daftar Pustaka laporan). */
export function makeResolver({ identity, constants, metrics, citationOrder }, warnings) {
  return (text) => {
    let s = substituteIdentity(String(text), identity);
    s = substitutePlaceholders(s, { constants, metrics }, warnings);
    s = s.replace(/\[@([A-Za-z0-9_.-]+)\]/g, (all, id) => {
      const n = citationOrder.indexOf(id);
      return n >= 0 ? `[${n + 1}]` : `[${id}]`;
    });
    return s;
  };
}

function fitImage(file, box) {
  const { width, height } = pngSize(file);
  const scale = Math.min(box.w / width, box.h / height);
  const w = width * scale;
  const h = height * scale;
  return { x: box.x + (box.w - w) / 2, y: box.y + (box.h - h) / 2, w, h };
}

export function validateOutline(outline) {
  const errors = [];
  const slides = outline.slides || [];
  if (slides.length !== 15) errors.push(`jumlah slide ${slides.length} (wajib 15)`);
  slides.forEach((s, i) => {
    if (s.no !== i + 1) errors.push(`nomor slide ${s.no} tidak berurutan (posisi ${i + 1})`);
    const words = countWords([s.judul, ...(s.poin || [])]);
    if (words > MAX_WORDS) errors.push(`slide ${s.no}: ${words} kata (> ${MAX_WORDS})`);
    if (!s.pembicara) errors.push(`slide ${s.no}: tanpa pembicara`);
    if (!s.notes) errors.push(`slide ${s.no}: tanpa notes`);
    if (s.hidden) errors.push(`slide ${s.no}: slide tersembunyi tidak boleh`);
    const all = [s.judul, ...(s.poin || []), s.notes || ''].join(' ');
    if (/[—·]/.test(all)) errors.push(`slide ${s.no}: memuat tanda pisah panjang atau titik tengah`);
  });
  const total = slides.reduce((a, s) => a + (s.durasi_detik || 0), 0);
  if (total > 840) errors.push(`durasi total ${total} detik (> 840)`);
  return { errors, total };
}

async function main() {
  const outline = readJson(path.join(SLIDES, 'outline.json'));
  const { errors, total } = validateOutline(outline);
  if (errors.length) {
    for (const e of errors) console.error(`  GALAT: ${e}`);
    throw new Error('outline.json tidak memenuhi aturan slide');
  }
  const identity = loadIdentity();
  const warnings = [];
  const report = assembleReport();
  const resolve = makeResolver({ identity, constants: loadConstants(), metrics: loadMetrics(), citationOrder: report.citationOrder }, warnings);
  const imgDir = path.join(BUILD_DIR, 'img');
  const pptx = new PptxGenJS();
  pptx.layout = 'LAYOUT_16x9';
  pptx.title = `${groupFileName(identity)}`;
  pptx.company = `Kelompok ${identity.kelompok?.nomor ?? ''}`;
  pptx.theme = { headFontFace: FONT, bodyFontFace: FONT };
  pptx.defineSlideMaster({
    title: 'ISI',
    background: { color: 'FFFFFF' },
    objects: [
      { rect: { x: 0, y: 0, w: W, h: 0.12, fill: { color: ACCENT } } },
      { rect: { x: 0, y: H - 0.05, w: W, h: 0.05, fill: { color: ACCENT } } },
    ],
    slideNumber: { x: W - 0.8, y: H - 0.42, w: 0.5, h: 0.3, fontFace: FONT, fontSize: 11, color: '555555', align: 'right' },
  });
  const missing = [];
  for (const s of outline.slides) {
    const slide = pptx.addSlide({ masterName: 'ISI' });
    const title = resolve(s.judul);
    const points = (s.poin || []).map(resolve);
    const imgRel = s.gambar && /\.(png)$/i.test(s.gambar) ? s.gambar : null;
    const imgAbs = imgRel ? path.join(REPO, imgRel) : null;
    const hasImg = imgAbs && fs.existsSync(imgAbs);
    if (imgRel && !hasImg) missing.push(imgRel);
    if (s.no === 1) {
      slide.addText(title, { x: 0.6, y: 0.9, w: 6.2, h: 1.6, fontFace: FONT, fontSize: 30, bold: true, color: ACCENT, valign: 'top' });
      slide.addText(points.map((p) => ({ text: p, options: { breakLine: true } })), { x: 0.6, y: 2.7, w: 6.2, h: 1.2, fontFace: FONT, fontSize: 18, color: '333333', valign: 'top' });
      if (hasImg) slide.addImage({ path: compressPng(imgAbs, imgDir, 500), ...fitImage(imgAbs, { x: 7.1, y: 1.0, w: 2.4, h: 2.4 }) });
    } else {
      const textW = hasImg || imgRel ? 4.7 : 8.8;
      slide.addText(title, { x: 0.5, y: 0.3, w: 9, h: 0.7, fontFace: FONT, fontSize: 26, bold: true, color: ACCENT, valign: 'middle' });
      slide.addText(
        points.map((p) => ({ text: p, options: { bullet: { indent: 18 }, breakLine: true, paraSpaceAfter: 8 } })),
        { x: 0.5, y: 1.15, w: textW, h: 3.9, fontFace: FONT, fontSize: 18, color: '222222', valign: 'top' },
      );
      const box = { x: 5.4, y: 1.1, w: 4.2, h: 4.0 };
      if (hasImg) {
        const src = compressPng(imgAbs, imgDir, 1200);
        slide.addImage({ path: src, ...fitImage(src, box) });
      } else if (imgRel) {
        slide.addShape(pptx.ShapeType.rect, { ...box, line: { color: '999999', dashType: 'dash', width: 1 }, fill: { color: 'F4F6F7' } });
        slide.addText(`Gambar belum tersedia:\n${path.basename(imgRel)}`, { ...box, fontFace: FONT, fontSize: 12, color: '666666', align: 'center', valign: 'middle' });
      }
    }
    slide.addNotes(`Pembicara (usulan): ${s.pembicara}. Durasi: ${s.durasi_detik} detik. Bab: ${s.bab}.\n${resolve(s.notes)}`);
  }
  const finalDir = outDir(SLIDES_FINAL_DIR); // IDENTITAS=contoh -> final/identitas-contoh/
  ensureDir(finalDir);
  const out = path.join(finalDir, `${groupFileName(identity)}.pptx`);
  await pptx.writeFile({ fileName: out });
  const size = fs.statSync(out).size;
  console.log(`build:slides: ${path.relative(REPO, out)} (${outline.slides.length} slide, ${(size / 1024 / 1024).toFixed(2)} MB, durasi ${total} detik) identitas=${identity._sumber}`);
  for (const m of missing) console.log(`  PERINGATAN: gambar belum ada: ${m}`);
  for (const w of [...new Set(warnings)]) console.log(`  PERINGATAN: ${w}`);
  if (size > 15 * 1024 * 1024) throw new Error('PPTX > 15 MB');
}

if (import.meta.url === `file://${process.argv[1]}`) {
  main().catch((e) => {
    console.error(`build:slides GAGAL: ${e.message}`);
    process.exit(1);
  });
}
