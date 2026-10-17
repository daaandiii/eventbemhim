// Uji service worker pemindai (BL-53) di sandbox node:vm dengan Cache API dan
// fetch palsu. Jalankan dari root repo:
//   node --test absensi/web/tests/*.test.mjs
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const SW_SRC = readFileSync(join(here, '..', 'static', 'sw.js'), 'utf8');
const ORIGIN = 'https://gerbang.test';
const BUILD = '0123456789abcdef';
const SHELL = `absensi-shell-${BUILD}`;
const STATIC = 'absensi-static-v1';
const BUNDLE = {
  build: BUILD,
  app: ['app.css', 'js/app.js', 'js/core.js'],
  stable: ['icons/icon-192.png', 'manifest.webmanifest'],
  immutable: ['fonts/f.woff2', 'vendor/bd-1/ponyfill.js', 'vendor/zx-1/reader.wasm'],
};
const META = `<meta name="absensi-build" content="${BUILD}">`;
const abs = (p) => new URL(p, ORIGIN).href;
const path = (u) => new URL(u, ORIGIN).pathname;

// Response asli Node, dengan type/redirected yang bisa diatur seperti respons jaringan.
function res(body, { status = 200, type = 'basic', redirected = false } = {}) {
  const r = new Response(body, { status });
  Object.defineProperty(r, 'type', { value: type });
  Object.defineProperty(r, 'redirected', { value: redirected });
  return r;
}

class FakeCache {
  constructor() {
    this.m = new Map();
  }
  key(req) {
    return typeof req === 'string' ? abs(req) : req.url;
  }
  async match(req) {
    const r = this.m.get(this.key(req));
    return r ? r.clone() : undefined;
  }
  async put(req, r) {
    this.m.set(this.key(req), r);
  }
  async keys() {
    return [...this.m.keys()].map((url) => ({ url }));
  }
  async delete(req) {
    return this.m.delete(this.key(req));
  }
}

class FakeCaches {
  constructor() {
    this.named = new Map();
  }
  async open(name) {
    if (!this.named.has(name)) this.named.set(name, new FakeCache());
    return this.named.get(name);
  }
  async keys() {
    return [...this.named.keys()];
  }
  async delete(name) {
    return this.named.delete(name);
  }
  async match(req) {
    for (const c of this.named.values()) {
      const r = await c.match(req);
      if (r) return r;
    }
    return undefined;
  }
  paths(name) {
    const c = this.named.get(name);
    return c ? [...c.m.keys()].map(path).sort() : [];
  }
}

// Server palsu: berkas bundle versi BUILD; overrides menimpa per path.
function server(overrides = {}) {
  const files = {
    '/absensi/': () => res(`<!doctype html><head>${META}</head>`),
    [`/absensi/v/${BUILD}/app.css`]: () => res('body{}'),
    [`/absensi/v/${BUILD}/js/app.js`]: () => res("import './core.js';"),
    [`/absensi/v/${BUILD}/js/core.js`]: () => res('export const a = 1;'),
    '/absensi/icons/icon-192.png': () => res('png'),
    '/absensi/manifest.webmanifest': () => res('{}'),
    '/absensi/fonts/f.woff2': () => res('font'),
    '/absensi/vendor/bd-1/ponyfill.js': () => res('var BarcodeDetectionAPI;'),
    '/absensi/vendor/zx-1/reader.wasm': () => res('wasm'),
    ...overrides,
  };
  return (url) => {
    const f = files[path(url)];
    return f ? f() : res('tidak ada', { status: 404 });
  };
}

