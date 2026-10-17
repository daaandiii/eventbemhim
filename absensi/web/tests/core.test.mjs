// Uji unit logika murni UI pemindai. Jalankan dari root repo:
//   node --test absensi/web/tests/
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

import {
  backoffDelay,
  classifyScanned,
  describeResult,
  formatJam,
  formatShortCodeInput,
  formatTanggalJam,
  isManualLocked,
  isRetryableStatus,
  localInvalidFormat,
  normalizeCode,
  normalizeShortCode,
  parseRetryAfter,
  PENDING_VIEW,
  RecentCodes,
  ScanFlow,
  ScanQueue,
  scanRequestBody,
  shortCodeError,
  uuidv4,
} from '../static/js/core.js';

const here = dirname(fileURLToPath(import.meta.url));
const staticDir = join(here, '..', 'static');

class MemStorage {
  constructor() {
    this.m = new Map();
  }
  getItem(k) {
    return this.m.has(k) ? this.m.get(k) : null;
  }
  setItem(k, v) {
    this.m.set(k, String(v));
  }
  removeItem(k) {
    this.m.delete(k);
  }
}

test('normalisasi Crockford: huruf kecil, strip, spasi, O/0, I/L/1', () => {
  assert.deepEqual(normalizeCode('k7q2-9mxa'), { ok: true, value: 'K7Q29MXA' });
  assert.deepEqual(normalizeCode(' k7q2 9mxa '), { ok: true, value: 'K7Q29MXA' });
  assert.deepEqual(normalizeCode('OIL0'), { ok: true, value: '0110' });
  assert.deepEqual(normalizeCode('oil'), { ok: true, value: '011' });
  assert.deepEqual(normalizeCode('AB\u2013CD'), { ok: true, value: 'ABCD' });
});

test('normalisasi Crockford menolak U, karakter lain, dan kosong', () => {
  assert.deepEqual(normalizeCode('ABCU1234'), { ok: false, reason: 'u' });
  assert.deepEqual(normalizeCode('abcu1234'), { ok: false, reason: 'u' });
  assert.deepEqual(normalizeCode('AB#C1234'), { ok: false, reason: 'char' });
  assert.deepEqual(normalizeCode('https://x.id/a'), { ok: false, reason: 'char' });
  assert.deepEqual(normalizeCode('  - '), { ok: false, reason: 'empty' });
  assert.deepEqual(normalizeCode(null), { ok: false, reason: 'empty' });
});

test('kode pendek wajib 8 karakter', () => {
  assert.deepEqual(normalizeShortCode('K7Q2-9MXA'), { ok: true, value: 'K7Q29MXA' });
  assert.deepEqual(normalizeShortCode('K7Q2-9MX'), { ok: false, reason: 'length' });
  assert.deepEqual(normalizeShortCode('K7Q2-9MXAB'), { ok: false, reason: 'length' });
  assert.deepEqual(normalizeShortCode('K7Q2-9MXU'), { ok: false, reason: 'u' });
  for (const r of ['empty', 'u', 'char', 'length', 'lain']) {
    assert.ok(shortCodeError(r).length > 0);
  }
});

test('format input menyisipkan strip setelah 4 karakter', () => {
  assert.equal(formatShortCodeInput('k7q2'), 'K7Q2');
  assert.equal(formatShortCodeInput('k7q29'), 'K7Q2-9');
  assert.equal(formatShortCodeInput('k7q2-9mxa'), 'K7Q2-9MXA');
  assert.equal(formatShortCodeInput('k7q2 9mxa extra'), 'K7Q2-9MXA');
  assert.equal(formatShortCodeInput('oilx'), '011X');
  assert.equal(formatShortCodeInput(''), '');
});

