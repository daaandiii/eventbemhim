// images.mjs: ukuran PNG dan kompresi (sips di macOS) agar PDF laporan <= 5 MB.
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';

/** Ukuran gambar PNG (header) atau format lain lewat sips. */
export function imageSize(file) {
  if (/\.png$/i.test(file)) return pngSize(file);
  const out = execFileSync('sips', ['-g', 'pixelWidth', '-g', 'pixelHeight', file], { encoding: 'utf8' });
  return { width: Number(out.match(/pixelWidth: (\d+)/)[1]), height: Number(out.match(/pixelHeight: (\d+)/)[1]) };
}

export function pngSize(file) {
  const fd = fs.openSync(file, 'r');
  try {
    const buf = Buffer.alloc(24);
    fs.readSync(fd, buf, 0, 24, 0);
    if (buf.toString('ascii', 1, 4) !== 'PNG') throw new Error(`Bukan PNG: ${file}`);
    return { width: buf.readUInt32BE(16), height: buf.readUInt32BE(20) };
  } finally {
    fs.closeSync(fd);
  }
}

/**
 * Salin PNG ke direktori build dengan lebar maksimum maxPx (resample sips).
 * Lebar 1.400 px untuk gambar selebar 14 cm setara 254 dpi, cukup untuk cetak dan huruf diagram >= 8 pt.
 * Bila sips tidak ada, berkas disalin apa adanya.
 */
export function compressPng(src, outDir, maxPx = 1400, { jpeg = false } = {}) {
  fs.mkdirSync(outDir, { recursive: true });
  const rel = path.basename(path.dirname(src)) + '-' + path.basename(src).replace(/\.png$/i, jpeg ? '.jpg' : '.png');
  const out = path.join(outDir, rel);
  if (jpeg) {
    if (fs.existsSync(out) && fs.statSync(out).mtimeMs >= fs.statSync(src).mtimeMs) return out;
    try {
      const { width } = pngSize(src);
      const resize = width > maxPx ? ['--resampleWidth', String(maxPx)] : [];
      execFileSync('sips', ['-s', 'format', 'jpeg', '-s', 'formatOptions', '80', ...resize, src, '--out', out], { stdio: 'ignore' });
      return out;
    } catch {
      // jatuh ke PNG bila sips tidak ada
    }
  }
  const outPng = out.replace(/\.jpg$/, '.png');
  if (outPng !== out) return compressPng(src, outDir, maxPx);
  if (fs.existsSync(out) && fs.statSync(out).mtimeMs >= fs.statSync(src).mtimeMs) return out;
  const { width } = pngSize(src);
  try {
    if (width > maxPx) execFileSync('sips', ['--resampleWidth', String(maxPx), src, '--out', out], { stdio: 'ignore' });
    else fs.copyFileSync(src, out);
  } catch {
    fs.copyFileSync(src, out);
  }
  return out;
}
