// Uji fungsi murni skenario k6: node --test scripts/loadtest/tests/murni.test.mjs
import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  K6_TIMEOUT,
  akunUji,
  angka,
  asal429,
  bersihkan,
  emailUji,
  hash32,
  ipBanyak,
  ipSatu,
  kelasSSE,
  kodeSintetis,
  ringkas,
  slug,
  uuid4,
} from '../lib/murni.mjs';

test('angka: bawaan untuk kosong/rusak, dijepit ke batas', () => {
  assert.equal(angka(undefined, 200, 1, 2000), 200);
  assert.equal(angka('', 200, 1, 2000), 200);
  assert.equal(angka('abc', 200, 1, 2000), 200);
  assert.equal(angka('-5', 200, 1, 2000), 200);
  assert.equal(angka(' 30 ', 200, 1, 2000), 30);
  assert.equal(angka('0', 200, 1, 2000), 1);
  assert.equal(angka('99999', 200, 1, 2000), 2000);
});

test('ipBanyak: 256 VU pertama di /24 berbeda, semua di 198.18.0.0/16', () => {
  const jaringan = new Set();
  for (let i = 1; i <= 256; i++) {
    const ip = ipBanyak(i);
    assert.match(ip, /^198\.18\.\d{1,3}\.\d{1,3}$/);
    jaringan.add(ip.split('.').slice(0, 3).join('.'));
  }
  assert.equal(jaringan.size, 256);
  assert.equal(ipBanyak(1), '198.18.0.1');
  assert.equal(ipBanyak(257), '198.18.0.2');
  assert.equal(ipBanyak(0), '198.18.0.1');
  for (const ip of [ipBanyak(1), ipBanyak(70000)]) {
    for (const oktet of ip.split('.')) assert.ok(Number(oktet) >= 0 && Number(oktet) <= 255, ip);
  }
});

test('ipSatu: stabil per run, di 198.19.0.0/16, berbeda antar-run', () => {
  assert.equal(ipSatu('20261017t100000z'), ipSatu('20261017t100000z'));
  assert.match(ipSatu('x'), /^198\.19\.\d{1,3}\.10$/);
  const beda = new Set(['a', 'b', 'c', 'd', 'e', 'f'].map(ipSatu));
  assert.ok(beda.size > 1);
  assert.equal(hash32(''), 0x811c9dc5);
});

test('email dan akun uji', () => {
  assert.equal(slug('2026-10-17T10:00:00Z'), '20261017t100000z');
  assert.equal(slug('!!!'), 'run');
  assert.equal(emailUji('2026-10-17T10:00Z', 7, 0), 'ub-20261017t1000z-7-0@example.com');
  assert.equal(akunUji(1), 'peserta001@example.com');
  assert.equal(akunUji(120), 'peserta120@example.com');
});

test('asal429: gateway vs aplikasi', () => {
  assert.equal(asal429(200, '{}'), null);
  assert.deepEqual(asal429(429, '{"error":"rate_limited","message":"Terlalu banyak"}'), { sumber: 'gateway', kode: 'rate_limited' });
  assert.deepEqual(asal429(429, '{"type":"/problems/rate-limited","code":"RATE_LIMITED"}'), { sumber: 'aplikasi', kode: 'RATE_LIMITED' });
  assert.deepEqual(asal429(429, '{"code":"too_many_streams"}'), { sumber: 'aplikasi', kode: 'too_many_streams' });
  assert.deepEqual(asal429(429, '<html>429</html>'), { sumber: 'lain', kode: 'tidak_dikenal' });
  assert.deepEqual(asal429(429, null), { sumber: 'lain', kode: 'tidak_dikenal' });
});

test('kelasSSE: tertahan, ditolak, putus dini, galat', () => {
  const tahanMs = 180000;
  assert.equal(kelasSSE({ status: 0, kodeGalat: K6_TIMEOUT, durasiMs: 180050, tahanMs }), 'tertahan');
  assert.equal(kelasSSE({ status: 200, kodeGalat: K6_TIMEOUT, durasiMs: 170000, tahanMs }), 'tertahan');
  assert.equal(kelasSSE({ status: 0, kodeGalat: K6_TIMEOUT, durasiMs: 1000, tahanMs }), 'galat');
  assert.equal(kelasSSE({ status: 429, body: '{"error":"rate_limited"}', durasiMs: 5, tahanMs }), 'ditolak_gateway');
  assert.equal(kelasSSE({ status: 429, body: '{"code":"too_many_streams"}', durasiMs: 5, tahanMs }), 'ditolak_api');
  assert.equal(kelasSSE({ status: 401, durasiMs: 5, tahanMs }), 'tiket_ditolak');
  assert.equal(kelasSSE({ status: 200, kodeGalat: 0, durasiMs: 30000, tahanMs }), 'putus_dini');
  assert.equal(kelasSSE({ status: 502, durasiMs: 5, tahanMs }), 'galat');
});

test('uuid4: format RFC 4122 versi 4', () => {
  const u = uuid4(new Uint8Array(16).fill(0xff));
  assert.match(u, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  assert.match(uuid4([1, 2, 3]), /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
});

test('kodeSintetis: 32 karakter ASCII cetak tanpa spasi (lolos ValidPassCode absensi)', () => {
  const k = kodeSintetis(new Uint8Array(32).map((_, i) => i * 7));
  assert.equal(k.length, 32);
  assert.match(k, /^UB-[A-Z0-9]{29}$/);
  assert.equal(kodeSintetis([]).length, 32);
});

test('bersihkan: setup_data (token, kunci perangkat) tidak ikut ke berkas', () => {
  const data = { metrics: {}, setup_data: { token: ['rahasia'], kunci: ['kunci-perangkat'] } };
  const b = bersihkan(data);
  assert.equal(b.setup_data, undefined);
  assert.ok(!JSON.stringify(b).includes('rahasia'));
  assert.ok(data.setup_data, 'data asli tidak diubah');
});

test('ringkas: persentil per nama permintaan, penghitung, dan ambang', () => {
  const data = {
    state: { testRunDurationMs: 65000 },
    metrics: {
      http_reqs: { type: 'counter', values: { count: 420 } },
      'http_req_duration{name:login}': {
        type: 'trend',
        values: { med: 120, 'p(95)': 1500, 'p(99)': 4200, max: 5100 },
        thresholds: { 'p(95)<8000': { ok: true } },
      },
      ditolak_429_gateway: { type: 'counter', values: { count: 12 } },
      galat_5xx: { type: 'counter', values: { count: 0 }, thresholds: { 'count==0': { ok: true } } },
      sse_tertahan: { type: 'counter', values: { count: 250 }, thresholds: { 'count>=300': { ok: false } } },
      'checks{skenario:masuk}': { type: 'rate', values: { rate: 0.95, passes: 190, fails: 10 } },
    },
  };
  const t = ringkas(data, 'auth satu-ip');
  assert.match(t, /== Ringkasan uji beban: auth satu-ip/);
  assert.match(t, /Durasi: 65 detik/);
  assert.match(t, /Permintaan HTTP: 420/);
  assert.match(t, /\{name:login\}: 120 ms \/ 1\.50 s \/ 4\.20 s \/ 5\.10 s/);
  assert.match(t, /ditolak_429_gateway: 12/);
  assert.match(t, /checks\{skenario:masuk\}: 95\.0% lulus \(190 lulus, 10 gagal\)/);
  assert.match(t, /GAGAL sse_tertahan: count>=300/);
  assert.match(t, /LULUS galat_5xx: count==0/);
  assert.equal(ringkas({}, 'kosong'), '== Ringkasan uji beban: kosong\n');
});