test('klasifikasi isi QR mengikuti aturan server', () => {
  const full = 'ABCDEFGHJKMNPQRSTVWXYZ0123456789';
  assert.deepEqual(classifyScanned(full), { field: 'code', value: full });
  assert.deepEqual(classifyScanned(` ${full}\n`), { field: 'code', value: full }, 'hanya di-trim');
  // Server meng-hash string mentah: kode penuh tidak diubah huruf/karakternya.
  assert.deepEqual(classifyScanned('abcdefghjkmnpqrs_-'), { field: 'code', value: 'abcdefghjkmnpqrs_-' });
  assert.deepEqual(classifyScanned('k7q2-9mxa'), { field: 'short_code', value: 'K7Q29MXA' });
  assert.deepEqual(classifyScanned('K7Q29MXA'), { field: 'short_code', value: 'K7Q29MXA' });
  assert.deepEqual(classifyScanned('ABC'), { field: null });
  assert.deepEqual(classifyScanned('ABCDEFGHJK12'), { field: null }, '9 sampai 15 karakter');
  assert.deepEqual(classifyScanned('kode dengan spasi di tengah'), { field: null });
  assert.deepEqual(classifyScanned('A'.repeat(128)).field, 'code');
  assert.deepEqual(classifyScanned('A'.repeat(129)), { field: null });
  assert.deepEqual(classifyScanned('ABCDEFGHJKMNPQR\u00e9'), { field: null }, 'non-ASCII');
  assert.deepEqual(classifyScanned(null), { field: null });
});

test('uuidv4 berformat benar, dengan dan tanpa randomUUID', () => {
  const re = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
  assert.match(uuidv4(), re);
  const noRandomUUID = { getRandomValues: (b) => globalThis.crypto.getRandomValues(b) };
  assert.match(uuidv4(noRandomUUID), re);
  assert.notEqual(uuidv4(noRandomUUID), uuidv4(noRandomUUID));
});

test('status yang boleh diulang', () => {
  for (const s of [0, 408, 425, 429, 500, 502, 503, 504]) assert.equal(isRetryableStatus(s), true, String(s));
  for (const s of [200, 400, 401, 403, 404, 409, 413, 422]) assert.equal(isRetryableStatus(s), false, String(s));
});

test('backoff bertambah dengan jitter dan dibatasi 60 dtk', () => {
  assert.equal(backoffDelay(1, () => 0), 1000);
  assert.equal(backoffDelay(1, () => 1), 2000);
  assert.equal(backoffDelay(2, () => 1), 4000);
  assert.equal(backoffDelay(3, () => 0.5), 6000);
  assert.equal(backoffDelay(50, () => 1), 60000);
  assert.equal(backoffDelay(50, () => 0), 30000);
});

test('Retry-After detik dan tanggal HTTP', () => {
  assert.equal(parseRetryAfter('7'), 7000);
  assert.equal(parseRetryAfter(null), null);
  assert.equal(parseRetryAfter('bukan'), null);
  assert.equal(parseRetryAfter('99999'), 600000);
  const now = Date.parse('2026-10-17T02:00:00Z');
  assert.equal(parseRetryAfter('Sat, 17 Oct 2026 02:00:30 GMT', now), 30000);
  assert.equal(parseRetryAfter('Sat, 17 Oct 2026 01:00:00 GMT', now), 0);
});

test('format jam WIB', () => {
  assert.equal(formatJam('2026-10-17T02:12:00Z'), '09.12');
  assert.equal(formatJam('2026-10-17T16:05:00Z'), '23.05');
  assert.equal(formatJam(''), '');
  assert.equal(formatJam('bukan-waktu'), '');
  assert.equal(formatTanggalJam('2026-10-17T02:12:00Z'), '17 Okt 2026 09.12 WIB');
});

test('describeResult memetakan semua hasil ke warna MICROCOPY §18', () => {
  const tones = {
    VALID: 'valid',
    ALREADY_RECORDED: 'neutral',
    DUPLIKAT: 'used',
    SALAH_EVENT: 'rejected',
    DICABUT: 'rejected',
    BELUM_DIBUKA: 'rejected',
    KEDALUWARSA: 'rejected',
    TIDAK_DIKENAL: 'rejected',
    INVALID_FORMAT: 'rejected',
  };
  for (const [result, tone] of Object.entries(tones)) {
    const v = describeResult({ result, message: '' });
    assert.equal(v.tone, tone, result);
    assert.ok(v.title && v.detail, result);
    assert.equal(v.autoDismissMs, result === 'VALID' ? 1500 : 0, result);
  }
  assert.equal(describeResult({ result: 'VALID' }).title, 'Valid');
  assert.equal(describeResult({ result: 'TIDAK_DIKENAL' }).detail, 'Kode tidak terdaftar. Arahkan ke meja panitia.');
});

