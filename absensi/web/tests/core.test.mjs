// Uji unit logika murni UI pemindai. Jalankan dari root repo:
//   node --test absensi/web/tests/*.test.mjs
// (bentuk direktori "node --test absensi/web/tests/" gagal di Node 26).
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

import {
  adoptedMismatch,
  adoptOrphans,
  backoffDelay,
  classifyScanned,
  classifyScanResponse,
  describeFailed,
  describePending,
  describeResult,
  DEVICE_GRACE_MS,
  DEVICE_STORE,
  deviceExpired,
  DeviceStore,
  entryStatus,
  FailedScans,
  failedEntry,
  failedReason,
  formatJam,
  formatShortCodeInput,
  formatTanggalJam,
  isAbsensiProblem,
  isInAppBrowser,
  isRetryableStatus,
  isScanResult,
  LEGACY_QUEUE_PREFIX,
  localInvalidFormat,
  manualLockedView,
  manualLockFieldText,
  migrateLegacyQueues,
  normalizeCode,
  normalizeShortCode,
  ORPHAN_MAX_AGE_MS,
  parseDevice,
  parseRetryAfter,
  parseSoundPref,
  PENDING_VIEW,
  pendingList,
  pendingView,
  queueStatusText,
  RecentCodes,
  removeOrphans,
  retireQueue,
  SCAN_PREFIX,
  SERVER_PENDING_VIEW,
  ScanFlow,
  ScanQueue,
  ScanStore,
  scanRequestBody,
  settleQueued,
  shortCodeError,
  toneFor,
  uuidv4,
} from '../static/js/core.js';

const here = dirname(fileURLToPath(import.meta.url));
const staticDir = join(here, '..', 'static');

// Pengganti localStorage/sessionStorage (termasuk length dan key(i)).
class MemStorage {
  constructor() {
    this.m = new Map();
  }
  get length() {
    return this.m.size;
  }
  key(i) {
    return [...this.m.keys()][i] ?? null;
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

const throwingStorage = () => ({
  get length() {
    throw new Error('diblokir');
  },
  key() {
    throw new Error('diblokir');
  },
  getItem() {
    throw new Error('diblokir');
  },
  setItem() {
    throw new Error('penuh');
  },
  removeItem() {
    throw new Error('diblokir');
  },
});

const dev = (id, event = 'ev1', label = `Gerbang ${id}`) => ({
  device_id: id,
  device_key: `kunci-${id}`,
  event_ref: event,
  label,
  valid_from: '2026-10-17T00:00:00Z',
  valid_until: '2026-10-17T10:00:00Z',
});
const DEV1 = dev('dev1', 'ev1', 'Gerbang A');
const queueFor = (storage, device = DEV1) => new ScanQueue(new ScanStore(storage), device);
const scanKeys = (s) => [...s.m.keys()].filter((k) => k.startsWith(SCAN_PREFIX));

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
  const q = queueFor(s);
  assert.equal(q.size(), 0);
  q.add({ id: 'a', code: 'X'.repeat(32), scanned_at: '2026-10-17T02:00:00Z', created_at: 1 });
  q.add({ id: 'b', short_code: 'K7Q29MXA', scanned_at: '2026-10-17T02:00:01Z', created_at: 2 });
  q.add({ id: 'a', code: 'X'.repeat(32), scanned_at: '2026-10-17T02:00:00Z', created_at: 1 });
  assert.equal(q.size(), 2, 'id sama tidak digandakan');
  const a = q.findByValue('code', 'X'.repeat(32));
  assert.deepEqual([a.device_id, a.event_ref, a.device_label], ['dev1', 'ev1', 'Gerbang A'], 'entri ditandai perangkatnya');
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
  // Field internal (perangkat, backoff) tidak ikut dikirim.
  assert.deepEqual(scanRequestBody(q.nextDue(10)), {
    client_scan_id: 'a',
    scanned_at: '2026-10-17T02:00:00Z',
    code: 'X'.repeat(32),
  });
  // Bertahan lintas instance (localStorage, satu kunci per entri) dan terpisah per perangkat.
  assert.equal(queueFor(s).size(), 1);
  assert.equal(queueFor(s, dev('dev2')).size(), 0);
  assert.deepEqual(scanKeys(s), [`${SCAN_PREFIX}a`]);
  q.remove('a');
  assert.equal(s.length, 0);
});

test('antrean tahan storage rusak atau melempar galat', () => {
  const s = new MemStorage();
  s.setItem(`${SCAN_PREFIX}rusak`, '{rusak');
  // Kunci dan id tidak cocok, atau tanpa kode: diabaikan.
  s.setItem(`${SCAN_PREFIX}lain`, JSON.stringify({ id: 'beda', device_id: 'dev1', short_code: 'K7Q29MXA' }));
  s.setItem(`${SCAN_PREFIX}c`, JSON.stringify({ id: 'c', device_id: 'dev1' }));
  assert.deepEqual(queueFor(s).list(), []);
  for (const storage of [throwingStorage(), null]) {
    const q = queueFor(storage);
    q.add({ id: 'x', short_code: 'K7Q29MXA', scanned_at: 't', created_at: 1 });
    assert.equal(q.size(), 1, 'jatuh ke memori');
    assert.deepEqual(scanRequestBody(q.list()[0]), { client_scan_id: 'x', scanned_at: 't', short_code: 'K7Q29MXA' });
    q.update('x', { attempts: 2 });
    assert.equal(q.list()[0].attempts, 2);
    q.remove('x');
    assert.equal(q.size(), 0);
  }
  // Penyimpanan penuh saat update: salinan memori (lebih baru) yang dipakai.
  const full = new MemStorage();
  const q = queueFor(full);
  q.add({ id: 'y', short_code: 'K7Q29MXA', scanned_at: 't', created_at: 1 });
  full.setItem = () => {
    throw new Error('QuotaExceededError');
  };
  q.update('y', { attempts: 4 });
  assert.equal(q.list()[0].attempts, 4);
  assert.equal(JSON.parse(full.getItem(`${SCAN_PREFIX}y`)).attempts, 0);
});