function loadSW({ route = server(), caches = new FakeCaches(), immediateTimers = false } = {}) {
  const src = SW_SRC.replace(/^const BUNDLE = .*;$/m, `const BUNDLE = ${JSON.stringify(BUNDLE)};`);
  assert.notEqual(src, SW_SRC, 'baris BUNDLE harus ada dan diganti');
  const listeners = {};
  const state = { skipped: false, claimed: false };
  const calls = [];
  const self = {
    location: new URL('/absensi/sw.js', ORIGIN),
    addEventListener(type, fn) {
      listeners[type] = fn;
    },
    skipWaiting: async () => {
      state.skipped = true;
    },
    clients: {
      claim: async () => {
        state.claimed = true;
      },
    },
  };
  const fetch = async (input, init) => {
    const url = typeof input === 'string' ? abs(input) : input.url;
    calls.push({ path: path(url), init });
    return route(url);
  };
  const ctx = vm.createContext({
    self,
    caches,
    fetch,
    URL,
    setTimeout: immediateTimers ? (fn, _ms, ...args) => setTimeout(fn, 0, ...args) : setTimeout,
    clearTimeout,
  });
  vm.runInContext(src, ctx, { filename: 'sw.js' });
  return { listeners, state, caches, calls };
}

function extendable() {
  const waits = [];
  return {
    waitUntil(p) {
      waits.push(Promise.resolve(p));
    },
    done: () => Promise.all(waits),
  };
}

async function install(sw) {
  const ev = extendable();
  sw.listeners.install(ev);
  await ev.done();
}

async function activate(sw) {
  const ev = extendable();
  sw.listeners.activate(ev);
  await ev.done();
}

// Kirim FetchEvent; responded = null berarti worker tidak menyentuh permintaan.
async function dispatch(sw, url, { mode = 'no-cors', method = 'GET' } = {}) {
  let responded = null;
  const waits = [];
  const ev = {
    request: { url: abs(url), mode, method },
    respondWith(p) {
      responded = Promise.resolve(p);
    },
    waitUntil(p) {
      waits.push(Promise.resolve(p));
    },
  };
  sw.listeners.fetch(ev);
  const response = responded ? await responded : null;
  await Promise.all(waits);
  return response;
}

test('pemasangan menyimpan index, aset versi ini, berkas tetap, vendor, dan font', async () => {
  const sw = loadSW();
  await install(sw);
  assert.deepEqual(sw.caches.paths(SHELL), [
    '/absensi/',
    '/absensi/icons/icon-192.png',
    '/absensi/manifest.webmanifest',
    `/absensi/v/${BUILD}/app.css`,
    `/absensi/v/${BUILD}/js/app.js`,
    `/absensi/v/${BUILD}/js/core.js`,
  ]);
  assert.deepEqual(sw.caches.paths(STATIC), ['/absensi/fonts/f.woff2', '/absensi/vendor/bd-1/ponyfill.js', '/absensi/vendor/zx-1/reader.wasm']);
  assert.equal(sw.state.skipped, true, 'aktif segera agar perbaikan langsung terpakai');
  assert.equal(sw.calls.find((c) => c.path === '/absensi/').init.cache, 'no-store', 'index selalu dari jaringan');
  assert.equal(
    sw.calls.some((c) => c.path.startsWith('/absensi/api/')),
    false,
  );
});

test('pemasangan gagal bila index berasal dari versi lain (deploy di tengah pemasangan)', async () => {
  const sw = loadSW({ route: server({ '/absensi/': () => res('<head><meta name="absensi-build" content="ffffffffffffffff"></head>') }) });
  await assert.rejects(install(sw), /versi index berbeda/);
  assert.deepEqual(sw.caches.paths(SHELL), [], 'cache versi ini tidak setengah jadi');
  assert.equal(sw.state.skipped, false);
});

test('pemasangan gagal bila aset berversi dialihkan atau galat', async () => {
  for (const bad of [() => res('versi lain', { redirected: true }), () => res('galat', { status: 502 })]) {
    const sw = loadSW({ route: server({ [`/absensi/v/${BUILD}/js/core.js`]: bad }) });
    await assert.rejects(install(sw));
    assert.deepEqual(sw.caches.paths(SHELL), []);
  }
});

