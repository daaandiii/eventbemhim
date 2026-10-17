// Uji logika verifikasi offline pemindai (BL-61). Jalankan dari root repo:
//   node --test absensi/web/tests/*.test.mjs
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

import {
  classifyPackResponse,
  clockOffset,
  CLOCK_SKEW_MIN_MS,
  conflictEntry,
  describeConflict,
  describeFailed,
  describePending,
  FailedScans,
  failedEntry,
  FailureWindow,
  indexOfflinePack,
  OFFLINE_DISMISS_MS,
  OFFLINE_MAX_AGE_MS,
  OFFLINE_PACK_PREFIX,
  OFFLINE_STALE_MS,
  OFFLINE_USE_PREFIX,
  offlineConflict,
  OfflineConflicts,
  offlineKey,
  offlineStatus,
  OfflineStore,
  offlineSupported,
  offlineUsable,
  offlineUseKeys,
  offlineVerdict,
  offlineView,
  PACK_MIN_GAP_MS,
  packRetryDelay,
  parseOfflinePack,
  retireQueue,
  ScanQueue,
  ScanStore,
  scanRequestBody,
  scanValue,
  serverUse,
  settleQueued,
  sha256Hex,
  toneFor,
  usedVerdict,
} from '../static/js/core.js';

const here = dirname(fileURLToPath(import.meta.url));
const staticDir = join(here, '..', 'static');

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

// Vektor yang sama dengan absensi/internal/service/offline_test.go.
const VEC_PASS_CODE = 'ABCDEFGHJKMNPQRSTVWXYZ0123456789';
const VEC_CODE_HASH = 'b93d45a3e2f3a36c';
const EVENT = '6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a11';
const VEC_SHORT = 'K7Q29MXA';
const VEC_TAG = 'a8bdb';
const VEC_SHORT_KEY = 'a8bdbff3691715ff';

// Isi paket dihitung terpisah dengan node:crypto, seperti server menghitungnya.
const sha = (s) => createHash('sha256').update(s).digest('hex');
const codeHash = (code) => sha(code).slice(0, 16);
const shortTag = (short, event = EVENT) => sha(`absensi-offline-v1:${event}:${short}`).slice(0, 5);

const T0 = Date.parse('2026-10-17T02:00:00Z'); // 09.00 WIB
const S = 1000;
const MIN = 60 * S;
const H = 60 * MIN;

const dev = (id, label, event = EVENT) => ({
  device_id: id,
  device_key: `kunci-${id}`,
  event_ref: event,
  label,
  valid_from: '2026-10-17T00:00:00Z',
  valid_until: '2026-10-17T12:00:00Z',
});
const DEVA = dev('dev-a', 'Gerbang A');
const DEVB = dev('dev-b', 'Gerbang B');

const T = {
  a: { code: VEC_PASS_CODE, short: VEC_SHORT },
  used: { code: 'kode-qr-offline-0000000000000002', short: 'AB12CD32' },
  revoked: { code: 'kode-qr-offline-0000000000000003', short: 'AB12CD33' },
  day2: { code: 'kode-qr-offline-0000000000000004', short: 'AB12CD34' },
  past: { code: 'kode-qr-offline-0000000000000005', short: 'AB12CD35' },
  panel: { code: 'kode-qr-offline-0000000000000006', short: 'AB12CD36' },
};

const pass = (t, status = 'active', window = 0, extra = {}) => ({
  code_hash: codeHash(t.code),
  short_tag: shortTag(t.short),
  window,
  status,
  ...extra,
});

function rawPack(device = DEVA, over = {}) {
  return {
    format: 1,
    event_ref: EVENT,
    device_id: device.device_id,
    version: '0123456789abcdef',
    generated_at: '2026-10-17T02:00:00Z',
    windows: [
      { valid_from: '2026-10-17T00:00:00Z', valid_until: '2026-10-17T12:00:00Z' },
      { valid_from: '2026-10-18T00:00:00Z', valid_until: '2026-10-18T12:00:00Z' },
      { valid_from: '2026-10-16T00:00:00Z', valid_until: '2026-10-16T12:00:00Z' },
    ],
    passes: [
      pass(T.a),
      pass(T.used, 'used', 0, { used_at: '2026-10-17T01:50:00Z', used_by: 'Gerbang B' }),
      pass(T.revoked, 'revoked'),
      pass(T.day2, 'active', 1),
      pass(T.past, 'active', 2),
      pass(T.panel, 'used', 0, { used_at: '2026-10-17T01:40:00Z', used_by: 'Panel panitia' }),
    ],
    ...over,
  };
}

const indexFor = (device = DEVA, over = {}) => indexOfflinePack(parseOfflinePack(rawPack(device, over), device));
const qrKey = (t) => offlineKey({ field: 'code', value: t.code });
const shortKey = (t) => offlineKey({ field: 'short_code', value: t.short }, EVENT);

const scanOK = (data) => ({ status: 200, ok: true, data: { message: '', ...data }, contentType: 'application/json; charset=utf-8', retryAfterMs: null });
const problem = (status, code) => ({
  status,
  ok: false,
  data: { type: 'x', title: 'x', status, code, detail: '', request_id: 'r' },
  contentType: 'application/problem+json',
  retryAfterMs: null,
});
const html = (status) => ({ status, ok: status >= 200 && status < 300, data: null, contentType: 'text/html', retryAfterMs: null });

