#!/usr/bin/env node
/**
 * Anggaran JS awal rute publik (BL-82).
 *
 * Menghitung ukuran gzip semua JS yang dimuat index.html sebelum rute apa pun dirender, yaitu
 * <script type="module" src> dan <link rel="modulepreload" href>, ditambah impor statis turunannya
 * bila ada yang tidak dipreload. Chunk lazy (auth, dokumen, /app, panel, admin) tidak dihitung
 * karena hanya dimuat di rutenya. Gzip memakai level bawaan zlib Node (6) dan satuan KiB (1024
 * byte); angkanya bisa sedikit berbeda dari kolom "gzip" `vite build` yang memakai kB (1000 byte)
 * dan kompresor lain.
 *
 * Pemakaian (dari web/):
 *   npm run build && npm run check:bundle
 *   node scripts/check-bundle.mjs [--dist <dir>] [--budget-kib <angka>]
 *
 * Kode keluar: 0 sesuai anggaran, 1 melewati anggaran, 2 dist atau argumen tidak valid.
 */
import { existsSync, readFileSync } from "node:fs";
import { dirname, isAbsolute, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { gzipSync } from "node:zlib";

/**
 * Anggaran = JS awal terukur ditambah 10%, dibulatkan ke atas. Riwayat: 183,4 KiB setelah
 * lazy-load halaman auth dan dokumen (fase 2a, anggaran 202); 181,4 KiB setelah dialog daftar
 * event dan pembuat gambar tiket dipisah menjadi chunk lazy (fase 2b publik, 2026-10-17, anggaran
 * 200). Target 150 KiB belum tercapai; alasan dan langkah berikutnya dicatat di
 * docs/decisions/web-2a-rute.md dan docs/decisions/web-2b-publik.md. Turunkan angka ini setiap
 * kali bundle awal mengecil.
 */
const BUDGET_KIB = 200;

const webDir = resolve(dirname(fileURLToPath(import.meta.url)), "..");

function fail(message) {
  console.error(`check-bundle: ${message}`);
  process.exit(2);
}

function parseArgs(argv) {
  const opts = { dist: join(webDir, "dist"), budgetKib: BUDGET_KIB };
  for (let i = 0; i < argv.length; i++) {
    const eq = argv[i].indexOf("=");
    const flag = eq >= 0 ? argv[i].slice(0, eq) : argv[i];
    const inline = eq >= 0 ? argv[i].slice(eq + 1) : undefined;
    const value = inline ?? argv[i + 1];
    if (flag === "--dist" || flag === "--budget-kib") {
      if (value === undefined) fail(`${flag} butuh nilai`);
      if (inline === undefined) i++;
      if (flag === "--dist") opts.dist = isAbsolute(value) ? value : resolve(process.cwd(), value);
      else {
        opts.budgetKib = Number(value);
        if (!Number.isFinite(opts.budgetKib) || opts.budgetKib <= 0)
          fail("--budget-kib tidak valid");
      }
    } else if (flag === "--help" || flag === "-h") {
      console.log("node scripts/check-bundle.mjs [--dist <dir>] [--budget-kib <angka>]");
      process.exit(0);
    } else {
      fail(`argumen tidak dikenal: ${argv[i]}`);
    }
  }
  return opts;
}

/** Atribut sebuah tag HTML sebagai objek (nama huruf kecil). */
function attributes(tag) {
  const attrs = {};
  for (const m of tag.matchAll(
    /([^\s"'<>/=]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+)))?/g,
  )) {
    attrs[m[1].toLowerCase()] = m[2] ?? m[3] ?? m[4] ?? "";
  }
  return attrs;
}

/** URL lokal di index.html (mis. /assets/x.js) menjadi path berkas di dist; URL luar diabaikan. */
function distPath(dist, url) {
  if (/^[a-z][a-z0-9+.-]*:|^\/\//i.test(url)) return null;
  const clean = url.split(/[?#]/, 1)[0];
  return join(dist, clean.startsWith("/") ? clean.slice(1) : clean);
}

/** Impor statis relatif sebuah chunk ESM (bukan import() dinamis). */
function staticImports(file, code) {
  const found = [];
  const pattern =
    /(?:^|[;\s}])(?:import|export)\s*(?:[\w$*\s{},]*?\s*from\s*)?["'](\.{1,2}\/[^"']+?\.m?js)["']/g;
  for (const m of code.matchAll(pattern)) found.push(resolve(dirname(file), m[1]));
  return found;
}

function kib(bytes) {
  return (bytes / 1024).toFixed(2);
}

const { dist, budgetKib } = parseArgs(process.argv.slice(2));
const indexFile = join(dist, "index.html");
if (!existsSync(indexFile))
  fail(`${relative(process.cwd(), indexFile)} tidak ada. Jalankan npm run build dulu.`);

const html = readFileSync(indexFile, "utf8");
const roots = [];
const styles = [];
for (const [tag] of html.matchAll(/<(?:script|link)\b[^>]*>/gi)) {
  const a = attributes(tag.replace(/^<\w+|\/?>$/g, ""));
  if (tag.toLowerCase().startsWith("<script") && a.type === "module" && a.src) {
    roots.push(distPath(dist, a.src));
  } else if (a.rel === "modulepreload" && a.href) {
    roots.push(distPath(dist, a.href));
  } else if (a.rel === "stylesheet" && a.href) {
    styles.push(distPath(dist, a.href));
  }
}
if (roots.filter(Boolean).length === 0) fail('tidak ada <script type="module"> di index.html');

// Telusuri impor statis agar chunk awal yang tidak dipreload tetap terhitung.
const initial = new Map();
const queue = roots.filter(Boolean);
while (queue.length > 0) {
  const file = queue.shift();
  if (initial.has(file)) continue;
  if (!existsSync(file)) fail(`berkas yang dirujuk tidak ada: ${relative(dist, file)}`);
  const code = readFileSync(file);
  initial.set(file, { raw: code.length, gzip: gzipSync(code).length });
  queue.push(...staticImports(file, code.toString("utf8")));
}

const rows = [...initial.entries()].sort((a, b) => b[1].gzip - a[1].gzip);
const total = rows.reduce((sum, [, size]) => sum + size.gzip, 0);
const width = Math.max(...rows.map(([file]) => relative(dist, file).length), 5);

console.log(`JS awal rute publik dari ${relative(process.cwd(), dist) || "."} (gzip, KiB):`);
for (const [file, size] of rows) {
  console.log(
    `  ${relative(dist, file).padEnd(width)}  ${kib(size.raw).padStart(8)} mentah  ${kib(size.gzip).padStart(8)} gzip`,
  );
}
for (const file of styles.filter(Boolean)) {
  if (!existsSync(file)) continue;
  const css = readFileSync(file);
  console.log(
    `  ${relative(dist, file).padEnd(width)}  ${kib(css.length).padStart(8)} mentah  ${kib(gzipSync(css).length).padStart(8)} gzip  (CSS, info saja)`,
  );
}
const budget = budgetKib * 1024;
const verdict = total <= budget ? "OK" : "GAGAL";
console.log(`Total JS awal: ${kib(total)} KiB gzip, anggaran ${budgetKib} KiB: ${verdict}.`);
if (total > budget) {
  console.error(
    `Bundle awal melewati anggaran sebesar ${kib(total - budget)} KiB. Muat halaman atau komponen berat secara lazy, atau perbarui anggaran beserta alasannya di docs/decisions/web-2a-rute.md.`,
  );
  process.exit(1);
}