test('DUPLIKAT memakai jam WIB dan label perangkat pertama', () => {
  const v = describeResult({
    result: 'DUPLIKAT',
    message: 'Sudah dipakai pukul 09.12 WIB di Gerbang A',
    first_used_at: '2026-10-17T02:12:30Z',
    first_used_device_label: 'Gerbang B',
  });
  assert.equal(v.detail, 'Sudah dipakai pukul 09.12 WIB di Gerbang B.');
  const fallback = describeResult({ result: 'DUPLIKAT', message: 'Sudah dipakai pukul 09.12 WIB di Gerbang A' });
  assert.equal(fallback.detail, 'Sudah dipakai pukul 09.12 WIB di Gerbang A');
});

test('BELUM_DIBUKA/KEDALUWARSA memakai message server bila ada', () => {
  const v = describeResult({ result: 'BELUM_DIBUKA', message: 'Tiket baru berlaku mulai 08.00 WIB.' });
  assert.equal(v.detail, 'Tiket baru berlaku mulai 08.00 WIB.');
  assert.equal(describeResult({ result: 'KEDALUWARSA' }).title, 'Kedaluwarsa');
});

test('hasil tak dikenal ditolak, offline tidak pernah VALID', () => {
  assert.equal(describeResult({ result: 'APA_INI' }).tone, 'rejected');
  assert.equal(describeResult(null).tone, 'rejected');
  assert.equal(PENDING_VIEW.tone, 'pending');
  assert.notEqual(PENDING_VIEW.title, 'Valid');
  assert.equal(PENDING_VIEW.autoDismissMs, 0);
  assert.equal(localInvalidFormat().title, 'Format salah');
});

test('kode sama dalam 10 dtk dianggap berulang', () => {
  const r = new RecentCodes(10000);
  r.mark('code:A', 1000);
  assert.equal(r.isRecent('code:A', 5000), true);
  assert.equal(r.isRecent('code:A', 11000), true);
  assert.equal(r.isRecent('code:A', 11001), false);
  assert.equal(r.isRecent('code:B', 5000), false);
});

test('mesin status: deteksi dijeda saat submit dan hasil', () => {
  const f = new ScanFlow();
  const seen = [];
  f.onChange((next, prev) => seen.push(`${prev}>${next}`));
  assert.equal(f.acceptsDetection(), false);
  assert.equal(f.to('submitting'), false, 'idle tidak boleh langsung submit');
  assert.equal(f.to('starting'), true);
  assert.equal(f.to('scanning'), true);
  assert.equal(f.acceptsDetection(), true);
  assert.equal(f.to('submitting'), true);
  assert.equal(f.acceptsDetection(), false);
  assert.equal(f.to('scanning'), false, 'submit harus berakhir di hasil');
  assert.equal(f.to('result'), true);
  assert.equal(f.acceptsDetection(), false);
  assert.equal(f.to('scanning'), true);
  assert.equal(f.to('manual'), true);
  assert.equal(f.acceptsDetection(), false);
  assert.equal(f.to('submitting'), true);
  assert.deepEqual(seen, [
    'idle>starting',
    'starting>scanning',
    'scanning>submitting',
    'submitting>result',
    'result>scanning',
    'scanning>manual',
    'manual>submitting',
  ]);
});

test('antrean: tambah, FIFO, backoff, hapus, id tetap sama', () => {
  const s = new MemStorage();
  const q = new ScanQueue(s, 'q:dev1');
  assert.equal(q.size(), 0);
  q.add({ id: 'a', code: 'X'.repeat(32), scanned_at: '2026-10-17T02:00:00Z', created_at: 1 });
  q.add({ id: 'b', short_code: 'K7Q29MXA', scanned_at: '2026-10-17T02:00:01Z', created_at: 2 });
  q.add({ id: 'a', code: 'X'.repeat(32), scanned_at: '2026-10-17T02:00:00Z', created_at: 1 });
  assert.equal(q.size(), 2, 'id sama tidak digandakan');
  assert.equal(q.nextDue(10).id, 'a');
  q.update('a', { attempts: 1, next_at: 5000 });
  assert.equal(q.nextDue(10).id, 'b');
  assert.equal(q.nextDueAt(), 0);
  q.remove('b');
  assert.equal(q.nextDue(10), null);
  assert.equal(q.nextDueAt(), 5000);
  q.makeAllDue();
  assert.equal(q.nextDue(10).id, 'a');
  assert.equal(q.findByValue('code', 'X'.repeat(32)).id, 'a');
  assert.deepEqual(scanRequestBody(q.nextDue(10)), {
    client_scan_id: 'a',
    scanned_at: '2026-10-17T02:00:00Z',
    code: 'X'.repeat(32),
  });
  // Bertahan lintas instance (localStorage) dan terpisah per perangkat.
  assert.equal(new ScanQueue(s, 'q:dev1').size(), 1);
  assert.equal(new ScanQueue(s, 'q:dev2').size(), 0);
  q.remove('a');
  assert.equal(s.getItem('q:dev1'), null);
});