// ---------- Hash ----------

test('hash offline sama dengan server (vektor bersama Go)', async () => {
  assert.equal(offlineSupported(), true, 'Node punya WebCrypto');
  assert.deepEqual(await offlineKey({ field: 'code', value: VEC_PASS_CODE }), { code: VEC_CODE_HASH });
  assert.deepEqual(await offlineKey({ field: 'short_code', value: VEC_SHORT }, EVENT), { tag: VEC_TAG, short: VEC_SHORT_KEY });
  assert.equal(await sha256Hex('abc'), sha('abc'));
  assert.equal(codeHash(VEC_PASS_CODE), VEC_CODE_HASH, 'fixture tes memakai rumus yang sama');
  assert.equal(shortTag(VEC_SHORT), VEC_TAG);
  // Kode pendek tanpa event, nilai kosong, atau field lain: tidak bisa diperiksa.
  assert.equal(await offlineKey({ field: 'short_code', value: VEC_SHORT }, ''), null);
  assert.equal(await offlineKey({ field: 'code', value: '' }), null);
  assert.equal(await offlineKey({ field: null }), null);
  assert.equal(await offlineKey(null), null);
  // Tanpa WebCrypto (konteks tidak aman): verifikasi offline tidak tersedia.
  assert.equal(offlineSupported(null), false);
  assert.equal(await sha256Hex('abc', null), null);
  assert.equal(await offlineKey({ field: 'code', value: VEC_PASS_CODE }, '', null), null);
  const broken = { digest: () => Promise.reject(new Error('gagal')) };
  assert.equal(await sha256Hex('abc', broken), null, 'galat WebCrypto tidak melempar');
  assert.deepEqual(scanValue({ code: 'X'.repeat(20) }), { field: 'code', value: 'X'.repeat(20) });
  assert.deepEqual(scanValue({ short_code: VEC_SHORT }), { field: 'short_code', value: VEC_SHORT });
  assert.equal(scanValue({}), null);
});

// ---------- Paket ----------

test('paket dari server divalidasi utuh, gagal tertutup', () => {
  const p = parseOfflinePack(rawPack(), DEVA);
  assert.equal(p.passes.length, 6);
  assert.deepEqual(p.passes[1], {
    code_hash: codeHash(T.used.code),
    short_tag: shortTag(T.used.short),
    window: 0,
    status: 'used',
    used_at: '2026-10-17T01:50:00Z',
    used_by: 'Gerbang B',
  });
  assert.equal(p.passes[0].used_at, undefined, 'pass aktif tanpa pemakai');
  assert.ok(parseOfflinePack(JSON.stringify(rawPack()), DEVA), 'string JSON');
  // Field tak dikenal dibuang.
  assert.equal(parseOfflinePack(rawPack(DEVA, { extra: 'x' }), DEVA).extra, undefined);
  const bad = [
    ['format lain', rawPack(DEVA, { format: 2 })],
    ['event lain', rawPack(DEVA, { event_ref: '6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a12' })],
    ['perangkat lain', rawPack(DEVB)],
    ['versi kosong', rawPack(DEVA, { version: '' })],
    ['generated_at rusak', rawPack(DEVA, { generated_at: 'kemarin' })],
    ['passes bukan array', rawPack(DEVA, { passes: {} })],
    ['jendela terbalik', rawPack(DEVA, { windows: [{ valid_from: '2026-10-17T12:00:00Z', valid_until: '2026-10-17T00:00:00Z' }] })],
    ['indeks jendela di luar', rawPack(DEVA, { passes: [{ ...pass(T.a), window: 9 }] })],
    ['indeks jendela bukan bulat', rawPack(DEVA, { passes: [{ ...pass(T.a), window: 0.5 }] })],
    ['code_hash huruf besar', rawPack(DEVA, { passes: [{ ...pass(T.a), code_hash: VEC_CODE_HASH.toUpperCase() }] })],
    ['code_hash pendek', rawPack(DEVA, { passes: [{ ...pass(T.a), code_hash: VEC_CODE_HASH.slice(1) }] })],
    ['short_tag rusak', rawPack(DEVA, { passes: [{ ...pass(T.a), short_tag: 'xyz12' }] })],
    ['status erased', rawPack(DEVA, { passes: [pass(T.a, 'erased')] })],
    ['entri null', rawPack(DEVA, { passes: [null] })],
  ];
  for (const [name, raw] of bad) assert.equal(parseOfflinePack(raw, DEVA), null, name);
  assert.equal(parseOfflinePack('{rusak', DEVA), null);
  assert.equal(parseOfflinePack(rawPack(), null), null);
  assert.equal(parseOfflinePack(rawPack(), { ...DEVA, event_ref: '' }), null, 'rekaman perangkat tanpa event');
});

// ---------- Putusan ----------

