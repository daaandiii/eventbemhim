// common.mjs: jalur, pemuat data, dan substitusi placeholder bersama untuk alat dokumen.
// Angka di naskah hanya boleh datang dari {{m.*}} (metrics.json), {{c.*}} (constants.json), atau [@id].
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { parse as parseYaml } from 'yaml';

const here = path.dirname(fileURLToPath(import.meta.url));
export const TOOLS_DIR = path.resolve(here, '..');
export const REPO = path.resolve(TOOLS_DIR, '..', '..');
export const DOCS = path.join(REPO, 'docs');
export const LAPORAN = path.join(DOCS, 'laporan');
export const SLIDES = path.join(DOCS, 'slides');
export const FINAL_DIR = path.join(LAPORAN, 'final');
export const BUILD_DIR = path.join(LAPORAN, 'build');
export const SLIDES_FINAL_DIR = path.join(SLIDES, 'final');

/** Urutan berkas sumber laporan; Daftar Pustaka dibangkitkan dari referensi.json. */
export const CHAPTER_FILES = ['bab1.md', 'bab2.md', 'bab3.md', 'bab4.md', 'bab5.md'];
export const APPENDIX_FILE = 'lampiran.md';

export function readJson(p) {
  return JSON.parse(fs.readFileSync(p, 'utf8'));
}

export function readYaml(p) {
  return parseYaml(fs.readFileSync(p, 'utf8'));
}

/** IDENTITAS=contoh: paksa identitas contoh (versi placeholder) walau identitas.local.json ada. */
export function forceExampleIdentity() {
  return process.env.IDENTITAS === 'contoh';
}

/** Folder keluaran; versi placeholder (IDENTITAS=contoh) ditulis ke subfolder identitas-contoh/. */
export function outDir(base) {
  return forceExampleIdentity() ? path.join(base, 'identitas-contoh') : base;
}

/** Identitas cover: identitas.local.json (gitignored) bila ada, selain itu contoh placeholder. */
export function loadIdentity(dir = LAPORAN) {
  const local = path.join(dir, 'identitas.local.json');
  const example = path.join(dir, 'identitas.example.json');
  const src = !forceExampleIdentity() && fs.existsSync(local) ? local : example;
  const data = readJson(src);
  data._sumber = path.basename(src);
  data._placeholder = src === example;
  return data;
}

/** Nama kelompok aman untuk nama berkas: huruf/angka saja, spasi dihapus. */
export function groupFileName(identity) {
  const nomor = identity?.kelompok?.nomor ?? 3;
  const nama = identity?.kelompok?.nama;
  // nama kosong ("") = kelompok tanpa nama: cukup Tugas_Kelompok<N> (keputusan user 17-10).
  if (typeof nama === 'string' && nama.trim() === '') return `Tugas_Kelompok${nomor}`;
  const raw = (nama || 'NamaKelompok').trim();
  const clean = raw.replace(/\[\[.*?\]\]|\[|\]/g, '').replace(/[^A-Za-z0-9]+/g, '');
  return `Tugas_Kelompok${nomor}_${clean || 'NamaKelompok'}`;
}

/** Label kelompok di cover: "Kelompok N" atau "Kelompok N: Nama" bila nama diisi. */
export function groupLabel(identity) {
  const k = identity?.kelompok || {};
  const nama = typeof k.nama === 'string' ? k.nama.trim() : '';
  return nama ? `Kelompok ${k.nomor ?? ''}: ${nama}` : `Kelompok ${k.nomor ?? ''}`;
}

/** constants.json -> { key: value } (nilai bisa string/angka). */
export function loadConstants(p = path.join(LAPORAN, 'constants.json')) {
  const raw = readJson(p);
  const out = {};
  for (const [k, v] of Object.entries(raw)) {
    if (k.startsWith('_')) continue;
    out[k] = v && typeof v === 'object' && 'nilai' in v ? v.nilai : v;
  }
  return out;
}

export function loadConstantsRaw(p = path.join(LAPORAN, 'constants.json')) {
  return readJson(p);
}

/** metrics.json -> { key: value }. Nilai null berarti belum diukur. */
export function loadMetrics(p = path.join(LAPORAN, 'metrics.json')) {
  if (!fs.existsSync(p)) return {};
  const raw = readJson(p);
  return raw.m || {};
}

export function loadReferences(p = path.join(LAPORAN, 'referensi.json')) {
  const raw = readJson(p);
  const all = [...(raw.kandidat || []), ...(raw.cadangan || [])];
  const byId = new Map(all.map((r) => [r.id, r]));
  return { raw, byId };
}

/** Format angka gaya Indonesia: ribuan bertitik, desimal berkoma. */
export function formatValue(v) {
  if (typeof v === 'number') {
    if (Number.isInteger(v)) return v.toLocaleString('id-ID');
    return v.toLocaleString('id-ID', { minimumFractionDigits: 1, maximumFractionDigits: 1 });
  }
  return String(v);
}

