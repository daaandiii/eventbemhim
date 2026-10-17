// report.mjs: rakit naskah laporan (substitusi, tabel GEN, sitasi IEEE) menjadi model blok per bagian.
import fs from 'node:fs';
import path from 'node:path';
import {
  LAPORAN, CHAPTER_FILES, APPENDIX_FILE, loadIdentity, loadConstants, loadMetrics, loadReferences,
  substitutePlaceholders, collectCitationOrder, replaceCitations, ieeeEntry, stripHtmlComments, loadOpenApiOps,
} from './common.mjs';
import { expandGenerated, loadClaims, loadRisks } from './generate.mjs';
import { toBlocks } from './markdown.mjs';

function getPath(obj, dotted) {
  return dotted.split('.').reduce((o, k) => (o && typeof o === 'object' ? o[k] : undefined), obj);
}

export function substituteIdentity(text, identity) {
  return text.replace(/\{\{\s*i\.([A-Za-z0-9_.]+)\s*\}\}/g, (all, key) => {
    const v = getPath(identity, key);
    if (v === undefined) throw new Error(`Kunci identitas tidak dikenal: i.${key}`);
    return String(v);
  });
}

/** Siapkan teks satu berkas: buang komentar, substitusi, bangkitkan tabel. */
export function prepareSource(md, ctx, warnings) {
  let s = stripHtmlComments(md);
  s = substituteIdentity(s, ctx.identity);
  s = expandGenerated(s, ctx);
  s = substitutePlaceholders(s, { constants: ctx.constants, metrics: ctx.metrics }, warnings);
  return s;
}

export function loadContext(dir = LAPORAN) {
  return {
    identity: loadIdentity(dir),
    constants: loadConstants(path.join(dir, 'constants.json')),
    metrics: loadMetrics(path.join(dir, 'metrics.json')),
    refs: loadReferences(path.join(dir, 'referensi.json')),
    claims: loadClaims(path.join(dir, 'klaim.yaml')),
    risks: loadRisks(path.join(dir, 'risiko.yaml')),
    ops: loadOpenApiOps(),
  };
}

/**
 * Hasil: { identity, sections: [{ file, blocks }], citationOrder, bibliography, warnings }.
 * Urutan bagian: bab1..bab5, DAFTAR PUSTAKA (dibangkitkan), LAMPIRAN.
 */
export function assembleReport({ dir = LAPORAN, ctx = loadContext(dir) } = {}) {
  const warnings = [];
  const files = [...CHAPTER_FILES, APPENDIX_FILE];
  const prepared = files.map((f) => ({ file: f, text: prepareSource(fs.readFileSync(path.join(dir, f), 'utf8'), ctx, warnings) }));
  const order = collectCitationOrder(prepared.map((p) => p.text));
  for (const id of order) if (!ctx.refs.byId.has(id)) throw new Error(`Sitasi [@${id}] tidak ada di referensi.json`);
  if (order.length > 12) warnings.push(`Daftar Pustaka ${order.length} entri (maksimal 12)`);
  const bibliography = order.map((id, i) => ({ n: i + 1, id, text: ieeeEntry(ctx.refs.byId.get(id)) }));
  const sections = prepared.map((p) => ({ file: p.file, blocks: toBlocks(replaceCitations(p.text, order)) }));
  const bibMd = ['# DAFTAR PUSTAKA', '', ...bibliography.map((b) => `[${b.n}] ${b.text}`).flatMap((l) => [l, ''])].join('\n');
  const bibBlocks = toBlocks(bibMd).map((b) => (b.type === 'paragraph' ? { ...b, type: 'bibentry' } : b));
  sections.splice(CHAPTER_FILES.length, 0, { file: 'daftar-pustaka', blocks: bibBlocks });
  const unique = [...new Set(warnings)];
  return { identity: ctx.identity, ctx, sections, citationOrder: order, bibliography, warnings: unique };
}

/** Judul level 1-2 untuk Daftar Isi. */
export function tocEntries(sections) {
  const out = [];
  for (const s of sections) for (const b of s.blocks) if (b.type === 'heading' && b.level <= 2) out.push({ level: b.level, text: b.text });
  return out;
}