test('putusan offline mengikuti urutan classify server', async () => {
  const idx = indexFor();
  const v = async (t, now = T0, uses = {}) => offlineVerdict(idx, await qrKey(t), uses, now);
  assert.deepEqual(await v(T.a), { kind: 'lolos', entry: 0, unique: true });
  assert.deepEqual(await v(T.used), { kind: 'used', at: '2026-10-17T01:50:00Z', by: 'Gerbang B', self: false, entry: 1 });
  assert.deepEqual(await v(T.revoked), { kind: 'revoked', entry: 2 });
  assert.deepEqual(await v(T.day2), { kind: 'not_yet', from: '2026-10-18T00:00:00Z', entry: 3 });
  assert.deepEqual(await v(T.past), { kind: 'expired', until: '2026-10-16T12:00:00Z', entry: 4 });
  assert.equal((await v(T.panel)).by, 'Panel panitia');
  assert.deepEqual(await v({ code: 'kode-qr-tidak-ada-di-paket-0000001' }), { kind: 'unknown' });
  // Batas jendela sama dengan server: valid_from <= t < valid_until.
  assert.equal((await v(T.a, Date.parse('2026-10-17T00:00:00Z'))).kind, 'lolos');
  assert.equal((await v(T.a, Date.parse('2026-10-17T12:00:00Z'))).kind, 'expired');
  assert.equal((await v(T.a, Date.parse('2026-10-16T23:59:59Z'))).kind, 'not_yet');
  // Pass dicabut yang belum berlaku tetap "dicabut" (dicabut didahulukan).
  const revokedLater = indexFor(DEVA, { passes: [pass(T.revoked, 'revoked', 1)] });
  assert.equal(offlineVerdict(revokedLater, await qrKey(T.revoked), {}, T0).kind, 'revoked');
  // Kode pendek: dicocokkan lewat tag, tetapi tidak pernah lolos offline.
  assert.deepEqual(offlineVerdict(idx, await shortKey(T.a), {}, T0), { kind: 'short_check', entry: 0, unique: true });
  assert.equal(offlineVerdict(idx, await shortKey(T.used), {}, T0).kind, 'used');
  assert.equal(offlineVerdict(idx, await shortKey({ short: 'ZZZZZZZZ' }), {}, T0).kind, 'unknown');
});

test('pemakaian lokal: tiket yang sudah lolos di HP ini tidak lolos lagi, lintas QR dan kode pendek', async () => {
  const idx = indexFor();
  const s = new MemStorage();
  const store = new OfflineStore(s);
  const qa = await qrKey(T.a);
  const keysQR = offlineUseKeys(idx, qa);
  assert.deepEqual(keysQR, [`c:${VEC_CODE_HASH}`]);
  store.addUses('dev-a', keysQR, { at: new Date(T0).toISOString(), by: '' });
  const uses = store.uses('dev-a');
  // Dalam 30 dtk: sudah tercatat (netral), seperti ALREADY_RECORDED.
  assert.deepEqual(offlineVerdict(idx, qa, uses, T0 + 10 * S), { kind: 'recent', at: '2026-10-17T02:00:00.000Z' });
  assert.deepEqual(offlineVerdict(idx, qa, uses, T0 + 31 * S), { kind: 'used', at: '2026-10-17T02:00:00.000Z', by: '', self: true });
  // Kode pendek tiket yang sama: tag unik menunjuk entri yang sama.
  const sa = await shortKey(T.a);
  assert.deepEqual(offlineUseKeys(idx, sa), [`s:${VEC_SHORT_KEY}`, `c:${VEC_CODE_HASH}`]);
  assert.equal(offlineVerdict(idx, sa, uses, T0 + 40 * S).kind, 'used');
  // Sebaliknya: lolos lewat kode pendek, lalu QR tiket yang sama dipindai.
  const s2 = new OfflineStore(new MemStorage());
  s2.addUses('dev-a', offlineUseKeys(idx, sa), { at: new Date(T0).toISOString(), by: '' });
  assert.equal(offlineVerdict(idx, qa, s2.uses('dev-a'), T0 + 40 * S).kind, 'used');
  // Pemakaian dari jawaban server DUPLIKAT: perangkat lain.
  const s3 = new OfflineStore(new MemStorage());
  s3.addUses('dev-a', keysQR, serverUse({ result: 'DUPLIKAT', first_used_at: '2026-10-17T01:55:00Z', first_used_device_label: 'Gerbang C' }));
  assert.deepEqual(offlineVerdict(idx, qa, s3.uses('dev-a'), T0), { kind: 'used', at: '2026-10-17T01:55:00Z', by: 'Gerbang C', self: false });
  // Kode yang tidak ada di paket tetapi pernah VALID daring (pass baru): tetap tertolak sebagai sudah dipakai.
  const fresh = await qrKey({ code: 'kode-qr-pass-baru-000000000000001' });
  s3.addUses('dev-a', offlineUseKeys(idx, fresh), { at: new Date(T0).toISOString(), by: '' });
  assert.equal(offlineVerdict(idx, fresh, s3.uses('dev-a'), T0 + 5 * S).kind, 'recent');
  // Penolakan server selain DUPLIKAT menghapus tanda pemakaian.
  s3.removeUses('dev-a', keysQR);
  assert.equal(offlineVerdict(idx, qa, s3.uses('dev-a'), T0).kind, 'lolos');
  assert.equal(usedVerdict({ at: 'bukan-waktu', by: '' }, T0).kind, 'used', 'waktu rusak tidak pernah "baru saja"');
});

