// Skenario B (BL-39): 2-4 perangkat gerbang, masing-masing SCAN_PER_MENIT pindaian per menit,
// lewat jalur sungguhan: panitia membuat gerbang -> perangkat memasang kode -> POST
// /absensi/api/v1/scans dengan X-Device-Key. Isi QR sintetis (tidak terdaftar), jadi tidak ada
// peserta yang tercatat hadir; gerbang uji dicabut lagi di teardown. Hanya untuk stack demo.
//
// Env: GERBANG (4), SCAN_PER_MENIT (30), DURASI detik (300), PANITIA_EMAIL (panitia.bem@example.com),
// ORG_SLUG (bem-unipi), EVENT_SLUG (seminar-nasional-bem; harus berstatus published).
import http from 'k6/http';
import { check } from 'k6';
import { randomBytes } from 'k6/crypto';
import { Counter } from 'k6/metrics';
import { API, BASE_URL, DEMO_PASSWORD, MODE, RUN_ID, TREND_STATS, catat, header, masuk, ringkasan, wajibSandi } from './lib/k6util.js';
import { angka, ipBanyak, ipSatu, kodeSintetis, slug, uuid4 } from './lib/murni.mjs';

const GERBANG = angka(__ENV.GERBANG, 4, 1, 8);
const PER_MENIT = angka(__ENV.SCAN_PER_MENIT, 30, 1, 600);
const DURASI = angka(__ENV.DURASI, 300, 30, 7200);
const PANITIA = __ENV.PANITIA_EMAIL || 'panitia.bem@example.com';
const ORG_SLUG = __ENV.ORG_SLUG || 'bem-unipi';
const EVENT_SLUG = __ENV.EVENT_SLUG || 'seminar-nasional-bem';

const hasilPindai = new Counter('hasil_pindai');

const scenarios = {};
for (let g = 1; g <= GERBANG; g++) {
  scenarios[`gerbang_${g}`] = {
    executor: 'constant-arrival-rate', rate: PER_MENIT, timeUnit: '1m', duration: `${DURASI}s`,
    preAllocatedVUs: 2, maxVUs: 6, exec: 'pindai',
    env: { GERBANG_KE: String(g) }, tags: { skenario: 'gerbang', gerbang: String(g) },
  };
}

export const options = {
  scenarios,
  summaryTrendStats: TREND_STATS,
  setupTimeout: '5m',
  teardownTimeout: '5m',
  thresholds: {
    // Gerbang harus tetap responsif dan tidak pernah ditolak batas laju (3 r/s per perangkat).
    'http_req_duration{name:scan}': ['p(95)<1000'],
    'checks{skenario:gerbang}': ['rate>0.99'],
    'ditolak_429_aplikasi{skenario:gerbang}': ['count==0'],
    'ditolak_429_gateway{skenario:gerbang}': ['count==0'],
    galat_5xx: ['count==0'],
  },
};

// Perangkat gerbang di Wi-Fi tempat acara: satu IP untuk semua (mode satu-ip).
function ipGerbang(g) {
  return MODE === 'banyak-ip' ? ipBanyak(200 + g) : ipSatu(RUN_ID);
}

function auth(token, extra) {
  return header(ipGerbang(0), Object.assign({ Authorization: `Bearer ${token}` }, extra || {}));
}

export function setup() {
  wajibSandi();
  const login = masuk(PANITIA, DEMO_PASSWORD, ipGerbang(0));
  if (!login) throw new Error(`login ${PANITIA} gagal: jalankan seed stack demo (deploy/demo/stack.sh seed)`);
  const org = ((login.user && login.user.memberships) || []).find((m) => m.org_slug === ORG_SLUG);
  if (!org) throw new Error(`${PANITIA} bukan anggota org ${ORG_SLUG}`);
  const ev = http.get(`${API}/events/${EVENT_SLUG}`, { headers: header(ipGerbang(0)), tags: { skenario: 'persiapan' } });
  if (ev.status !== 200) throw new Error(`event ${EVENT_SLUG} tidak ditemukan (HTTP ${ev.status})`);
  const eventId = ev.json('id');
  const now = Date.now();
  const dari = new Date(now - 10 * 60 * 1000).toISOString();
  const sampai = new Date(now + (DURASI + 3600) * 1000).toISOString();
  const perangkat = [];
  const kunci = [];
  for (let g = 1; g <= GERBANG; g++) {
    const label = `Uji beban ${slug(RUN_ID)} #${g}`.slice(0, 60);
    const c = http.post(`${API}/orgs/${org.org_id}/events/${eventId}/gates`,
      JSON.stringify({ label, valid_from: dari, valid_until: sampai }),
      { headers: auth(login.access_token, { 'Content-Type': 'application/json' }), tags: { skenario: 'persiapan' } });
    if (c.status !== 201) throw new Error(`membuat gerbang ${g} gagal (HTTP ${c.status}); event harus published`);
    perangkat.push(c.json('device.id'));
    const e = http.post(`${BASE_URL}/absensi/api/v1/devices/enroll`, JSON.stringify({ enroll_token: c.json('enroll_token') }), {
      headers: header(ipGerbang(g), { 'Content-Type': 'application/json' }), tags: { skenario: 'persiapan' },
    });
    if (e.status !== 201) throw new Error(`memasang perangkat gerbang ${g} gagal (HTTP ${e.status})`);
    kunci.push(e.json('device_key'));
  }
  console.log(`gerbang: ${GERBANG} perangkat uji dipasang di ${EVENT_SLUG}, ${PER_MENIT} pindaian/menit masing-masing selama ${DURASI} dtk`);
  return { kunci, perangkat, orgId: org.org_id, eventId };
}

export function pindai(data) {
  const g = Number(__ENV.GERBANG_KE);
  const body = {
    client_scan_id: uuid4(new Uint8Array(randomBytes(16))),
    code: kodeSintetis(new Uint8Array(randomBytes(32))),
    scanned_at: new Date().toISOString(),
  };
  const res = http.post(`${BASE_URL}/absensi/api/v1/scans`, JSON.stringify(body), {
    headers: header(ipGerbang(g), { 'Content-Type': 'application/json', 'X-Device-Key': data.kunci[g - 1] }),
    tags: { name: 'scan' },
  });
  catat(res, { skenario: 'gerbang' });
  let hasil = '';
  if (res.status === 200) {
    try {
      hasil = String(res.json('result') || '');
    } catch (e) {
      hasil = '';
    }
  }
  if (hasil) hasilPindai.add(1, { hasil });
  check(res, { 'pindaian diproses (200 + result)': () => res.status === 200 && hasil !== '' });
}

// Gerbang uji dicabut lagi (data uji tidak tertinggal di daftar gerbang panitia).
export function teardown(data) {
  if (!data || !data.perangkat) return;
  const login = masuk(PANITIA, DEMO_PASSWORD, ipGerbang(0));
  if (!login) {
    console.warn('teardown: login panitia gagal; cabut gerbang "Uji beban" manual di panel');
    return;
  }
  for (const id of data.perangkat) {
    const r = http.del(`${API}/orgs/${data.orgId}/events/${data.eventId}/gates/${id}`, null, {
      headers: auth(login.access_token), tags: { skenario: 'persiapan' },
    });
    if (r.status >= 300) console.warn(`teardown: mencabut gerbang ${id} gagal (HTTP ${r.status})`);
  }
}

export const handleSummary = ringkasan(`gerbang ${GERBANG} x ${PER_MENIT}/menit`);