test('wasm gagal diunduh tidak menggagalkan pemasangan; vendor tersimpan tidak diunduh ulang', async () => {
  const caches = new FakeCaches();
  await (await caches.open(STATIC)).put('/absensi/vendor/bd-1/ponyfill.js', res('lama'));
  const sw = loadSW({
    caches,
    route: server({
      '/absensi/vendor/zx-1/reader.wasm': () => {
        throw new TypeError('Failed to fetch');
      },
    }),
  });
  await install(sw);
  assert.equal(sw.state.skipped, true);
  assert.deepEqual(sw.caches.paths(STATIC), ['/absensi/fonts/f.woff2', '/absensi/vendor/bd-1/ponyfill.js']);
  assert.equal(
    sw.calls.some((c) => c.path === '/absensi/vendor/bd-1/ponyfill.js'),
    false,
  );
  // wasm disimpan saat pertama dipakai pembaca QR.
  const sw2 = loadSW({ caches });
  const r = await dispatch(sw2, '/absensi/vendor/zx-1/reader.wasm', { mode: 'cors' });
  assert.equal(await r.text(), 'wasm');
  assert.deepEqual(sw2.caches.paths(STATIC), ['/absensi/fonts/f.woff2', '/absensi/vendor/bd-1/ponyfill.js', '/absensi/vendor/zx-1/reader.wasm']);
});

test('aktivasi membuang cache versi lama dan vendor yang tidak dipakai, cache lain dibiarkan', async () => {
  const caches = new FakeCaches();
  await (await caches.open('absensi-shell-aaaaaaaaaaaaaaaa')).put('/absensi/', res('lama'));
  await (await caches.open('cache-aplikasi-lain')).put('/x', res('x'));
  const stat = await caches.open(STATIC);
  await stat.put('/absensi/vendor/zx-0/reader.wasm', res('versi lama'));
  await stat.put('/absensi/fonts/f.woff2', res('font'));
  const sw = loadSW({ caches });
  await install(sw);
  await activate(sw);
  assert.deepEqual((await caches.keys()).sort(), ['absensi-static-v1', 'cache-aplikasi-lain', SHELL].sort());
  assert.equal(sw.caches.paths(STATIC).includes('/absensi/vendor/zx-0/reader.wasm'), false);
  assert.equal(sw.state.claimed, true);
});

test('API, metode selain GET, origin lain, dan URL tanpa versi tidak disentuh', async () => {
  const sw = loadSW();
  await install(sw);
  for (const [url, opts] of [
    ['/absensi/api/v1/scans', { method: 'POST', mode: 'cors' }],
    ['/absensi/api/v1/scans', { mode: 'cors' }],
    ['/absensi/api/v1/devices/enroll', { method: 'POST', mode: 'cors' }],
    ['https://lain.test/absensi/', { mode: 'navigate' }],
    ['/', { mode: 'navigate' }],
    ['/api/v1/events', { mode: 'cors' }],
    ['/absensi/js/app.js', { mode: 'cors' }],
    ['/absensi/app.css', {}],
    ['/absensi/v/x/js/app.js', { mode: 'navigate' }],
  ]) {
    assert.equal(await dispatch(sw, url, opts), null, `${opts.method || 'GET'} ${url}`);
  }
});

test('navigasi: jaringan dulu, index tersimpan saat offline, galat, atau lambat', async () => {
  const sw = loadSW();
  await install(sw);
  const fresh = () => res('index dari jaringan');
  const online = loadSW({ caches: sw.caches, route: server({ '/absensi/': fresh, '/absensi/pasang': fresh }) });
  for (const page of ['/absensi/', '/absensi/pasang']) {
    assert.equal(await (await dispatch(online, page, { mode: 'navigate' })).text(), 'index dari jaringan', page);
  }

  const cases = {
    offline: () => {
      throw new TypeError('Failed to fetch');
    },
    gateway502: () => res('{"error":"upstream_unavailable"}', { status: 502 }),
    cdn403: () => res('<html>challenge</html>', { status: 403 }),
    lambat: () => new Promise(() => {}),
  };
  for (const [name, handler] of Object.entries(cases)) {
    const sw2 = loadSW({ caches: sw.caches, route: server({ '/absensi/': handler, '/absensi/pasang': handler }), immediateTimers: true });
    for (const page of ['/absensi/', '/absensi/pasang']) {
      const r = await dispatch(sw2, page, { mode: 'navigate' });
      assert.ok((await r.text()).includes(META), `${name} ${page}: index tersimpan`);
    }
  }
});