test('tag kode pendek dimiliki dua pass: perlu QR bila salah satu aktif, tanpa menandai entri', async () => {
  const tag = shortTag(T.a.short);
  // Pass lain yang kebetulan bertag sama (20 bit) dan sudah dipakai.
  const twin = { ...pass(T.used, 'used', 0, { used_at: '2026-10-17T01:50:00Z', used_by: 'Gerbang B' }), short_tag: tag };
  const idx = indexFor(DEVA, { passes: [twin, pass(T.a)] });
  const sa = await shortKey(T.a);
  assert.deepEqual(offlineVerdict(idx, sa, {}, T0), { kind: 'short_check', entry: 1, unique: false });
  assert.deepEqual(offlineUseKeys(idx, sa), [`s:${VEC_SHORT_KEY}`], 'entri ambigu tidak ditandai');
  // Tidak ada yang lolos: penolakan paling kuat (sudah dipakai) didahulukan.
  const both = indexFor(DEVA, { passes: [{ ...pass(T.revoked, 'revoked'), short_tag: tag }, twin] });
  assert.equal(offlineVerdict(both, sa, {}, T0).kind, 'used');
  const windows = indexFor(DEVA, { passes: [{ ...pass(T.past, 'active', 2), short_tag: tag }, { ...pass(T.revoked, 'revoked'), short_tag: tag }] });
  assert.equal(offlineVerdict(windows, sa, {}, T0).kind, 'revoked');
});

test('kode pendek karangan yang tagnya bertabrakan dengan pass aktif tidak pernah lolos offline', async () => {
  // Penyerang mendikte kode acak 8 karakter; peluang tag 20 bit cocok sekitar A/2^20.
  // Cari kode lain yang tagnya sama dengan tag pass aktif T.a (tabrakan nyata).
  const target = shortTag(T.a.short);
  const alphabet = '0123456789ABCDEFGHJKMNPQRSTVWXYZ';
  let forged = '';
  for (let n = 0; n < 1 << 26 && !forged; n += 1) {
    let c = '';
    for (let k = n, j = 0; j < 8; j += 1, k = Math.floor(k / 32)) c += alphabet[k % 32];
    if (c !== T.a.short && shortTag(c) === target) forged = c;
  }
  assert.ok(forged, 'kode tabrakan ditemukan');
  const idx = indexFor();
  const key = await shortKey({ short: forged });
  assert.equal(key.tag, target);
  const v = offlineVerdict(idx, key, {}, T0);
  assert.equal(v.kind, 'short_check');
  const view = offlineView(v);
  assert.notEqual(view.tone, 'offline');
  assert.equal(view.title, 'Minta QR tiket');
  assert.equal(view.autoDismissMs, 0);
  // QR tiket yang sama tetap lolos offline (awalan hash 64 bit).
  assert.equal(offlineVerdict(idx, await qrKey(T.a), {}, T0).kind, 'lolos');
});

test('tampilan offline tidak pernah Valid dan selalu menyebut keputusan offline', () => {
  const lolos = offlineView({ kind: 'lolos', entry: 0, unique: true });
  assert.deepEqual(lolos, {
    tone: 'offline',
    title: 'Lolos offline',
    detail: 'Tiket cocok dengan daftar offline di HP ini. Silakan masuk. Pemindaian dikirim ke server saat sinyal kembali.',
    autoDismissMs: OFFLINE_DISMISS_MS,
  });
  assert.equal(OFFLINE_DISMISS_MS, 2000);
  assert.equal(offlineView({ kind: 'recent', at: '' }).tone, 'neutral');
  assert.equal(offlineView({ kind: 'used', at: '2026-10-17T01:50:00Z', by: 'Gerbang B', self: false }).detail, 'Sudah dipakai pukul 08.50 WIB di Gerbang B.');
  assert.equal(offlineView({ kind: 'used', at: '2026-10-17T02:00:00Z', by: '', self: true }).detail, 'Sudah lolos pukul 09.00 WIB di HP ini.');
  assert.equal(offlineView({ kind: 'used', at: '', by: '', self: false }).detail, 'Tiket ini sudah dipakai sebelumnya.');
  assert.equal(offlineView({ kind: 'not_yet', from: '2026-10-18T00:00:00Z' }).detail, 'Tiket baru berlaku mulai 18 Okt 2026 07.00 WIB.');
  assert.equal(
    offlineView({ kind: 'expired', until: '2026-10-16T12:00:00Z' }).detail,
    'Masa berlaku tiket berakhir 16 Okt 2026 19.00 WIB. Arahkan ke meja panitia.',
  );
  const unknown = offlineView({ kind: 'unknown' }, { checkedAt: T0 });
  assert.equal(unknown.title, 'Tidak ada di daftar');
  assert.equal(unknown.detail, 'Kode ini tidak ada di daftar offline HP ini (diperbarui 17 Okt 2026 09.00 WIB). Arahkan ke meja panitia untuk dicek.');
  assert.deepEqual(offlineView({ kind: 'short_check', entry: 0, unique: true }), {
    tone: 'neutral',
    title: 'Minta QR tiket',
    detail: 'Kode pendek tidak bisa dipastikan tanpa sinyal. Pindai QR tiket peserta, atau arahkan ke meja panitia.',
    autoDismissMs: 0,
  });
  const kinds = ['lolos', 'short_check', 'recent', 'used', 'revoked', 'not_yet', 'expired', 'unknown'];
  for (const kind of kinds) {
    const view = offlineView({ kind, at: '2026-10-17T01:50:00Z', by: 'Gerbang B', from: '2026-10-18T00:00:00Z', until: '2026-10-16T12:00:00Z' });
    assert.notEqual(view.tone, 'valid', kind);
    assert.notEqual(view.title.toLowerCase(), 'valid', kind);
    assert.equal(/[–—]/.test(view.title + view.detail), false, `${kind}: dash`);
    assert.equal(view.autoDismissMs, kind === 'lolos' ? OFFLINE_DISMISS_MS : 0, kind);
  }
});

