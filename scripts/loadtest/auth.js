// Skenario A (BL-39): lonjakan daftar akun lalu login, dari satu IP (Wi-Fi kampus/aula) atau
// banyak IP. Jalankan lewat scripts/loadtest/run.sh auth [satu-ip|banyak-ip]; cara membaca hasil
// ada di scripts/loadtest/README.md. Hanya untuk stack demo.
//
// Env: PENGGUNA (200), SEBARAN detik kedatangan (60; 0 = serentak), ALUR (keduanya|daftar|masuk),
// NOTICE_VERSION (1.0), AKUN_UJI (120 akun peserta001.. hasil `run.sh siapkan`).
import http from 'k6/http';
import { check, sleep } from 'k6';
import exec from 'k6/execution';
import { API, DEMO_PASSWORD, MODE, RUN_ID, TREND_STATS, catat, header, ringkasan, wajibSandi } from './lib/k6util.js';
import { akunUji, angka, emailUji, ipBanyak, ipSatu } from './lib/murni.mjs';

const PENGGUNA = angka(__ENV.PENGGUNA, 200, 1, 2000);
const SEBARAN = angka(__ENV.SEBARAN, 60, 0, 3600);
const ALUR = ['daftar', 'masuk'].includes(__ENV.ALUR) ? __ENV.ALUR : 'keduanya';
const NOTICE = __ENV.NOTICE_VERSION || '1.0';
const AKUN = angka(__ENV.AKUN_UJI, 120, 1, 999);
const BATAS = `${SEBARAN + 180}s`;

const scenarios = {};
if (ALUR !== 'masuk') {
  scenarios.daftar = {
    executor: 'per-vu-iterations', vus: PENGGUNA, iterations: 1, maxDuration: BATAS,
    exec: 'daftar', tags: { skenario: 'daftar' },
  };
}
if (ALUR !== 'daftar') {
  scenarios.masuk = {
    executor: 'per-vu-iterations', vus: PENGGUNA, iterations: 1, maxDuration: BATAS,
    // Setelah gelombang daftar selesai, agar waktu respons kedua alur tidak bercampur.
    startTime: ALUR === 'keduanya' ? `${SEBARAN + 90}s` : '0s',
    exec: 'masuk', tags: { skenario: 'masuk' },
  };
}

export const options = {
  scenarios,
  summaryTrendStats: TREND_STATS,
  thresholds: {
    // Harapan setelah penyetelan: api tidak tumbang (tanpa 5xx) dan antrean global endpoint
    // argon2id (gateway, maks. 5 detik) membuat p95 tetap di bawah 8 detik.
    galat_5xx: ['count==0'],
    'http_req_duration{name:register}': ['p(95)<8000'],
    'http_req_duration{name:login}': ['p(95)<8000'],
    // Ambang informasi (selalu lulus) agar angka per alur tampil di ringkasan.
    'ditolak_429_gateway{skenario:daftar}': ['count>=0'],
    'ditolak_429_gateway{skenario:masuk}': ['count>=0'],
    'ditolak_429_aplikasi{skenario:daftar}': ['count>=0'],
    'ditolak_429_aplikasi{skenario:masuk}': ['count>=0'],
    'checks{skenario:daftar}': ['rate>=0'],
    'checks{skenario:masuk}': ['rate>=0'],
  },
};

export function setup() {
  if (ALUR !== 'daftar') wajibSandi();
  console.log(`auth: mode ${MODE}, ${PENGGUNA} pengguna per alur, sebaran ${SEBARAN} dtk, alur ${ALUR}`);
}

function ipUntuk(indeks) {
  return MODE === 'banyak-ip' ? ipBanyak(indeks) : ipSatu(RUN_ID);
}

export function daftar() {
  const n = exec.scenario.iterationInTest + 1;
  sleep(Math.random() * SEBARAN);
  const body = {
    email: emailUji(RUN_ID, n, 0),
    password: `UjiBeban-${RUN_ID}-x`,
    full_name: `Uji Beban ${n}`,
    npm: '',
    adult_confirmed: true,
    privacy_notice_version: NOTICE,
    promotion_consent: false,
  };
  const res = http.post(`${API}/auth/register`, JSON.stringify(body), {
    headers: header(ipUntuk(n), { 'Content-Type': 'application/json' }),
    tags: { name: 'register' },
  });
  catat(res, { skenario: 'daftar' });
  check(res, { 'daftar diterima (202)': (r) => r.status === 202 });
}

export function masuk() {
  const n = exec.scenario.iterationInTest + 1;
  sleep(Math.random() * SEBARAN);
  const email = akunUji(((n - 1) % AKUN) + 1);
  const res = http.post(`${API}/auth/login`, JSON.stringify({ email, password: DEMO_PASSWORD }), {
    headers: header(ipUntuk(n), { 'Content-Type': 'application/json' }),
    tags: { name: 'login' },
  });
  catat(res, { skenario: 'masuk' });
  check(res, { 'masuk berhasil (200)': (r) => r.status === 200 });
}

export const handleSummary = ringkasan(`auth ${MODE}`);