export const UNMEASURED = 'belum diukur';

/**
 * Ganti {{m.*}} dan {{c.*}}. Kunci c tak dikenal = galat (salah ketik).
 * Kunci m bernilai null/tidak ada = "belum diukur" + peringatan.
 */
export function substitutePlaceholders(text, { constants = {}, metrics = {} } = {}, warnings = []) {
  return text.replace(/\{\{\s*([mc])\.([A-Za-z0-9_]+)\s*\}\}/g, (all, ns, key) => {
    if (ns === 'c') {
      if (!(key in constants)) throw new Error(`Kunci constants tidak dikenal: c.${key}`);
      return formatValue(constants[key]);
    }
    const v = metrics[key];
    if (v === null || v === undefined) {
      warnings.push(`m.${key} belum diukur`);
      return UNMEASURED;
    }
    return formatValue(v);
  });
}

/** Kumpulkan id sitasi [@id] sesuai urutan kemunculan pertama. */
export function collectCitationOrder(texts) {
  const order = [];
  const re = /\[@([A-Za-z0-9_.-]+)\]/g;
  for (const t of texts) {
    for (const m of t.matchAll(re)) if (!order.includes(m[1])) order.push(m[1]);
  }
  return order;
}

/** Ganti [@a] [@b] menjadi [1], [2] (IEEE). Sitasi berderet digabung dengan koma. */
export function replaceCitations(text, order) {
  return text.replace(/\[@([A-Za-z0-9_.-]+)\](?:\s*\[@([A-Za-z0-9_.-]+)\])*/g, (group) => {
    const ids = [...group.matchAll(/\[@([A-Za-z0-9_.-]+)\]/g)].map((m) => m[1]);
    return ids
      .map((id) => {
        const n = order.indexOf(id);
        if (n < 0) throw new Error(`Sitasi tanpa entri: ${id}`);
        return `[${n + 1}]`;
      })
      .join(', ');
  });
}

const BULAN = ['Jan.', 'Feb.', 'Mar.', 'Apr.', 'Mei', 'Jun.', 'Jul.', 'Agu.', 'Sep.', 'Okt.', 'Nov.', 'Des.'];

export function formatAccessDate(iso) {
  if (!iso) return '';
  const [y, m, d] = iso.split('-').map(Number);
  return `${d} ${BULAN[m - 1]} ${y}`;
}

/** Entri IEEE (teks polos dengan penanda *miring* gaya Markdown untuk judul karya mandiri). */
export function ieeeEntry(ref) {
  const author = ref.penulis || 'Anonim';
  const year = ref.tahun ?? 't.t.';
  const access = ref.diakses ? `Diakses: ${formatAccessDate(ref.diakses)}.` : '';
  switch (ref.jenis) {
    case 'peraturan':
      return `${author}, *${ref.judul}*. ${ref.penerbit}, ${year}. [Daring]. Tersedia: ${ref.url}. ${access}`.trim();
    case 'standar':
      return `${author}, *${ref.judul}*${ref.nomor ? `, ${ref.nomor}` : ''}. ${ref.penerbit}, ${year}.${ref.doi ? ` doi: ${ref.doi}.` : ''} [Daring]. Tersedia: ${ref.url}. ${access}`.trim();
    case 'materi_kuliah':
      return `${author}, "${ref.judul}," ${ref.penerbit}, ${year}.`;
    default:
      return `${author}, "${ref.judul}," ${ref.penerbit}, ${year}. [Daring]. Tersedia: ${ref.url}. ${access}`.trim();
  }
}

/** Baca berkas bab sesuai urutan. */
export function loadChapterSources(dir = LAPORAN) {
  return CHAPTER_FILES.map((f) => ({ file: f, text: fs.readFileSync(path.join(dir, f), 'utf8') }));
}

export function stripHtmlComments(md) {
  return md.replace(/<!--(?!\s*(GAMBAR|GEN:))[\s\S]*?-->\n?/g, '');
}

/** Operasi OpenAPI (core + absensi). */
export function loadOpenApiOps() {
  const specs = [
    { sistem: 'Inti', file: path.join(REPO, 'backend/api/openapi.yaml') },
    { sistem: 'Absensi', file: path.join(REPO, 'absensi/api/openapi.yaml') },
  ];
  const ops = [];
  for (const s of specs) {
    if (!fs.existsSync(s.file)) continue;
    const d = readYaml(s.file);
    for (const [p, item] of Object.entries(d.paths || {})) {
      for (const [method, op] of Object.entries(item || {})) {
        if (!['get', 'post', 'put', 'patch', 'delete'].includes(method)) continue;
        ops.push({
          sistem: s.sistem,
          method: method.toUpperCase(),
          path: p,
          authz: op['x-authz'] || '-',
          summary: op.summary || op.operationId || '',
          operationId: op.operationId || '',
          report: op['x-report'] === true,
        });
      }
    }
  }
  return ops;
}

export function ensureDir(p) {
  fs.mkdirSync(p, { recursive: true });
}