// ---------- Penyimpanan ----------

test('penyimpanan paket per perangkat: umur maksimal, 304, pangkas perangkat lama', () => {
  const s = new MemStorage();
  const store = new OfflineStore(s);
  const pack = parseOfflinePack(rawPack(), DEVA);
  const saved = store.save(DEVA, pack, { checkedAt: T0, offsetMs: 0 });
  assert.equal(saved.index.byCode.get(VEC_CODE_HASH), 0);
  const loaded = new OfflineStore(s).load(DEVA, T0 + H);
  assert.equal(loaded.pack.version, '0123456789abcdef');
  assert.equal(loaded.checkedAt, T0);
  assert.equal(loaded.index.byTag.get(VEC_TAG)[0], 0);
  assert.equal(OFFLINE_MAX_AGE_MS, 12 * H);
  assert.ok(store.load(DEVA, T0 + OFFLINE_MAX_AGE_MS), 'tepat 12 jam masih dipakai');
  assert.equal(store.load(DEVA, T0 + OFFLINE_MAX_AGE_MS + 1), null, 'lebih tua: tidak dipakai');
  assert.equal(store.load(DEVB, T0), null, 'perangkat lain');
  assert.equal(store.load(null, T0), null);
  // 304: isi sama, waktu konfirmasi diperbarui.
  assert.equal(store.touch(DEVA, T0 + 11 * H), true);
  assert.ok(store.load(DEVA, T0 + 20 * H));
  assert.equal(store.touch(DEVB, T0), false);
  // Rekaman rusak atau paket event lain di kunci perangkat ini: tidak dipakai.
  s.setItem(OFFLINE_PACK_PREFIX + 'dev-x', '{rusak');
  assert.equal(store.load(dev('dev-x', 'X'), T0), null);
  s.setItem(OFFLINE_PACK_PREFIX + 'dev-y', JSON.stringify({ pack: rawPack(dev('dev-y', 'Y')), checked_at: T0 }));
  assert.equal(store.load(dev('dev-y', 'Y', '6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a99'), T0), null);
  // Pangkas: hanya paket dan pemakaian perangkat aktif yang tersisa.
  store.addUses('dev-a', ['c:1'], { at: 't', by: '' });
  store.addUses('dev-b', ['c:2'], { at: 't', by: '' });
  store.save(DEVB, parseOfflinePack(rawPack(DEVB), DEVB), { checkedAt: T0 });
  store.prune('dev-a');
  const keys = [...s.m.keys()].sort();
  assert.deepEqual(keys, [OFFLINE_PACK_PREFIX + 'dev-a', OFFLINE_USE_PREFIX + 'dev-a'].sort());
  store.prune('');
  assert.equal(s.length, 0, 'perangkat dilepas: semua paket dibuang');
});

test('penyimpanan paket: penuh atau diblokir jatuh ke memori selama tab terbuka', () => {
  for (const storage of [throwingStorage(), null]) {
    const store = new OfflineStore(storage);
    store.save(DEVA, parseOfflinePack(rawPack(), DEVA), { checkedAt: T0 });
    assert.equal(store.load(DEVA, T0).pack.passes.length, 6);
    store.addUses('dev-a', ['c:abc'], { at: 't', by: 'X' });
    assert.deepEqual(store.uses('dev-a'), { 'c:abc': { at: 't', by: 'X' } });
    store.removeUses('dev-a', ['c:abc']);
    assert.deepEqual(store.uses('dev-a'), {});
    store.prune('');
    assert.equal(store.load(DEVA, T0), null);
  }
});

test('selisih jam HP dan server di bawah 1 menit diabaikan', () => {
  assert.equal(CLOCK_SKEW_MIN_MS, MIN);
  assert.equal(clockOffset('2026-10-17T02:00:00Z', T0 + 30 * S), 0, 'derau jaringan');
  assert.equal(clockOffset('2026-10-17T02:00:00Z', T0 + 90 * S), -90 * S, 'jam HP 90 dtk lebih cepat');
  assert.equal(clockOffset('2026-10-17T02:00:00Z', T0 - 2 * H), 2 * H, 'jam HP 2 jam terlambat');
  assert.equal(clockOffset('bukan-waktu', T0), 0);
  assert.equal(clockOffset('2026-10-17T02:00:00Z', NaN), 0);
});

