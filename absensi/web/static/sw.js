// Service worker pemindai gerbang (BL-53), scope /absensi/. Tujuannya satu:
// halaman pemindai tetap bisa dimuat ulang saat sinyal hilang (tab ditarik
// ulang, atau dibuang Android saat petugas membuka aplikasi lain).
//   - Navigasi /absensi/ dan /absensi/pasang: jaringan dulu; bila gagal,
//     lambat (3,5 dtk), atau dijawab galat (mis. halaman CDN), index
//     tersimpan dari versi worker ini.
//   - Aset berversi /absensi/v/<versi>/, vendor, dan font: cache dulu. Isi
//     URL yang sama tidak pernah berubah (lihat uiBundle di router.go).
//   - /absensi/api/*: tidak disentuh, selalu jaringan, tidak pernah disimpan.
// Tanpa importScripts dan eval (CSP require-trusted-types-for 'script').
'use strict';

// Diisi server saat start (router.go): versi bundle dan berkas yang disimpan
// saat pemasangan worker. Nilai di bawah hanya dipakai bila berkas ini
// dibaca apa adanya (mis. di tes).
const BUNDLE = { build: 'dev', app: [], stable: [], immutable: [] };

const list = (v) => (Array.isArray(v) ? v : []);
const BASE = '/absensi/';
const BUILD = String(BUNDLE.build);
const SHELL_PREFIX = 'absensi-shell-';
// Halaman dan aset satu versi: dibuang saat versi baru aktif.
const SHELL = SHELL_PREFIX + BUILD;
// Vendor dan font ber-URL versi sendiri (mis. zxing-wasm-3.1.3): dipakai lintas versi.
const STATIC = 'absensi-static-v1';
const NAV_TIMEOUT_MS = 3500;
const INDEX_URL = BASE;
const PAGES = new Set([BASE, BASE + 'pasang']);
const APP_PREFIX = BASE + 'v/' + BUILD + '/';
const APP_URLS = list(BUNDLE.app).map((p) => APP_PREFIX + p);
const STABLE_URLS = list(BUNDLE.stable).map((p) => BASE + p);
const IMMUTABLE_URLS = list(BUNDLE.immutable).map((p) => BASE + p);
const STABLE_SET = new Set(STABLE_URLS);
const IMMUTABLE_SET = new Set(IMMUTABLE_URLS);
const BUILD_META = '<meta name="absensi-build" content="' + BUILD + '">';

// Berkas besar (wasm sekitar 1 MB) disimpan sebisanya: gagal unduh tidak
// menggagalkan pemasangan worker, dan berkas disimpan saat pertama dipakai.
function optional(url) {
  return url.endsWith('.wasm');
}

async function download(url, mode) {
  const res = await fetch(url, { cache: mode, credentials: 'same-origin' });
  // Respons yang dialihkan (mis. ke versi lain setelah deploy) bukan berkas
  // yang diminta, jadi tidak boleh disimpan di bawah URL ini.
  if (!res.ok || res.redirected) throw new Error('unduh ' + url + ': ' + res.status);
  return res;
}

async function precache() {
  const index = await download(INDEX_URL, 'no-store');
  const html = await index.clone().text();
  // Index dan worker wajib satu versi. Bila deploy terjadi di tengah
  // pemasangan, gagalkan agar peramban mencoba lagi dengan worker baru.
  if (!html.includes(BUILD_META)) throw new Error('versi index berbeda dengan worker');
  const shellFiles = await Promise.all([
    ...APP_URLS.map((u) => download(u, 'default').then((r) => [u, r])),
    ...STABLE_URLS.map((u) => download(u, 'no-cache').then((r) => [u, r])),
  ]);
  const stat = await caches.open(STATIC);
  const required = [];
  const later = [];
  for (const u of IMMUTABLE_URLS) {
    if (await stat.match(u)) continue; // URL berversi: tidak perlu diunduh ulang
    (optional(u) ? later : required).push(u);
  }
  const staticFiles = await Promise.all(required.map((u) => download(u, 'default').then((r) => [u, r])));
  // Ditulis setelah semua unduhan wajib berhasil, agar cache versi ini tidak setengah jadi.
  const shell = await caches.open(SHELL);
  await Promise.all([[INDEX_URL, index], ...shellFiles].map(([u, r]) => shell.put(u, r)));
  await Promise.all(staticFiles.map(([u, r]) => stat.put(u, r)));
  await Promise.all(later.map((u) => download(u, 'default').then((r) => stat.put(u, r)).catch(() => {})));
}

self.addEventListener('install', (event) => {
  // Aktif segera: perbaikan langsung dipakai saat halaman dimuat ulang.
  event.waitUntil(precache().then(() => self.skipWaiting()));
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    (async () => {
      const names = await caches.keys();
      await Promise.all(names.filter((n) => n.startsWith(SHELL_PREFIX) && n !== SHELL).map((n) => caches.delete(n)));
      const stat = await caches.open(STATIC);
      for (const req of await stat.keys()) {
        if (!IMMUTABLE_SET.has(new URL(req.url).pathname)) await stat.delete(req);
      }
      await self.clients.claim();
    })(),
  );
});

async function navigate(event) {
  const network = fetch(event.request);
  // Penangan galat dipasang segera; hasil null berarti jaringan gagal.
  const settled = network.catch(() => null);
  const cached = await caches
    .open(SHELL)
    .then((c) => c.match(INDEX_URL))
    .catch(() => undefined);
  if (!cached) return network;
  let timer = 0;
  const slow = new Promise((resolve) => {
    timer = setTimeout(resolve, NAV_TIMEOUT_MS, null);
  });
  try {
    const res = await Promise.race([settled, slow]);
    // Galat dari jaringan (502 gateway, halaman tantangan CDN) diganti index
    // tersimpan: pemindai tetap terbuka dan pemindaian masuk antrean.
    if (res && (res.ok || res.type === 'opaqueredirect')) return res;
  } finally {
    clearTimeout(timer);
  }
  return cached;
}

async function cacheFirst(event, cacheName, store) {
  const req = event.request;
  const hit = await caches.match(req, { ignoreVary: true });
  if (hit) return hit;
  const res = await fetch(req);
  if (store && res.ok && !res.redirected && res.type === 'basic') {
    const copy = res.clone();
    event.waitUntil(
      caches
        .open(cacheName)
        .then((c) => c.put(req, copy))
        .catch(() => {}),
    );
  }
  return res;
}

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET') return;
  let url;
  try {
    url = new URL(req.url);
  } catch {
    return;
  }
  if (url.origin !== self.location.origin) return;
  const path = url.pathname;
  if (!path.startsWith(BASE) || path.startsWith(BASE + 'api/')) return;
  if (req.mode === 'navigate') {
    if (PAGES.has(path)) event.respondWith(navigate(event));
    return;
  }
  if (path.startsWith(BASE + 'v/')) {
    // Versi lain (index lama atau baru saat deploy) diambil dari jaringan tanpa disimpan.
    event.respondWith(cacheFirst(event, SHELL, path.startsWith(APP_PREFIX)));
  } else if (IMMUTABLE_SET.has(path)) {
    event.respondWith(cacheFirst(event, STATIC, true));
  } else if (STABLE_SET.has(path)) {
    event.respondWith(cacheFirst(event, SHELL, true));
  }
});