test('antrean satu kunci per entri: dua tab dengan perangkat sama tidak saling menimpa', () => {
  const s = new MemStorage();
  const tabA = queueFor(s);
  const tabB = queueFor(s);
  tabA.add({ id: 'x', short_code: 'AAAAAAAA', scanned_at: 't', created_at: 1 });
  const [sending] = tabA.list(); // tab A mulai mengirim x
  tabB.add({ id: 'y', short_code: 'BBBBBBBB', scanned_at: 't', created_at: 2 }); // tab B memindai
  tabA.remove(sending.id); // x terkirim
  assert.deepEqual(
    tabB.list().map((e) => e.id),
    ['y'],
    'entri baru dari tab B tidak hilang',
  );
  // Entri yang sudah terkirim di tab lain tidak dihidupkan lagi oleh backoff.
  tabB.update('x', { attempts: 3, next_at: 99 });
  assert.equal(tabA.size(), 1);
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

// ---------- BL-32: hanya jawaban absensi yang final ----------

const PROBLEM = 'application/problem+json';
const problem = (status, code, detail = '') => ({
  status,
  ok: false,
  data: { type: 'x', title: 'x', status, code, detail, request_id: 'r' },
  contentType: PROBLEM,
  retryAfterMs: null,
});
// Halaman tantangan CDN (Cloudflare) atau galat proxy: HTML, tanpa body JSON.
const html = (status) => ({ status, ok: status >= 200 && status < 300, data: null, contentType: 'text/html; charset=UTF-8', retryAfterMs: null });
// Galat bawaan gateway nginx: JSON biasa {"error": ...}, bukan problem+json.
const gatewayJSON = (status, error) => ({
  status,
  ok: false,
  data: { error, message: 'x' },
  contentType: 'application/json',
  retryAfterMs: null,
});
const scanOK = (result) => ({ status: 200, ok: true, data: { result, message: '' }, contentType: 'application/json; charset=utf-8', retryAfterMs: null });

test('jawaban absensi dikenali dari problem+json ber-code atau ScanResult', () => {
  assert.equal(isAbsensiProblem(problem(404, 'NOT_FOUND')), true);
  assert.equal(isAbsensiProblem({ ...problem(400, 'X'), contentType: 'application/problem+json; charset=utf-8' }), true);
  assert.equal(isAbsensiProblem({ ...problem(400, ''), data: { code: '' } }), false, 'code kosong');
  assert.equal(isAbsensiProblem({ ...problem(400, 'X'), contentType: 'application/json' }), false, 'bukan problem+json');
  assert.equal(isAbsensiProblem(html(403)), false);
  assert.equal(isAbsensiProblem(gatewayJSON(502, 'upstream_unavailable')), false);
  assert.equal(isAbsensiProblem({ status: 0, ok: false, data: null, contentType: '' }), false);
  assert.equal(isAbsensiProblem(null), false);
  assert.equal(isScanResult(scanOK('VALID')), true);
  assert.equal(isScanResult({ ...scanOK('VALID'), ok: false, status: 500 }), false);
  assert.equal(isScanResult(html(200)), false, 'portal Wi-Fi 200 HTML bukan hasil');
});

test('klasifikasi respons /scans: final hanya bila absensi menjawab', () => {
  const cases = [
    [scanOK('VALID'), 'result'],
    [scanOK('DUPLIKAT'), 'result'],
    [problem(401, 'DEVICE_REVOKED'), 'revoked'],
    [problem(401, 'DEVICE_EXPIRED'), 'revoked'],
    [problem(429, 'MANUAL_ENTRY_LOCKED'), 'locked'],
    [problem(429, 'RATE_LIMITED'), 'retry'],
    [problem(500, 'INTERNAL_ERROR'), 'retry'],
    [problem(503, 'UNAVAILABLE'), 'retry'],
    [problem(400, 'VALIDATION_FAILED'), 'invalid'],
    [problem(422, 'UNPROCESSABLE'), 'invalid'],
    [problem(404, 'NOT_FOUND'), 'failed'],
    [problem(413, 'PAYLOAD_TOO_LARGE'), 'failed'],
    // Gangguan infrastruktur: tidak pernah final, tidak pernah mencabut perangkat.
    [html(403), 'retry'],
    [html(401), 'retry'],
    [html(404), 'retry'],
    [html(502), 'retry'],
    [html(200), 'retry'],
    [gatewayJSON(404, 'not_found'), 'retry'],
    [gatewayJSON(429, 'rate_limited'), 'retry'],
    [gatewayJSON(502, 'upstream_unavailable'), 'retry'],
    [{ status: 0, ok: false, data: null, contentType: '', error: 'timeout' }, 'retry'],
    [{ status: 200, ok: true, data: { bukan: 'hasil' }, contentType: 'application/json' }, 'retry'],
  ];
  for (const [r, want] of cases) {
    assert.equal(classifyScanResponse(r), want, `${r.status} ${r.contentType} ${JSON.stringify(r.data)}`);
  }
});

test('galat infrastruktur tampil netral, tidak pernah "Ditolak" atau Valid', () => {
  for (const r of [html(403), html(502), gatewayJSON(502, 'upstream_unavailable'), problem(500, 'INTERNAL_ERROR')]) {
    const v = pendingView(r);
    assert.equal(v, SERVER_PENDING_VIEW);
    assert.equal(v.tone, 'pending');
    assert.notEqual(v.title, 'Ditolak');
    assert.equal(v.autoDismissMs, 0);
  }
  assert.equal(pendingView({ status: 0 }), PENDING_VIEW, 'tanpa respons = sinyal');
  assert.equal(pendingView(null), PENDING_VIEW);
});

test('403 HTML saat kirim ulang: entri tetap di antrean dengan backoff, tidak dibuang', () => {
  const s = new MemStorage();
  const q = queueFor(s);
  const failedList = new FailedScans(s, 'failed');
  q.add({ id: 'a', code: 'X'.repeat(32), scanned_at: '2026-10-17T02:00:00Z', created_at: 1 });
  const item = q.nextDue(0);
  const kind = settleQueued(q, failedList, item, html(403), { now: 1000, rand: () => 1 });
  assert.equal(kind, 'retry');
  assert.equal(q.size(), 1, 'entri tidak dibuang');
  const kept = q.list()[0];
  assert.equal(kept.id, 'a', 'client_scan_id sama');
  assert.equal(kept.attempts, 1);
  assert.equal(kept.next_at, 1000 + 2000, 'backoff percobaan ke-1');
  assert.equal(failedList.size(), 0);
  // Retry-After dari server dihormati.
  settleQueued(q, failedList, q.list()[0], { ...problem(429, 'RATE_LIMITED'), retryAfterMs: 7000 }, { now: 5000 });
  assert.equal(q.list()[0].next_at, 12000);
  assert.equal(q.list()[0].attempts, 2);
  // Setelah gangguan selesai, jawaban absensi mengosongkan antrean.
  assert.equal(settleQueued(q, failedList, q.list()[0], scanOK('VALID'), { now: 20000 }), 'result');
  assert.equal(q.size(), 0);
  assert.equal(failedList.size(), 0);
});

test('jawaban final absensi dipindah ke daftar gagal kirim, bukan dibuang', () => {
  const s = new MemStorage();
  const q = queueFor(s);
  const failedList = new FailedScans(s, 'failed');
  const qr = 'RAHASIA-QR-TIKET-0123456789ABCD';
  q.add({ id: 'a', code: qr, scanned_at: '2026-10-17T02:12:00Z', created_at: 1 });
  q.add({ id: 'b', short_code: 'K7Q29MXA', scanned_at: '2026-10-17T02:13:00Z', created_at: 2 });
  const now = Date.parse('2026-10-17T03:00:00Z');
  assert.equal(
    settleQueued(q, failedList, q.nextDue(now), problem(404, 'NOT_FOUND', 'Alamat yang Anda minta tidak ditemukan.'), { now, deviceLabel: 'Gerbang A' }),
    'failed',
  );
  assert.equal(q.size(), 1);
  const [f] = failedList.list();
  assert.equal(f.id, 'a');
  assert.equal(f.reason, 'Alamat yang Anda minta tidak ditemukan.');
  assert.equal(f.status, 404);
  assert.equal(f.problem_code, 'NOT_FOUND');
  assert.equal(f.device_label, 'Gerbang A');
  assert.equal(f.failed_at, '2026-10-17T03:00:00.000Z');
  assert.equal(f.code_tail, 'ABCD');
  assert.equal(JSON.stringify(failedList.list()).includes(qr), false, 'kode QR penuh tidak disimpan');
  assert.equal(settleQueued(q, failedList, q.nextDue(now), problem(400, 'VALIDATION_FAILED'), { now }), 'failed');
  assert.equal(q.size(), 0);
  assert.equal(failedList.size(), 2);
  assert.deepEqual(
    failedList.sorted().map((x) => x.id),
    ['b', 'a'],
    'terbaru dulu',
  );
  assert.equal(failedList.list().find((x) => x.id === 'b').short_code, 'K7Q29MXA');
  // Bertahan lintas instance (localStorage) dan bisa dihapus petugas.
  assert.equal(new FailedScans(s, 'failed').size(), 2);
  failedList.clear();
  assert.equal(new FailedScans(s, 'failed').size(), 0);
});

test('401 absensi: seluruh antrean perangkat dipindah ke daftar gagal kirim', () => {
  const s = new MemStorage();
  const q = queueFor(s);
  const failedList = new FailedScans(s, 'failed');
  assert.equal(retireQueue(q, failedList, { status: 401, problem: problem(401, 'DEVICE_REVOKED').data }), 0);
  q.add({ id: 'a', short_code: 'K7Q29MXA', scanned_at: 't1', created_at: 1 });
  q.add({ id: 'b', code: 'Y'.repeat(32), scanned_at: 't2', created_at: 2 });
  assert.equal(settleQueued(q, failedList, q.nextDue(Date.now()), problem(401, 'DEVICE_REVOKED')), 'revoked');
  assert.equal(q.size(), 2, 'settleQueued tidak menghapus pada 401');
  const n = retireQueue(q, failedList, { status: 401, problem: problem(401, 'DEVICE_REVOKED').data, deviceLabel: 'Gerbang A' });
  assert.equal(n, 2);
  assert.equal(q.size(), 0);
  assert.deepEqual(scanKeys(s), []);
  assert.deepEqual(
    failedList.list().map((x) => [x.id, x.reason]),
    [
      ['a', 'Perangkat dicabut panitia sebelum pemindaian ini terkirim.'],
      ['b', 'Perangkat dicabut panitia sebelum pemindaian ini terkirim.'],
    ],
  );
});

test('teks daftar gagal kirim', () => {
  assert.equal(failedReason({ code: 'DEVICE_EXPIRED' }, 401), 'Masa tugas perangkat berakhir sebelum pemindaian ini terkirim.');
  assert.equal(failedReason({ code: 'DEVICE_KEY_INVALID' }, 401), 'Kunci perangkat tidak dikenal server.');
  assert.equal(failedReason({ code: 'X', detail: ' Detail server. ' }, 404), 'Detail server.');
  assert.equal(failedReason(null, 415), 'Server menolak pemindaian ini (HTTP 415).');
  assert.equal(failedReason(null, 0), 'Pemindaian ini tidak bisa dikirim.');
  const e = failedEntry(
    { id: 'a', short_code: 'K7Q29MXA', scanned_at: '2026-10-17T02:12:00Z' },
    { reason: 'Perangkat sudah tidak terpasang.', deviceLabel: 'Gerbang A' },
    0,
  );
  assert.deepEqual(describeFailed(e), {
    title: 'Kode K7Q2-9MXA, dipindai 17 Okt 2026 09.12 WIB',
    detail: 'Perangkat sudah tidak terpasang. Perangkat: Gerbang A.',
  });
  const qr = describeFailed(failedEntry({ id: 'b', code: 'Z'.repeat(28) + 'WXYZ', scanned_at: '' }, {}, 0));
  assert.equal(qr.title, 'QR berakhiran WXYZ');
  assert.equal(qr.detail, 'Pemindaian ini tidak bisa dikirim.');
});

// ---------- BL-69: kunci input manual ----------

test('layar kunci input manual netral dan memakai Retry-After', () => {
  const v = manualLockedView(42000);
  assert.equal(v.tone, 'neutral', 'kode belum diperiksa: bukan Ditolak');
  assert.notEqual(v.title, 'Ditolak');
  assert.match(v.detail, /Tunggu 42 detik/);
  assert.match(v.detail, /belum diperiksa/);
  assert.match(manualLockedView(null).detail, /Tunggu 60 detik/);
  assert.equal(manualLockFieldText(1500), 'Terlalu banyak kode tidak dikenal. Tunggu 2 detik sebelum mengetik lagi.');
  assert.ok(manualLockFieldText(1).startsWith('Terlalu banyak'), 'refreshManualLock mengenali awalan ini');
});

// ---------- BL-70: umpan balik suara ----------

test('nada VALID berbeda dengan DITOLAK/SUDAH DIPAKAI', () => {
  const valid = toneFor('valid');
  const rejected = toneFor('rejected');
  assert.ok(valid.length > 0 && rejected.length > 0);
  assert.notDeepEqual(valid, rejected);
  assert.deepEqual(toneFor('used'), rejected, 'sudah dipakai = nada tolak');
  const hz = (seq) => seq.filter((n) => n.hz > 0).map((n) => n.hz);
  assert.ok(Math.min(...hz(valid)) > Math.max(...hz(rejected)), 'VALID lebih tinggi');
  assert.ok(toneFor('pending').length > 0);
  assert.deepEqual(toneFor('busy'), []);
  assert.deepEqual(toneFor('apa'), []);
  for (const tone of ['valid', 'rejected', 'used', 'pending', 'neutral']) {
    for (const n of toneFor(tone)) {
      assert.ok(n.ms > 0 && n.ms <= 400, `${tone}: durasi pendek`);
      if (n.hz > 0) assert.ok(n.gain > 0 && n.gain <= 0.5 && ['sine', 'square', 'triangle'].includes(n.wave), tone);
    }
  }
  toneFor('valid')[0].hz = 1;
  assert.equal(toneFor('valid')[0].hz, 880, 'salinan, bukan rujukan');
});

test('preferensi suara: bawaan menyala, bisu diingat', () => {
  assert.equal(parseSoundPref(null), true);
  assert.equal(parseSoundPref('on'), true);
  assert.equal(parseSoundPref('off'), false);
  assert.equal(parseSoundPref('rusak'), true);
});

// ---------- BL-33: aset berversi ----------

test('app.js mengimpor core.js secara relatif dan semua id DOM ada di index.html', () => {
  const app = readFileSync(join(staticDir, 'js', 'app.js'), 'utf8');
  const html = readFileSync(join(staticDir, 'index.html'), 'utf8');
  assert.match(app, /from '\.\/core\.js';/, 'impor relatif ikut URL berversi');
  assert.equal(/['"]\/absensi\/js\//.test(app), false, 'tanpa URL absolut ke /absensi/js/');
  // Server menulis ulang tepat dua URL ini ke /absensi/v/<versi>/ (uiBundle).
  assert.match(html, /href="\/absensi\/app\.css"/);
  assert.match(html, /src="\/absensi\/js\/app\.js" type="module"/);
  assert.match(html, /<meta name="absensi-build" content="dev">/);
  const ids = [...app.matchAll(/\$\('([^']+)'\)/g)].map((m) => m[1]);
  assert.ok(ids.length >= 40, String(ids.length));
  for (const id of ids) assert.match(html, new RegExp(`id="${id}"`), `#${id} tidak ada di index.html`);
});

// ---------- BL-52: kunci perangkat persisten dan antrean yatim ----------

const T0 = Date.parse('2026-10-17T02:00:00Z');
const H = 60 * 60 * 1000;
const UNTIL = Date.parse('2026-10-17T10:00:00Z');

test('kunci perangkat di localStorage: bertahan saat tab ditutup, berakhir valid_until + 6 jam', () => {
  const local = new MemStorage();
  const session = new MemStorage();
  const tab1 = new DeviceStore(local, session);
  assert.deepEqual(tab1.load(T0), { device: null, expired: null, migrated: false });
  tab1.save(dev('D1'));
  assert.equal(session.getItem(DEVICE_STORE), null, 'tidak di sessionStorage');
  // Tab ditutup lalu dibuka lagi (sessionStorage baru, localStorage sama).
  const tab2 = new DeviceStore(local, new MemStorage());
  assert.equal(tab2.load(T0).device.device_key, 'kunci-D1');
  // Masih dipakai selama kelonggaran server agar antrean yang tersinkron belakangan diterima.
  assert.equal(tab2.load(UNTIL + DEVICE_GRACE_MS).device.device_id, 'D1');
  const r = tab2.load(UNTIL + DEVICE_GRACE_MS + 1);
  assert.equal(r.device, null);
  assert.equal(r.expired.device_id, 'D1');
  assert.equal(local.getItem(DEVICE_STORE), null, 'kunci kedaluwarsa dihapus dari HP');
  assert.equal(DEVICE_GRACE_MS, 6 * H, 'sama dengan DeviceGrace server');
  assert.equal(deviceExpired({ valid_until: 'bukan-waktu' }, T0), true, 'gagal tertutup');
  assert.equal(deviceExpired(null, T0), true);
});

test('migrasi kunci versi lama dari sessionStorage ke localStorage', () => {
  const local = new MemStorage();
  const session = new MemStorage();
  // Bentuk yang ditulis app.js versi sebelumnya (sessionStorage, nama kunci sama).
  session.setItem(
    DEVICE_STORE,
    JSON.stringify({ device_id: 'D1', device_key: 'kunci-D1', event_ref: 'ev1', label: 'Gerbang A', valid_from: '2026-10-17T00:00:00Z', valid_until: '2026-10-17T10:00:00Z' }),
  );
  const r = new DeviceStore(local, session).load(T0);
  assert.equal(r.migrated, true);
  assert.deepEqual([r.device.device_id, r.device.event_ref, r.device.label], ['D1', 'ev1', 'Gerbang A']);
  assert.equal(session.getItem(DEVICE_STORE), null);
  assert.equal(JSON.parse(local.getItem(DEVICE_STORE)).device_key, 'kunci-D1');
  assert.equal(new DeviceStore(local, new MemStorage()).load(T0).migrated, false, 'muat berikutnya dari localStorage');
});

test('rekaman perangkat rusak dianggap belum terpasang dan dihapus', () => {
  for (const raw of [
    '{rusak',
    '{}',
    JSON.stringify({ device_id: 'D1', device_key: '', valid_until: '2026-10-17T10:00:00Z' }),
    JSON.stringify({ device_id: 'D1', device_key: 'k', valid_until: 'bukan-waktu' }),
  ]) {
    const local = new MemStorage();
    local.setItem(DEVICE_STORE, raw);
    assert.equal(new DeviceStore(local, null).load(T0).device, null, raw);
    assert.equal(local.getItem(DEVICE_STORE), null, `${raw}: dihapus`);
  }
  assert.equal(parseDevice(null), null);
  assert.deepEqual(parseDevice({ ...dev('D1'), event_ref: 7, label: null, extra: 'x' }), {
    device_id: 'D1',
    device_key: 'kunci-D1',
    event_ref: '',
    label: '',
    valid_from: '2026-10-17T00:00:00Z',
    valid_until: '2026-10-17T10:00:00Z',
  });
});

test('localStorage diblokir: kunci jatuh ke sessionStorage, lalu memori', () => {
  const session = new MemStorage();
  const s1 = new DeviceStore(throwingStorage(), session);
  s1.save(dev('D1'));
  assert.ok(session.getItem(DEVICE_STORE));
  const r1 = s1.load(T0);
  assert.equal(r1.device.device_id, 'D1');
  assert.equal(r1.migrated, false, 'tidak bisa dipindah ke localStorage');
  const s2 = new DeviceStore(null, null);
  s2.save(dev('D2'));
  assert.equal(s2.load(T0).device.device_id, 'D2', 'memori selama tab terbuka');
  s2.clear();
  assert.equal(s2.load(T0).device, null);
  // Dilepas di tab lain: memori tidak menghidupkan rekaman yang sudah dihapus.
  const local = new MemStorage();
  const a = new DeviceStore(local, null);
  a.save(dev('D3'));
  new DeviceStore(local, null).clear();
  assert.equal(a.load(T0).device, null);
});

test('migrasi antrean format lama: aman diulang dan tidak menimpa', () => {
  const s = new MemStorage();
  const store = new ScanStore(s);
  s.setItem(
    `${LEGACY_QUEUE_PREFIX}D1`,
    JSON.stringify([
      { id: 'a', code: 'Q'.repeat(32), scanned_at: '2026-10-17T01:00:00Z', created_at: 1, attempts: 2, next_at: 99 },
      { id: 'b', short_code: 'K7Q29MXA', scanned_at: '2026-10-17T01:01:00Z', created_at: 2 },
      { id: '', short_code: 'K7Q29MXA' },
      { id: 'tanpa-kode' },
    ]),
  );
  s.setItem(`${LEGACY_QUEUE_PREFIX}D0`, JSON.stringify([{ id: 'c', short_code: 'ZZZZZZZZ', scanned_at: '2026-10-17T00:30:00Z', created_at: 0 }]));
  s.setItem(`${LEGACY_QUEUE_PREFIX}RUSAK`, '{rusak');
  const active = dev('D1', 'ev1', 'Gerbang A');
  assert.equal(migrateLegacyQueues(s, store, active), 3);
  const byId = Object.fromEntries(store.all().map((e) => [e.id, e]));
  assert.deepEqual(Object.keys(byId).sort(), ['a', 'b', 'c']);
  assert.deepEqual(
    [byId.a.device_id, byId.a.event_ref, byId.a.device_label, byId.a.attempts, byId.a.next_at, byId.a.code],
    ['D1', 'ev1', 'Gerbang A', 2, 99, 'Q'.repeat(32)],
  );
  assert.deepEqual([byId.b.attempts, byId.b.next_at], [0, 0]);
  assert.deepEqual([byId.c.device_id, byId.c.event_ref, byId.c.device_label], ['D0', '', ''], 'perangkat lain: event tidak diketahui');
  assert.equal(s.getItem(`${LEGACY_QUEUE_PREFIX}D1`), null);
  assert.equal(s.getItem(`${LEGACY_QUEUE_PREFIX}D0`), null);
  assert.equal(s.getItem(`${LEGACY_QUEUE_PREFIX}RUSAK`), '{rusak', 'data rusak tidak dihapus diam-diam');
  // Diulang (tab versi lama menulis lagi): entri yang sudah ada tidak ditimpa.
  store.put({ ...byId.a, attempts: 5 });
  s.setItem(`${LEGACY_QUEUE_PREFIX}D1`, JSON.stringify([{ id: 'a', code: 'Q'.repeat(32), scanned_at: '2026-10-17T01:00:00Z', created_at: 1 }]));
  assert.equal(migrateLegacyQueues(s, store, active), 0);
  assert.equal(store.get('a').attempts, 5);
  assert.equal(store.all().length, 3);
  // Antrean perangkat aktif langsung bisa dikirim dengan kuncinya.
  assert.equal(queueFor(s, active).size(), 2);
});

test('migrasi antrean lama: kunci lama tetap ada bila penyimpanan penuh', () => {
  const s = new MemStorage();
  s.setItem(`${LEGACY_QUEUE_PREFIX}D1`, JSON.stringify([{ id: 'a', short_code: 'K7Q29MXA', scanned_at: 't', created_at: 1 }]));
  const full = {
    get length() {
      return s.length;
    },
    key: (i) => s.key(i),
    getItem: (k) => s.getItem(k),
    setItem() {
      throw new Error('QuotaExceededError');
    },
    removeItem: (k) => s.removeItem(k),
  };
  const store = new ScanStore(full);
  assert.equal(migrateLegacyQueues(full, store, dev('D1')), 1);
  assert.ok(s.getItem(`${LEGACY_QUEUE_PREFIX}D1`), 'tidak hilang saat dimuat ulang');
  assert.equal(store.all().length, 1, 'tetap terkirim selama tab terbuka');
});

test('antrean yatim diadopsi bila event sama; event lain dan format lama yang basi ditahan', () => {
  const s = new MemStorage();
  const store = new ScanStore(s);
  const now = T0 + 2 * H; // 04.00 UTC
  const put = (e) => store.put({ attempts: 3, next_at: now + 60000, created_at: 1, ...e });
  put({ id: 'same', device_id: 'OLD', event_ref: 'ev1', device_label: 'Gerbang A', short_code: 'AAAAAAAA', scanned_at: '2026-10-16T20:00:00Z' });
  put({ id: 'legacy', device_id: 'OLD0', event_ref: '', device_label: '', code: 'L'.repeat(32), scanned_at: '2026-10-17T01:00:00Z' });
  put({ id: 'stale', device_id: 'OLD0', event_ref: '', device_label: '', short_code: 'SSSSSSSS', scanned_at: '2026-10-16T21:59:00Z' });
  put({ id: 'other', device_id: 'OLD2', event_ref: 'ev9', device_label: 'Gerbang Lain', short_code: 'BBBBBBBB', scanned_at: '2026-10-17T03:00:00Z' });
  put({ id: 'own', device_id: 'NEW', event_ref: 'ev1', device_label: 'Gerbang B', short_code: 'NNNNNNNN', scanned_at: '2026-10-17T03:30:00Z' });
  const active = dev('NEW', 'ev1', 'Gerbang B');
  const statuses = (d) => Object.fromEntries(store.all().map((e) => [e.id, entryStatus(e, d, now)]));
  assert.equal(ORPHAN_MAX_AGE_MS, 6 * H);
  assert.deepEqual(statuses(null), { same: 'wait', legacy: 'wait', stale: 'stale', other: 'wait', own: 'wait' });
  assert.deepEqual(statuses(active), { same: 'adoptable', legacy: 'adoptable', stale: 'stale', other: 'other_event', own: 'own' });
  assert.equal(adoptOrphans(store, active, now), 2);
  assert.deepEqual(
    queueFor(s, active)
      .list()
      .map((e) => e.id)
      .sort(),
    ['legacy', 'own', 'same'],
  );
  const same = store.get('same');
  assert.deepEqual(
    [same.device_id, same.event_ref, same.device_label, same.origin_label, same.attempts, same.next_at, same.scanned_at],
    ['NEW', 'ev1', 'Gerbang B', 'Gerbang A', 0, 0, '2026-10-16T20:00:00Z'],
    'id dan waktu pindai dipertahankan, langsung jatuh tempo',
  );
  assert.equal(store.get('legacy').event_ref, 'ev1');
  assert.equal(store.get('legacy').adopted, true);
  assert.equal(store.get('own').adopted, undefined);
  // Format lama yang ternyata event lain (SALAH_EVENT) dicatat ke gagal kirim oleh pemanggil.
  assert.equal(adoptedMismatch(store.get('legacy'), scanOK('SALAH_EVENT')), true);
  assert.equal(adoptedMismatch(store.get('legacy'), scanOK('DUPLIKAT')), false, 'DUPLIKAT = sudah tercatat, aman');
  assert.equal(adoptedMismatch(store.get('own'), scanOK('SALAH_EVENT')), false, 'antrean sendiri mengikuti alur biasa');
  assert.equal(store.get('own').attempts, 3, 'entri milik sendiri tidak diubah');
  assert.equal(store.get('other').device_id, 'OLD2', 'event lain tidak pernah dikirim dengan perangkat ini');
  assert.equal(store.get('stale').device_id, 'OLD0');
  assert.equal(adoptOrphans(store, active, now), 0, 'idempoten');
  assert.equal(adoptOrphans(store, null, now), 0);
});

test('pasang ulang: antrean lama dikirim dengan kunci baru dan client_scan_id sama', () => {
  const s = new MemStorage();
  const store = new ScanStore(s);
  const failedList = new FailedScans(s, 'failed');
  queueFor(s, dev('D1', 'ev1', 'Gerbang A')).add({ id: 'u-1', code: 'Q'.repeat(32), scanned_at: '2026-10-17T02:00:00Z', created_at: 1 });
  // Kunci D1 hilang (tab ditutup di versi lama, atau dilepas); panitia memasang D2 untuk event yang sama.
  const devices = new DeviceStore(s, null);
  devices.save(dev('D2', 'ev1', 'Gerbang A2'));
  const d2 = devices.load(T0).device;
  assert.equal(adoptOrphans(store, d2, T0), 1);
  const q = queueFor(s, d2);
  const item = q.nextDue(T0);
  assert.deepEqual(scanRequestBody(item), { client_scan_id: 'u-1', scanned_at: '2026-10-17T02:00:00Z', code: 'Q'.repeat(32) });
  // Pass sudah tercatat dari kiriman lama: server menjawab DUPLIKAT (final, tidak dicatat dua kali).
  assert.equal(settleQueued(q, failedList, item, scanOK('DUPLIKAT'), { now: T0 }), 'result');
  assert.equal(store.all().length, 0);
  assert.equal(failedList.size(), 0);
});

test('layar pemindaian tertunda: kode pendek utuh, QR hanya 4 karakter akhir, status per entri', () => {
  const s = new MemStorage();
  const store = new ScanStore(s);
  const now = T0 + 2 * H;
  const active = dev('NEW', 'ev1', 'Gerbang B');
  const base = { device_id: 'NEW', event_ref: 'ev1', device_label: 'Gerbang B', next_at: 0 };
  store.put({ ...base, id: 'o', short_code: 'K7Q29MXA', scanned_at: '2026-10-17T02:12:00Z', created_at: 3, attempts: 2 });
  store.put({ ...base, id: 'q', origin_label: 'Gerbang A', code: `${'Z'.repeat(28)}WXYZ`, scanned_at: '2026-10-17T02:10:00Z', created_at: 1, attempts: 0 });
  store.put({ id: 'x', device_id: 'OLD2', event_ref: 'ev9', device_label: 'Gerbang Lain', short_code: 'ABCDEFGH', scanned_at: '2026-10-17T03:00:00Z', created_at: 2 });
  store.put({ id: 's', device_id: 'OLD0', event_ref: '', device_label: '', short_code: '12345678', scanned_at: '2026-10-16T19:00:00Z', created_at: 0 });
  const items = pendingList(store, active, now);
  assert.deepEqual(
    items.map((i) => [i.entry.id, i.status]),
    [
      ['s', 'stale'],
      ['q', 'own'],
      ['x', 'other_event'],
      ['o', 'own'],
    ],
    'terlama dulu',
  );
  const d = Object.fromEntries(items.map((i) => [i.entry.id, describePending(i)]));
  assert.deepEqual(d.o, { title: 'Kode K7Q2-9MXA, dipindai 17 Okt 2026 09.12 WIB', detail: 'Menunggu dikirim, sudah dicoba 2 kali.' });
  assert.deepEqual(d.q, { title: 'QR berakhiran WXYZ, dipindai 17 Okt 2026 09.10 WIB', detail: 'Menunggu dikirim. Dipindai di Gerbang A.' });
  assert.equal(d.x.title, 'Kode ABCD-EFGH, dipindai 17 Okt 2026 10.00 WIB');
  assert.equal(d.x.detail, 'Dari pemasangan lama (Gerbang Lain). Untuk event lain, tidak dikirim dengan perangkat ini.');
  assert.equal(d.s.detail, 'Dari pemasangan lama. Dipindai lebih dari 6 jam lalu, tidak dikirim otomatis.');
  assert.equal(JSON.stringify(d).includes('Z'.repeat(28)), false, 'kode QR penuh tidak tampil');
  assert.match(describePending({ entry: store.get('x'), status: 'wait' }).detail, /dipasang lagi untuk event yang sama/);
  for (const text of Object.values(d).flatMap((v) => [v.title, v.detail])) {
    assert.equal(/[\u2013\u2014]/.test(text), false, text);
  }
  assert.equal(queueStatusText(2, 0), '2 pemindaian menunggu dikirim');
  assert.equal(queueStatusText(2, 3), '2 menunggu dikirim, 3 dari pemasangan lama');
  assert.equal(queueStatusText(0, 1), '1 pemindaian dari pemasangan lama');
  assert.equal(queueStatusText(0, 0), 'Kosong');
  // "Hapus pemindaian lama" hanya menyentuh entri yang bukan milik perangkat aktif.
  assert.equal(removeOrphans(store, active), 2);
  assert.deepEqual(
    store
      .all()
      .map((e) => e.id)
      .sort(),
    ['o', 'q'],
  );
  assert.equal(removeOrphans(store, null), 2, 'tanpa perangkat: semua entri yatim');
});

test('peramban dalam aplikasi dikenali, peramban biasa tidak', () => {
  const inApp = [
    'Mozilla/5.0 (Linux; Android 13; SM-A515F Build/TP1A.220624.014; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/116.0.0.0 Mobile Safari/537.36',
    'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 Instagram 300.0.0.0',
    'Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Mobile Safari/537.36 [FB_IAB/FB4A;FBAV/400.0.0.0;]',
    'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 Safari Line/13.1.0',
    'Mozilla/5.0 (Linux; Android 12) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/110.0 Mobile Safari/537.36 musical_ly_2022 BytedanceWebview',
    'Mozilla/5.0 WhatsApp/2.23',
    // WebView generik iOS: tanpa token Safari/.
    'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148',
  ];
  for (const ua of inApp) assert.equal(isInAppBrowser(ua), true, ua);
  const browsers = [
    'Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Mobile Safari/537.36',
    'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1',
    'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/140.0.0.0 Mobile/15E148 Safari/604.1',
    'Mozilla/5.0 (Linux; Android 14; SM-S911B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/25.0 Chrome/121.0.0.0 Mobile Safari/537.36',
    'Mozilla/5.0 (Android 14; Mobile; rv:130.0) Gecko/130.0 Firefox/130.0',
    'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36',
  ];
  for (const ua of browsers) assert.equal(isInAppBrowser(ua), false, ua);
  // Aplikasi Layar Utama iOS juga tanpa token Safari/, tetapi bukan peramban dalam aplikasi.
  assert.equal(isInAppBrowser(inApp[6], { standalone: true }), false);
  assert.equal(isInAppBrowser(''), false);
  assert.equal(isInAppBrowser(undefined), false);
});

// ---------- BL-53: service worker dan manifest (sisi halaman) ----------

test('service worker didaftarkan lewat kebijakan Trusted Types dengan scope /absensi/', () => {
  const app = readFileSync(join(staticDir, 'js', 'app.js'), 'utf8');
  assert.match(app, /const SW_URL = '\/absensi\/sw\.js';/);
  assert.match(app, /createPolicy\('absensi-sw',/);
  assert.match(app, /if \(u !== SW_URL\) throw/, 'kebijakan hanya meloloskan SW_URL');
  assert.match(app, /\.register\(serviceWorkerURL\(\), \{ scope: BASE, updateViaCache: 'none' \}\)/);
  assert.equal(/\.register\(\s*['"`]/.test(app), false, 'tanpa string mentah ke register()');
  const css = readFileSync(join(staticDir, 'app.css'), 'utf8');
  assert.match(css, /html,\s*body\s*\{\s*overscroll-behavior-y:\s*none;/);
  const html = readFileSync(join(staticDir, 'index.html'), 'utf8');
  assert.match(html, /<link rel="manifest" href="\/absensi\/manifest\.webmanifest">/);
  assert.equal(/Kunci perangkat hanya tersimpan di tab ini/.test(html), false, 'teks lama sessionStorage');
});