test('respons unduhan paket: hanya jawaban absensi yang mengubah keadaan', () => {
  const ok = { status: 200, ok: true, data: rawPack(), contentType: 'application/json', retryAfterMs: null };
  assert.equal(classifyPackResponse(ok, false), 'pack');
  assert.equal(classifyPackResponse({ status: 304, ok: false, data: null, contentType: '' }, true), 'unchanged');
  assert.equal(classifyPackResponse({ status: 304, ok: false, data: null, contentType: '' }, false), 'retry', '304 tanpa paket di HP');
  assert.equal(classifyPackResponse(problem(401, 'DEVICE_REVOKED'), true), 'revoked');
  assert.equal(classifyPackResponse(html(401), true), 'retry', '401 HTML proxy tidak mencabut perangkat');
  assert.equal(classifyPackResponse(problem(422, 'OFFLINE_PACK_TOO_LARGE'), true), 'too_large');
  assert.equal(classifyPackResponse(problem(422, 'UNPROCESSABLE'), true), 'retry');
  assert.equal(classifyPackResponse(problem(429, 'RATE_LIMITED'), true), 'retry');
  assert.equal(classifyPackResponse(html(200), true), 'retry', 'portal Wi-Fi 200 HTML');
  assert.equal(classifyPackResponse(html(403), true), 'retry');
  assert.equal(classifyPackResponse({ status: 0, ok: false, data: null, contentType: '', error: 'timeout' }, true), 'retry');
  assert.equal(classifyPackResponse(null, true), 'retry');
  // Jeda percobaan ulang.
  assert.equal(packRetryDelay('too_large', 1), 30 * MIN);
  assert.equal(packRetryDelay('retry', 1), PACK_MIN_GAP_MS);
  assert.equal(packRetryDelay('retry', 2), 60 * S);
  assert.equal(packRetryDelay('retry', 4), 4 * MIN);
  assert.equal(packRetryDelay('retry', 5), 5 * MIN);
  assert.equal(packRetryDelay('retry', 99), 5 * MIN);
  assert.equal(packRetryDelay('retry', 1, 7 * S), PACK_MIN_GAP_MS, 'Retry-After pendek: jarak minimum');
  assert.equal(packRetryDelay('retry', 1, 2 * MIN), 2 * MIN);
  assert.equal(packRetryDelay('retry', 1, 3 * H), 5 * MIN);
});

test('jawaban server menjadi pemakaian lokal', () => {
  assert.deepEqual(serverUse({ result: 'VALID', scanned_at: '2026-10-17T02:00:05Z' }, 'x'), { at: '2026-10-17T02:00:05Z', by: '' });
  assert.deepEqual(serverUse({ result: 'VALID' }, '2026-10-17T02:00:00Z'), { at: '2026-10-17T02:00:00Z', by: '' });
  assert.deepEqual(serverUse({ result: 'ALREADY_RECORDED', first_used_at: '2026-10-17T01:59:50Z' }), { at: '2026-10-17T01:59:50Z', by: '' });
  assert.deepEqual(serverUse({ result: 'DUPLIKAT', first_used_at: 'w', first_used_device_label: 'Gerbang C' }), { at: 'w', by: 'Gerbang C' });
  assert.deepEqual(serverUse({ result: 'DUPLIKAT' }), { at: '', by: 'perangkat lain' });
  for (const r of ['DICABUT', 'TIDAK_DIKENAL', 'SALAH_EVENT', 'BELUM_DIBUKA', 'KEDALUWARSA', 'INVALID_FORMAT']) {
    assert.equal(serverUse({ result: r }), null, r);
  }
  assert.equal(serverUse(null), null);
});

test('kunci input manual offline: 10 kode tidak dikenal per menit', () => {
  const w = new FailureWindow(3, MIN);
  assert.equal(w.retryAfter(0), 0);
  w.record(0);
  w.record(10 * S);
  assert.equal(w.retryAfter(20 * S), 0);
  w.record(20 * S);
  assert.equal(w.retryAfter(30 * S), 30 * S, 'tunggu sampai kegagalan tertua keluar jendela');
  assert.equal(w.retryAfter(MIN), 0);
  assert.equal(new FailureWindow().limit, 10);
});

test('status daftar offline di beranda', () => {
  const offline = { pack: { passes: new Array(1234).fill(pass(T.a)) }, checkedAt: T0 };
  assert.deepEqual(offlineStatus({ device: false }, T0), { state: 'wait', text: 'Belum ada' });
  assert.deepEqual(offlineStatus({ device: true, supported: false, offline }, T0), { state: 'bad', text: 'Tidak didukung peramban ini' });
  assert.deepEqual(offlineStatus({ device: true, supported: true, offline }, T0), { state: 'ok', text: '1.234 tiket, diperbarui 09.00 WIB' });
  assert.equal(offlineStatus({ device: true, supported: true, offline }, T0 + OFFLINE_STALE_MS + 1).state, 'warn');
  assert.deepEqual(offlineStatus({ device: true, supported: true, offline: null, error: 'too_large' }, T0), {
    state: 'warn',
    text: 'Event terlalu besar, hanya daring',
  });
  assert.deepEqual(offlineStatus({ device: true, supported: true, offline: null, loading: true }, T0), { state: 'wait', text: 'Mengunduh' });
  assert.deepEqual(offlineStatus({ device: true, supported: true, offline: null }, T0), { state: 'warn', text: 'Belum diunduh' });
  // Paket kosong (pass belum tersinkron): tidak dipakai, gerbang kembali ke "Menunggu sinyal".
  const empty = { pack: { passes: [] }, checkedAt: T0 };
  assert.deepEqual(offlineStatus({ device: true, supported: true, offline: empty }, T0), { state: 'warn', text: 'Belum ada tiket, diperbarui 09.00 WIB' });
  assert.equal(offlineUsable(empty), false);
  assert.equal(offlineUsable(offline), true);
  assert.equal(offlineUsable(null), false);
  assert.equal(offlineUsable(new OfflineStore(new MemStorage()).save(DEVA, parseOfflinePack(rawPack(DEVA, { passes: [], windows: [] }), DEVA))), false);
});