test('antrean tahan storage rusak atau melempar galat', () => {
  const s = new MemStorage();
  s.setItem('q', '{rusak');
  assert.deepEqual(new ScanQueue(s, 'q').list(), []);
  const throwing = {
    getItem() {
      throw new Error('diblokir');
    },
    setItem() {
      throw new Error('penuh');
    },
    removeItem() {
      throw new Error('diblokir');
    },
  };
  const q = new ScanQueue(throwing, 'q');
  q.add({ id: 'x', short_code: 'K7Q29MXA', scanned_at: 't', created_at: 1 });
  assert.equal(q.size(), 1, 'jatuh ke memori');
  assert.deepEqual(scanRequestBody(q.list()[0]), { client_scan_id: 'x', scanned_at: 't', short_code: 'K7Q29MXA' });
});

// Aturan proyek: tanpa em-dash/en-dash di aset UI, DOM tanpa innerHTML,
// tanpa CDN, tanpa script/style inline (CSP style-src/script-src 'self').
function walk(dir) {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    return statSync(p).isDirectory() ? walk(p) : [p];
  });
}

test('aset UI milik sendiri patuh aturan proyek', () => {
  const own = walk(staticDir).filter((p) => !p.includes(`${join('static', 'vendor')}`) && /\.(html|css|js)$/.test(p));
  assert.ok(own.length >= 4, own.join(','));
  for (const p of own) {
    const src = readFileSync(p, 'utf8');
    assert.equal(/[\u2013\u2014]/.test(src), false, `${p}: em-dash/en-dash`);
    assert.equal(/\.innerHTML|outerHTML|insertAdjacentHTML|document\.write/.test(src), false, `${p}: sink HTML`);
    assert.equal(/https?:\/\/(cdn|fastly|unpkg|esm\.sh)/.test(src), false, `${p}: CDN`);
    assert.equal(/\beval\(|new Function\(/.test(src), false, `${p}: eval`);
  }
  const html = readFileSync(join(staticDir, 'index.html'), 'utf8');
  assert.equal(/<script(?![^>]*\bsrc=)[^>]*>/i.test(html), false, 'script inline');
  assert.equal(/\sstyle=/i.test(html), false, 'atribut style inline');
  assert.equal(/<style/i.test(html), false, 'elemen style inline');
  assert.match(html, /<video[^>]*\bplaysinline\b[^>]*\bmuted\b[^>]*\bautoplay\b/);
  assert.match(html, /aria-live="assertive"/);
  assert.match(html, /<title>Absensi QR untuk Petugas Gerbang<\/title>/);
});

test('vendor terpasang dengan lisensi dan hash wasm cocok', async () => {
  const { createHash } = await import('node:crypto');
  const wasm = readFileSync(join(staticDir, 'vendor', 'zxing-wasm-3.1.3', 'zxing_reader.wasm'));
  const sha = createHash('sha256').update(wasm).digest('hex');
  const pony = readFileSync(join(staticDir, 'vendor', 'barcode-detector-3.2.2', 'ponyfill.js'), 'utf8');
  assert.ok(pony.includes(sha), 'ZXING_WASM_SHA256 di ponyfill sama dengan berkas wasm');
  assert.ok(pony.startsWith('var BarcodeDetectionAPI='), 'build IIFE');
  for (const f of [
    'vendor/barcode-detector-3.2.2/LICENSE',
    'vendor/zxing-wasm-3.1.3/LICENSE',
    'vendor/zxing-wasm-3.1.3/LICENSE-zxing-cpp-Apache-2.0.txt',
    'fonts/OFL.txt',
  ]) {
    assert.ok(statSync(join(staticDir, f)).size > 500, f);
  }
});

test('isManualLocked membedakan kunci input manual dari pembatasan laju', () => {
  assert.equal(isManualLocked({ code: 'MANUAL_ENTRY_LOCKED' }), true);
  assert.equal(isManualLocked({ code: 'RATE_LIMITED' }), false);
  assert.equal(isManualLocked({ code: 'ENROLL_LOCKED' }), false);
  assert.equal(isManualLocked(null), true);
});