test('navigasi sebelum ada cache dan pengalihan: perilaku jaringan biasa', async () => {
  const fresh = loadSW({ route: server({ '/absensi/': () => res('galat', { status: 502 }) }) });
  assert.equal((await dispatch(fresh, '/absensi/', { mode: 'navigate' })).status, 502);
  const sw = loadSW();
  await install(sw);
  const redirect = { ok: false, status: 0, type: 'opaqueredirect' };
  const sw2 = loadSW({ caches: sw.caches, route: server({ '/absensi/': () => redirect }) });
  assert.equal(await dispatch(sw2, '/absensi/', { mode: 'navigate' }), redirect);
});

test('aset berversi: cache dulu; versi lain dan respons dialihkan tidak disimpan', async () => {
  const sw = loadSW();
  await install(sw);
  const before = sw.calls.length;
  const hit = await dispatch(sw, `/absensi/v/${BUILD}/js/app.js`, { mode: 'cors' });
  assert.equal(await hit.text(), "import './core.js';");
  assert.equal(sw.calls.length, before, 'tanpa jaringan');

  // Hilang dari cache (mis. dibuang peramban): diambil lagi lalu disimpan.
  await (await sw.caches.open(SHELL)).delete(`/absensi/v/${BUILD}/js/core.js`);
  await dispatch(sw, `/absensi/v/${BUILD}/js/core.js`, { mode: 'cors' });
  assert.ok(sw.caches.paths(SHELL).includes(`/absensi/v/${BUILD}/js/core.js`));

  // Index versi lain saat deploy: server mengalihkan ke versi berjalan.
  const other = '/absensi/v/ffffffffffffffff/js/app.js';
  const sw2 = loadSW({ caches: sw.caches, route: server({ [other]: () => res('versi berjalan', { redirected: true }) }) });
  assert.equal(await (await dispatch(sw2, other, { mode: 'cors' })).text(), 'versi berjalan');
  assert.equal(
    [...sw.caches.named.keys()].some((n) => sw.caches.paths(n).includes(other)),
    false,
  );
  // Versi lain yang tersaji langsung (tanpa pengalihan) juga tidak masuk cache versi ini.
  const sw2b = loadSW({ caches: sw.caches, route: server({ [other]: () => res('versi lain') }) });
  await dispatch(sw2b, other, { mode: 'cors' });
  assert.equal(sw.caches.paths(SHELL).includes(other), false);
  // Respons dialihkan untuk versi ini juga tidak disimpan.
  await (await sw.caches.open(SHELL)).delete(`/absensi/v/${BUILD}/app.css`);
  const sw3 = loadSW({ caches: sw.caches, route: server({ [`/absensi/v/${BUILD}/app.css`]: () => res('x', { redirected: true }) }) });
  await dispatch(sw3, `/absensi/v/${BUILD}/app.css`);
  assert.equal(sw.caches.paths(SHELL).includes(`/absensi/v/${BUILD}/app.css`), false);
});

test('mode pesawat setelah sekali dibuka: halaman dan semua aset dari cache', async () => {
  const sw = loadSW();
  await install(sw);
  await activate(sw);
  const offline = loadSW({
    caches: sw.caches,
    route: () => {
      throw new TypeError('Failed to fetch');
    },
  });
  const page = await dispatch(offline, '/absensi/', { mode: 'navigate' });
  assert.ok((await page.text()).includes(META));
  for (const p of [
    ...BUNDLE.app.map((a) => `/absensi/v/${BUILD}/${a}`),
    ...BUNDLE.stable.map((a) => `/absensi/${a}`),
    ...BUNDLE.immutable.map((a) => `/absensi/${a}`),
  ]) {
    const r = await dispatch(offline, p, { mode: 'cors' });
    assert.equal(r.status, 200, p);
  }
  // API tetap ke jaringan (gagal), sehingga pemindaian masuk antrean di halaman.
  assert.equal(await dispatch(offline, '/absensi/api/v1/scans', { method: 'POST', mode: 'cors' }), null);
});