// ---------- Sinkron dan duplikat lintas perangkat ----------

test('dua HP meloloskan tiket yang sama offline: HP kedua melihat duplikat lintas perangkat setelah sinkron', async () => {
  // Dua HP, penyimpanan masing-masing, paket yang sama.
  const phones = [DEVA, DEVB].map((d) => {
    const storage = new MemStorage();
    const off = new OfflineStore(storage).save(d, parseOfflinePack(rawPack(d), d), { checkedAt: T0 });
    return { d, storage, off, store: new OfflineStore(storage), queue: new ScanQueue(new ScanStore(storage), d), failed: new FailedScans(storage, 'failed'), conflicts: new OfflineConflicts(storage, 'konflik') };
  });
  const [A, B] = phones;
  const lolos = async (phone, id, at) => {
    const key = await qrKey(T.a);
    const v = offlineVerdict(phone.off.index, key, phone.store.uses(phone.d.device_id), at);
    assert.equal(v.kind, 'lolos', `${phone.d.label}: tanpa sinyal, belum tahu HP lain`);
    const keys = offlineUseKeys(phone.off.index, key);
    phone.store.addUses(phone.d.device_id, keys, { at: new Date(at).toISOString(), by: '' });
    phone.queue.add({ id, code: T.a.code, scanned_at: new Date(at).toISOString(), created_at: at, offline: 'lolos', offline_keys: keys });
  };
  await lolos(A, 'scan-a', T0 + 5 * MIN); // 09.05 WIB di Gerbang A
  await lolos(B, 'scan-b', T0 + 10 * MIN); // 09.10 WIB di Gerbang B
  // Kiriman ke server tidak membawa field offline (kontrak POST /scans tidak berubah).
  assert.deepEqual(Object.keys(scanRequestBody(B.queue.list()[0])).sort(), ['client_scan_id', 'code', 'scanned_at']);

  // A tersambung lebih dulu: VALID, bukan konflik.
  const itemA = A.queue.nextDue(Date.now());
  const rA = scanOK({ result: 'VALID', scanned_at: '2026-10-17T02:05:00Z' });
  assert.equal(settleQueued(A.queue, A.failed, itemA, rA), 'result');
  assert.equal(offlineConflict(itemA, rA), false);

  // B menyusul: server menjawab DUPLIKAT dengan pemakai pertama Gerbang A.
  const itemB = B.queue.nextDue(Date.now());
  const rB = scanOK({ result: 'DUPLIKAT', first_used_at: '2026-10-17T02:05:00Z', first_used_device_label: 'Gerbang A' });
  assert.equal(settleQueued(B.queue, B.failed, itemB, rB), 'result');
  assert.equal(B.queue.size(), 0, 'final: tidak dikirim ulang');
  assert.equal(offlineConflict(itemB, rB), true);
  B.conflicts.addAll([conflictEntry(itemB, rB.data, { deviceLabel: 'Gerbang B' }, T0 + 20 * MIN)]);
  const [c] = B.conflicts.sorted();
  assert.deepEqual(describeConflict(c), {
    title: 'QR berakhiran 6789, lolos offline 17 Okt 2026 09.10 WIB',
    detail: 'Duplikat lintas perangkat: tiket sudah dipakai pukul 09.05 WIB di Gerbang A. Perangkat: Gerbang B.',
  });
  assert.equal(JSON.stringify(B.conflicts.list()).includes(T.a.code), false, 'kode QR penuh tidak disimpan');
  assert.equal(new OfflineConflicts(B.storage, 'konflik').size(), 1, 'bertahan setelah muat ulang');

  // Pemakaian lokal B kini menunjuk Gerbang A: pindai ulang offline tampil "dipakai di Gerbang A".
  B.store.addUses('dev-b', itemB.offline_keys, serverUse(rB.data));
  const again = offlineVerdict(B.off.index, await qrKey(T.a), B.store.uses('dev-b'), T0 + 30 * MIN);
  assert.equal(offlineView(again).detail, 'Sudah dipakai pukul 09.05 WIB di Gerbang A.');
});

