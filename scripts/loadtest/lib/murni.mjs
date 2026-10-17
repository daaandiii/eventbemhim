// Fungsi murni untuk skenario k6 (tanpa modul k6), sehingga bisa diuji dengan
// `node --test scripts/loadtest/tests/murni.test.mjs`. Dipakai auth.js, gerbang.js, sse.js.

/** angka membaca bilangan bulat dari env dengan batas; nilai kosong/rusak = bawaan. */
export function angka(nilai, bawaan, min, max) {
  const s = String(nilai ?? '').trim();
  if (!/^\d+$/.test(s)) return bawaan;
  const n = Number(s);
  if (n < min) return min;
  if (n > max) return max;
  return n;
}

/** hash32 = FNV-1a 32 bit (stabil lintas runtime). */
export function hash32(s) {
  let h = 0x811c9dc5;
  for (const ch of String(s)) {
    h ^= ch.codePointAt(0) & 0xff;
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  return h >>> 0;
}

/**
 * ipBanyak: alamat klien tiruan untuk mode banyak IP dari rentang benchmark 198.18.0.0/16
 * (RFC 2544, bukan alamat internet sungguhan, tetapi dianggap publik oleh api sehingga batas
 * per jaringan /24 berlaku). Indeks 1..256 masing-masing di /24 berbeda.
 */
export function ipBanyak(indeks) {
  const i = Math.max(1, Math.floor(Number(indeks) || 1)) - 1;
  return `198.18.${i % 256}.${1 + (Math.floor(i / 256) % 254)}`;
}

/** ipSatu: satu alamat tiruan per run (198.19.0.0/16), seperti satu NAT Wi-Fi kampus. */
export function ipSatu(runId) {
  return `198.19.${hash32(runId) % 256}.10`;
}

/** slug: huruf kecil dan angka saja (aman untuk email dan label). */
export function slug(s) {
  return String(s ?? '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '')
    .slice(0, 24) || 'run';
}

/** emailUji: alamat unik per iterasi; domain example.com disuppress mailer (reserved_domain). */
export function emailUji(runId, vu, iterasi) {
  return `ub-${slug(runId)}-${vu}-${iterasi}@example.com`;
}

/** akunUji: akun peserta massal hasil seed (peserta001..), disiapkan `run.sh siapkan`. */
export function akunUji(n) {
  return `peserta${String(n).padStart(3, '0')}@example.com`;
}

function bacaJSON(body) {
  if (typeof body !== 'string' || body === '') return null;
  try {
    return JSON.parse(body);
  } catch {
    return null;
  }
}

/**
 * asal429: sumber penolakan 429. Gateway menjawab {"error":"rate_limited"} (@gw_rate_limited);
 * aplikasi menjawab problem+json dengan field code (RATE_LIMITED, LOGIN_THROTTLED,
 * too_many_streams, MANUAL_ENTRY_LOCKED, ...).
 */
export function asal429(status, body) {
  if (status !== 429) return null;
  const j = bacaJSON(body);
  if (j && j.error === 'rate_limited') return { sumber: 'gateway', kode: 'rate_limited' };
  if (j && typeof j.code === 'string') return { sumber: 'aplikasi', kode: j.code };
  return { sumber: 'lain', kode: 'tidak_dikenal' };
}

/** Kode galat k6 untuk batas waktu permintaan (dokumentasi k6: 1050 = request timeout). */
export const K6_TIMEOUT = 1050;

/**
 * kelasSSE: hasil satu koneksi SSE yang sengaja ditahan sampai batas waktu k6.
 * tertahan = koneksi bertahan sampai batas (>= 90% tahanMs) lalu diputus k6 (hasil yang diharapkan);
 * putus_dini = server menutup stream sebelum waktunya (mis. api restart).
 */
export function kelasSSE({ status, kodeGalat, durasiMs, tahanMs, body }) {
  if (status === 429) {
    const a = asal429(status, body);
    return a && a.sumber === 'gateway' ? 'ditolak_gateway' : 'ditolak_api';
  }
  if (status === 401) return 'tiket_ditolak';
  const cukupLama = durasiMs >= 0.9 * tahanMs;
  if ((status === 200 || status === 0) && kodeGalat === K6_TIMEOUT && cukupLama) return 'tertahan';
  if (status === 200) return 'putus_dini';
  return 'galat';
}

/** uuid4 dari 16 byte acak (Uint8Array/array). */
export function uuid4(bytes) {
  const b = Array.from(bytes).slice(0, 16);
  while (b.length < 16) b.push(0);
  b[6] = (b[6] & 0x0f) | 0x40;
  b[8] = (b[8] & 0x3f) | 0x80;
  const h = b.map((x) => (x & 0xff).toString(16).padStart(2, '0')).join('');
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

const ABJAD = 'ABCDEFGHJKMNPQRSTVWXYZ0123456789';

/**
 * kodeSintetis: isi QR tiruan 32 karakter (format lolos ValidPassCode absensi, tetapi tidak
 * terdaftar) sehingga setiap pindaian menempuh jalur penuh: hash, cari pass, simpan scan,
 * hasil "tidak dikenal". Tidak ada peserta yang tercatat hadir.
 */
export function kodeSintetis(bytes) {
  const b = Array.from(bytes);
  let s = 'UB-';
  for (let i = 0; s.length < 32; i++) s += ABJAD[(b[i % b.length] ?? i) % ABJAD.length];
  return s;
}

/** bersihkan: salinan data ringkasan k6 tanpa setup_data (berisi token akses dan kunci perangkat). */
export function bersihkan(data) {
  const salinan = JSON.parse(JSON.stringify(data ?? {}));
  delete salinan.setup_data;
  return salinan;
}

function fmtMs(v) {
  if (typeof v !== 'number' || Number.isNaN(v)) return '-';
  return v >= 1000 ? `${(v / 1000).toFixed(2)} s` : `${v.toFixed(0)} ms`;
}

function fmtAngka(v) {
  return typeof v === 'number' && !Number.isNaN(v) ? String(Math.round(v)) : '0';
}

/**
 * ringkas: ringkasan teks Bahasa Indonesia dari data handleSummary k6: jumlah permintaan,
 * persentil waktu per nama permintaan, penolakan 429 per sumber, 5xx, dan ambang.
 */
export function ringkas(data, judul) {
  const m = (data && data.metrics) || {};
  const baris = [];
  baris.push(`== Ringkasan uji beban: ${judul}`);
  const durasi = data && data.state ? data.state.testRunDurationMs : undefined;
  if (typeof durasi === 'number') baris.push(`Durasi: ${(durasi / 1000).toFixed(0)} detik`);
  if (m.http_reqs) baris.push(`Permintaan HTTP: ${fmtAngka(m.http_reqs.values.count)}`);

  const waktu = Object.keys(m)
    .filter((k) => k.startsWith('http_req_duration{'))
    .sort();
  if (waktu.length > 0) {
    baris.push('Waktu respons (p50 / p95 / p99 / maks):');
    for (const k of waktu) {
      const v = m[k].values;
      baris.push(
        `  ${k.slice('http_req_duration'.length)}: ${fmtMs(v.med)} / ${fmtMs(v['p(95)'])} / ${fmtMs(v['p(99)'])} / ${fmtMs(v.max)}`,
      );
    }
  }

  const hitung = Object.keys(m)
    .filter((k) => m[k].type === 'counter' && k !== 'http_reqs' && !k.startsWith('data_') && !k.startsWith('iterations'))
    .sort();
  if (hitung.length > 0) {
    baris.push('Penghitung:');
    for (const k of hitung) baris.push(`  ${k}: ${fmtAngka(m[k].values.count)}`);
  }

  const cek = Object.keys(m)
    .filter((k) => k.startsWith('checks'))
    .sort();
  for (const k of cek) {
    const v = m[k].values;
    baris.push(`${k}: ${((v.rate || 0) * 100).toFixed(1)}% lulus (${fmtAngka(v.passes)} lulus, ${fmtAngka(v.fails)} gagal)`);
  }

  const ambang = [];
  for (const k of Object.keys(m).sort()) {
    const t = m[k].thresholds;
    if (!t) continue;
    for (const expr of Object.keys(t)) ambang.push(`  ${t[expr].ok ? 'LULUS' : 'GAGAL'} ${k}: ${expr}`);
  }
  if (ambang.length > 0) {
    baris.push('Ambang:');
    baris.push(...ambang);
  }
  return `${baris.join('\n')}\n`;
}
