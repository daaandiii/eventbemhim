// Helper k6 bersama skenario uji beban (BL-39). Parameter lewat env (diisi scripts/loadtest/run.sh).
import http from 'k6/http';
import { sleep } from 'k6';
import { Counter } from 'k6/metrics';
import { asal429, bersihkan, ringkas } from './murni.mjs';

export const BASE_URL = (__ENV.BASE_URL || 'http://127.0.0.1:3017').replace(/\/+$/, '');
export const API = `${BASE_URL}/api/v1`;
export const RUN_ID = __ENV.RUN_ID || 'lokal';
// satu-ip: semua VU memakai satu alamat (Wi-Fi kampus/NAT); banyak-ip: alamat per VU.
// Alamat dikirim lewat X-Real-IP dan hanya berlaku bila k6 menembak gateway langsung dari
// posisi proxy tepercaya (127.0.0.1:<port gateway> di host yang sama).
export const MODE = __ENV.MODE === 'banyak-ip' ? 'banyak-ip' : 'satu-ip';
export const DEMO_PASSWORD = __ENV.DEMO_PASSWORD || '';

// Penolakan dan galat per sumber, bertag skenario (dibaca di ringkasan dan ambang).
export const ditolakGateway = new Counter('ditolak_429_gateway');
export const ditolakAplikasi = new Counter('ditolak_429_aplikasi');
export const galat5xx = new Counter('galat_5xx');
export const galatJaringan = new Counter('galat_jaringan');

/** header JSON standar, plus X-Real-IP bila ip diisi. */
export function header(ip, extra) {
  const h = Object.assign({ Accept: 'application/json' }, extra || {});
  if (ip) h['X-Real-IP'] = ip;
  return h;
}

/** catat mengelompokkan respons: 429 (gateway/aplikasi), 5xx, dan galat jaringan. */
export function catat(res, tags) {
  if (res.status === 429) {
    const a = asal429(res.status, res.body);
    const t = Object.assign({}, tags, { kode: a.kode });
    if (a.sumber === 'gateway') ditolakGateway.add(1, t);
    else ditolakAplikasi.add(1, t);
  } else if (res.status >= 500) {
    galat5xx.add(1, Object.assign({}, tags, { status: String(res.status) }));
  } else if (res.status === 0) {
    galatJaringan.add(1, tags);
  }
}

/**
 * masuk: login untuk persiapan (setup/teardown), dengan percobaan ulang saat 429 (Retry-After),
 * 5xx, atau galat jaringan. Mengembalikan badan TokenResponse, atau null bila ditolak (mis. akun
 * uji belum disiapkan).
 */
export function masuk(email, password, ip) {
  for (let i = 0; i < 30; i++) {
    const res = http.post(`${API}/auth/login`, JSON.stringify({ email, password }), {
      headers: header(ip, { 'Content-Type': 'application/json' }),
      tags: { skenario: 'persiapan', name: 'login-persiapan' },
    });
    if (res.status === 200) return res.json();
    if (res.status === 429 || res.status >= 500 || res.status === 0) {
      const tunggu = Number(res.headers['Retry-After']) || Math.min(2 + i, 10);
      sleep(Math.min(tunggu, 30));
      continue;
    }
    return null;
  }
  return null;
}

/** wajibSandi menghentikan uji sejak awal bila DEMO_PASSWORD tidak diteruskan run.sh. */
export function wajibSandi() {
  if (!DEMO_PASSWORD) {
    throw new Error('DEMO_PASSWORD kosong: jalankan lewat scripts/loadtest/run.sh (membaca .env stack demo)');
  }
}

/** ringkasan membuat handleSummary: teks ke stdout dan JSON (tanpa setup_data) ke SUMMARY_FILE. */
export function ringkasan(judul) {
  return function handleSummary(data) {
    const out = { stdout: ringkas(data, judul) };
    if (__ENV.SUMMARY_FILE) out[__ENV.SUMMARY_FILE] = JSON.stringify(bersihkan(data), null, 2);
    return out;
  };
}

// Persentil yang dihitung untuk semua Trend.
export const TREND_STATS = ['avg', 'min', 'med', 'max', 'p(90)', 'p(95)', 'p(99)'];