test('hasil sinkron: hanya lolos offline yang ditolak server yang perlu dicek', () => {
  const item = { id: 'x', short_code: 'AB12CD34', scanned_at: '2026-10-17T02:10:00Z', offline: 'lolos' };
  assert.equal(offlineConflict(item, scanOK({ result: 'VALID' })), false);
  assert.equal(offlineConflict(item, scanOK({ result: 'ALREADY_RECORDED' })), false);
  for (const r of ['DUPLIKAT', 'DICABUT', 'TIDAK_DIKENAL', 'SALAH_EVENT', 'BELUM_DIBUKA', 'KEDALUWARSA']) {
    assert.equal(offlineConflict(item, scanOK({ result: r })), true, r);
  }
  assert.equal(offlineConflict({ ...item, offline: undefined }, scanOK({ result: 'DUPLIKAT' })), false, 'antrean menunggu sinyal biasa');
  assert.equal(offlineConflict(item, html(403)), false, 'bukan jawaban absensi');
  assert.equal(offlineConflict(item, problem(404, 'NOT_FOUND')), false, 'gagal kirim punya daftar sendiri');
  const entry = (result, extra = {}) => conflictEntry(item, { result, message: 'Pesan server.', ...extra }, { deviceLabel: 'Gerbang B' }, T0);
  assert.equal(describeConflict(entry('DICABUT')).detail, 'Ditolak server: tiket sudah dicabut. Perangkat: Gerbang B.');
  assert.equal(describeConflict(entry('DICABUT')).title, 'Kode AB12-CD34, lolos offline 17 Okt 2026 09.10 WIB');
  assert.equal(describeConflict(entry('TIDAK_DIKENAL')).detail, 'Ditolak server: kode tidak dikenal. Perangkat: Gerbang B.');
  assert.equal(describeConflict(entry('APA_INI')).detail, 'Ditolak server: Pesan server. Perangkat: Gerbang B.');
  // Pemakai pertama perangkat ini sendiri: bukan lintas perangkat.
  assert.equal(
    describeConflict(entry('DUPLIKAT', { first_used_at: '2026-10-17T02:00:00Z', first_used_device_label: 'Gerbang B' })).detail,
    'Tiket ini ternyata sudah dipakai sebelumnya pukul 09.00 WIB. Perangkat: Gerbang B.',
  );
  const list = new OfflineConflicts(new MemStorage(), 'konflik');
  list.addAll([entry('DICABUT'), { ...entry('DUPLIKAT'), id: 'y', scanned_at: '2026-10-17T03:00:00Z' }]);
  assert.deepEqual(
    list.sorted().map((e) => e.id),
    ['y', 'x'],
    'terbaru dulu',
  );
  for (const e of list.list()) {
    const d = describeConflict(e);
    assert.equal(/[–—]/.test(d.title + d.detail), false);
  }
});

test('antrean dan gagal kirim menandai pemindaian yang sudah lolos offline', () => {
  const base = { device_id: 'dev-a', event_ref: EVENT, device_label: 'Gerbang A', next_at: 0, scanned_at: '2026-10-17T02:12:00Z', created_at: 1 };
  const e = { ...base, id: 'o', short_code: 'K7Q29MXA', offline: 'lolos', attempts: 0 };
  assert.equal(describePending({ entry: e, status: 'own' }).detail, 'Lolos offline, menunggu dikirim.');
  assert.equal(describePending({ entry: { ...e, attempts: 2 }, status: 'own' }).detail, 'Lolos offline, menunggu dikirim, sudah dicoba 2 kali.');
  assert.equal(describePending({ entry: { ...e, offline: undefined }, status: 'own' }).detail, 'Menunggu dikirim.');
  // Perangkat dicabut sebelum terkirim: peserta sudah masuk tetapi kehadiran belum tercatat.
  const s = new MemStorage();
  const q = new ScanQueue(new ScanStore(s), DEVA);
  q.add({ id: 'a', code: T.a.code, scanned_at: '2026-10-17T02:12:00Z', created_at: 1, offline: 'lolos', offline_keys: [`c:${VEC_CODE_HASH}`] });
  assert.equal(q.list()[0].offline, 'lolos', 'tanda offline ikut tersimpan di antrean');
  const failed = new FailedScans(s, 'failed');
  retireQueue(q, failed, { status: 401, problem: { code: 'DEVICE_REVOKED' }, deviceLabel: 'Gerbang A' });
  const [f] = failed.list();
  assert.equal(f.offline, true);
  assert.equal(
    describeFailed(f).detail,
    'Perangkat dicabut panitia sebelum pemindaian ini terkirim. Peserta sudah lolos offline, tetapi kehadirannya belum tercatat di server. Perangkat: Gerbang A.',
  );
  assert.equal(failedEntry({ id: 'b', short_code: 'X' }, {}, 0).offline, undefined);
});

// ---------- Suara dan aset ----------

test('nada lolos offline beda dari VALID dan dari penolakan', () => {
  const offline = toneFor('offline');
  const hz = (seq) => seq.filter((n) => n.hz > 0).map((n) => n.hz);
  assert.ok(offline.length > 0);
  assert.notDeepEqual(offline, toneFor('valid'));
  assert.ok(Math.min(...hz(offline)) > Math.max(...hz(toneFor('rejected'))), 'tetap terdengar "diterima"');
  assert.ok(Math.max(...hz(offline)) < Math.min(...hz(toneFor('valid'))), 'lebih rendah dari VALID');
  for (const n of offline) assert.ok(n.ms > 0 && n.ms <= 400 && n.gain > 0 && n.gain <= 0.5);
});

test('aset UI memuat status, kartu hasil sinkron, dan warna lolos offline', () => {
  const html = readFileSync(join(staticDir, 'index.html'), 'utf8');
  for (const id of ['st-offline', 'conflict-card', 'conflict-list', 'btn-conflict-clear']) assert.match(html, new RegExp(`id="${id}"`), id);
  assert.match(html, /class="result-icon icon-offline"/);
  const css = readFileSync(join(staticDir, 'app.css'), 'utf8');
  assert.match(css, /--sc-offline: #155E63;/);
  assert.match(css, /\.result\[data-tone="offline"\] \{\s*background: var\(--sc-offline\);/);
  assert.match(css, /\.result\[data-tone="offline"\] \.icon-offline/);
  const app = readFileSync(join(staticDir, 'js', 'app.js'), 'utf8');
  assert.match(app, /'\/scans\/offline-pack'/);
  assert.match(app, /method: 'GET'/);
});
