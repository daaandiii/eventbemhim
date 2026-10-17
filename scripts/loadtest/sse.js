// Skenario C (BL-39): KONEKSI koneksi SSE (/api/v1/stream) terbuka bersamaan, dibuka bertahap
// selama NAIK detik lalu ditahan TAHAN detik, sambil probe GET /api/v1/events 2 r/s mengukur
// waktu respons API selama koneksi terbuka. Satu IP = semua peserta di Wi-Fi tempat acara.
// Hanya untuk stack demo; akun uji disiapkan `run.sh siapkan` (maks. 3 stream per akun di api).
//
// Env: KONEKSI (300), PER_AKUN (3), NAIK detik (60), TAHAN detik (180).
// Catatan: k6 mencatat "request timeout" untuk setiap koneksi yang ditahan sampai TAHAN; itu
// hasil yang diharapkan (dihitung sse_tertahan), bukan galat.
import http from 'k6/http';
import { check, sleep } from 'k6';
import exec from 'k6/execution';
import { Counter, Trend } from 'k6/metrics';
import { API, BASE_URL, DEMO_PASSWORD, MODE, RUN_ID, TREND_STATS, catat, header, masuk, ringkasan, wajibSandi } from './lib/k6util.js';
import { akunUji, angka, ipBanyak, ipSatu, kelasSSE } from './lib/murni.mjs';

const KONEKSI = angka(__ENV.KONEKSI, 300, 1, 5000);
const PER_AKUN = angka(__ENV.PER_AKUN, 3, 1, 3);
const NAIK = angka(__ENV.NAIK, 60, 0, 1800);
const TAHAN = angka(__ENV.TAHAN, 180, 10, 3000);
const AKUN = Math.ceil(KONEKSI / PER_AKUN);

const hasil = {
  tertahan: new Counter('sse_tertahan'),
  ditolak_gateway: new Counter('sse_ditolak_gateway'),
  ditolak_api: new Counter('sse_ditolak_api'),
  tiket_ditolak: new Counter('sse_tiket_ditolak'),
  putus_dini: new Counter('sse_putus_dini'),
  galat: new Counter('sse_galat'),
};
const tiketGagal = new Counter('sse_tiket_gagal');
const lamaTertahan = new Trend('sse_lama_tertahan', true);

export const options = {
  scenarios: {
    sse: {
      executor: 'per-vu-iterations', vus: KONEKSI, iterations: 1, maxDuration: `${NAIK + TAHAN + 120}s`,
      exec: 'tahan', tags: { skenario: 'sse' },
    },
    probe: {
      executor: 'constant-arrival-rate', rate: 2, timeUnit: '1s', duration: `${NAIK + TAHAN}s`,
      preAllocatedVUs: 4, maxVUs: 40, exec: 'probe', tags: { skenario: 'probe' },
    },
  },
  setupTimeout: '20m',
  summaryTrendStats: TREND_STATS,
  thresholds: {
    // Semua koneksi tertahan; API tetap responsif selama koneksi terbuka.
    sse_tertahan: [`count>=${KONEKSI}`],
    'http_req_duration{name:probe-events}': ['p(95)<1000'],
    'http_req_duration{name:stream-ticket}': ['p(95)<2000'],
    galat_5xx: ['count==0'],
  },
};

function ipUntuk(indeks) {
  return MODE === 'banyak-ip' ? ipBanyak(indeks) : ipSatu(RUN_ID);
}

export function setup() {
  wajibSandi();
  const token = [];
  for (let i = 1; i <= AKUN; i++) {
    // Login persiapan memakai alamat berbeda per akun bila header dipercaya (lebih cepat),
    // tidak termasuk yang diukur.
    const t = masuk(akunUji(i), DEMO_PASSWORD, ipBanyak(i));
    if (!t) throw new Error(`login ${akunUji(i)} gagal: jalankan scripts/loadtest/run.sh siapkan (butuh ${AKUN} akun uji)`);
    token.push(t.access_token);
  }
  console.log(`sse: ${KONEKSI} koneksi (${PER_AKUN} per akun, ${AKUN} akun), naik ${NAIK} dtk, tahan ${TAHAN} dtk, mode ${MODE}`);
  return { token };
}

export function tahan(data) {
  const i = exec.scenario.iterationInTest;
  sleep((NAIK * i) / KONEKSI);
  const ip = ipUntuk(i + 1);
  const tok = data.token[Math.floor(i / PER_AKUN)];
  const t = http.post(`${API}/stream/ticket`, null, {
    headers: header(ip, { Authorization: `Bearer ${tok}` }),
    tags: { name: 'stream-ticket' },
  });
  catat(t, { skenario: 'sse' });
  if (t.status !== 201) {
    tiketGagal.add(1, { status: String(t.status) });
    return;
  }
  let url = '';
  try {
    url = String(t.json('url') || '');
  } catch (e) {
    url = '';
  }
  if (!url.startsWith('/api/v1/stream?')) url = `/api/v1/stream?ticket=${encodeURIComponent(t.json('ticket'))}`;
  const mulai = Date.now();
  const res = http.get(`${BASE_URL}${url}`, {
    headers: header(ip, { Accept: 'text/event-stream' }),
    timeout: `${TAHAN}s`,
    tags: { name: 'stream' },
  });
  const durasiMs = Date.now() - mulai;
  if (res.status === 429 || res.status >= 500) catat(res, { skenario: 'sse' });
  const kelas = kelasSSE({ status: res.status, kodeGalat: res.error_code, durasiMs, tahanMs: TAHAN * 1000, body: res.body });
  hasil[kelas].add(1);
  if (kelas === 'tertahan') lamaTertahan.add(durasiMs);
}

export function probe() {
  const n = exec.scenario.iterationInTest;
  // Banyak IP: probe dari alamat sendiri; satu IP: ikut alamat Wi-Fi yang sama.
  const ip = MODE === 'banyak-ip' ? ipBanyak(5000 + (n % 50)) : ipSatu(RUN_ID);
  const res = http.get(`${API}/events`, { headers: header(ip), tags: { name: 'probe-events' } });
  catat(res, { skenario: 'probe' });
  check(res, { 'daftar event 200 selama SSE terbuka': (r) => r.status === 200 });
}

export const handleSummary = ringkasan(`sse ${KONEKSI} koneksi ${MODE}`);
