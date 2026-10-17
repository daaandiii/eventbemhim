// Rekam layar alur demo EventBEMHIM yang NYATA (stack lokal, Tripay sandbox) untuk video final.
//
//   node docs/demo/video/record-demo.mjs [--out artifacts/video/rec/run] [--shots]
//
// Prasyarat: stack lokal di http://127.0.0.1:3017 sehat, data segar
// (`make demo-reset DEMO_MODE=true CONFIRM=$(hostname -s)`), Chrome sistem (channel chrome).
// Tidak pernah menyentuh server produksi; BASE dikunci ke 127.0.0.1.
//
// Cara kerja:
// - Tiga konteks Chrome (peserta, panitia, admin) 1440x810 DPR 4/3 => bingkai 1920x1080.
//   Login dilakukan sebelum perekaman (form login tidak terekam, sandi tidak pernah tampil).
// - Setiap halaman direkam lewat CDP Page.startScreencast (JPEG q92) dengan cap waktu jam dinding.
// - Pemindai gerbang berjalan di peramban kedua (viewport HP) dengan kamera palsu Chrome:
//   --use-file-for-fake-video-capture berisi Y4M yang dibuat dari PNG QR tiket asli.
// - Kursor tiruan disuntik ke halaman (headless tidak menggambar kursor); gerakan dan ketikan diberi jeda.
// - Keluaran: frames/<rekaman>/*.jpg, timeline.json (interval yang dipakai, sumber, caption, overlay)
//   lalu dirakit oleh assemble.mjs.
// Callback pembayaran dikirim oleh tripaysim (HMAC asli, kunci sandbox dibaca dari .env secara internal,
// tidak dicetak). Keluaran tripaysim yang ditampilkan di video disamarkan (EBH-****).
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync, execFileSync, execFile } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const REPO = path.resolve(HERE, '../../..');
const require = createRequire(path.join(REPO, 'web/package.json'));
const { chromium } = require('playwright');

const BASE = 'http://127.0.0.1:3017';
const args = process.argv.slice(2);
const outIdx = args.indexOf('--out');
const OUT = path.resolve(outIdx >= 0 ? args[outIdx + 1] : path.join(REPO, 'artifacts/video/rec/run'));
const DEBUG_SHOTS = args.includes('--shots');
fs.rmSync(OUT, { recursive: true, force: true });
fs.mkdirSync(path.join(OUT, 'frames'), { recursive: true });
fs.mkdirSync(path.join(OUT, 'assets'), { recursive: true });
fs.mkdirSync(path.join(OUT, 'debug'), { recursive: true });

// ---------- .env (internal, tidak pernah dicetak) ----------
const ENV = {};
for (const raw of fs.readFileSync(path.join(REPO, '.env'), 'utf8').split(/\r?\n/)) {
  const m = /^(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)=(.*)$/.exec(raw.trim());
  if (!m) continue;
  let v = m[2].trim();
  if ((v.startsWith('"') && v.endsWith('"')) || (v.startsWith("'") && v.endsWith("'"))) v = v.slice(1, -1);
  ENV[m[1]] = v;
}
const envv = (k) => process.env[k] ?? ENV[k] ?? '';
const PASSWORD = envv('DEMO_PASSWORD');
if (!PASSWORD) throw new Error('DEMO_PASSWORD kosong');
const ADMIN = envv('ADMIN_EMAILS').split(',')[0].trim();
const ACC = { peserta: 'peserta@example.com', panitia: 'panitia.bem@example.com', admin: ADMIN };
const EVENT_SLUG = 'seminar-nasional-bem';
const scrub = (s) => String(s).replace(/EBH-[A-Za-z0-9-]+/g, 'EBH-****').replace(/(DEV-|T)[A-Z0-9]{6,}/g, '$1****');
const log = (...a) => console.log(new Date().toISOString().slice(11, 19), ...a.map(scrub));

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const now = () => Date.now() / 1000;

// ---------- API kecil (fixture, bukan bagian rekaman) ----------
async function api(method, p, { token, body } = {}) {
  const res = await fetch(BASE + p, {
    method,
    headers: { Accept: 'application/json', 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  let json = null;
  try { json = JSON.parse(text); } catch { /* bukan JSON */ }
  return { status: res.status, json };
}
async function apiLogin(email) {
  const r = await api('POST', '/api/v1/auth/login', { body: { email, password: PASSWORD } });
  if (r.status !== 200) throw new Error(`login API gagal (${r.status})`);
  return r.json.access_token;
}
async function poll(fn, { timeout = 120000, every = 1500, what = 'kondisi' } = {}) {
  const t0 = Date.now();
  for (;;) {
    const v = await fn().catch(() => null);
    if (v) return v;
    if (Date.now() - t0 > timeout) throw new Error(`timeout menunggu ${what}`);
    await sleep(every);
  }
}

// ---------- tripaysim (biner dibangun sekali ke artifacts) ----------
const SIM = path.join(REPO, 'artifacts/video/rec/bin/tripaysim');
function buildSim() {
  if (fs.existsSync(SIM)) return;
  fs.mkdirSync(path.dirname(SIM), { recursive: true });
  const r = spawnSync('go', ['build', '-o', SIM, './cmd/tripaysim'], { cwd: path.join(REPO, 'backend'), encoding: 'utf8' });
  if (r.status !== 0) throw new Error('build tripaysim gagal: ' + scrub(r.stderr).slice(-500));
}
function tripaysimPaid(reference) {
  const env = {
    ...process.env, TZ: 'UTC',
    TRIPAY_BASE_URL: envv('TRIPAY_BASE_URL') || 'https://tripay.co.id/api-sandbox',
    TRIPAY_MERCHANT_CODE: envv('TRIPAY_MERCHANT_CODE'),
    TRIPAY_API_KEY: envv('TRIPAY_API_KEY'),
    TRIPAY_PRIVATE_KEY: envv('TRIPAY_PRIVATE_KEY'),
  };
  // async: spawnSync akan memblokir event loop sehingga screencast membeku
  return new Promise((ok, fail) => {
    execFile(SIM, ['-url', `${BASE}/api/v1/payments/callback/tripay`, '-reference', reference, '-fetch', '-scenario', 'paid'],
      { env, encoding: 'utf8', timeout: 120000 }, (err, stdout, stderr) => {
        const out = `${stdout}\n${stderr}`.trim();
        const last = out.split('\n').filter(Boolean).at(-1) ?? '';
        if (err || !/HTTP 200/.test(last)) fail(new Error('tripaysim gagal: ' + scrub(out).slice(-400)));
        else ok(scrub(last));
      });
  });
}

// ---------- kursor tiruan + bantuan gerak ----------
const CURSOR_JS = `(() => {
  const KEY = '__demo_cursor';
  let pos = { x: -60, y: -60 };
  try { pos = JSON.parse(sessionStorage.getItem(KEY)) || pos; } catch {}
  const touch = !!window.__demoTouch || matchMedia('(pointer: coarse)').matches;
  let el;
  const place = () => { if (el) el.style.transform = 'translate(' + (pos.x - (touch ? 22 : 3)) + 'px,' + (pos.y - (touch ? 22 : 2)) + 'px)'; };
  const install = () => {
    if (document.getElementById('__demo_cursor')) return;
    el = document.createElement('div');
    el.id = '__demo_cursor';
    el.innerHTML = touch
      ? '<div style="width:44px;height:44px;border-radius:50%;background:rgba(15,42,34,.28);border:3px solid rgba(255,255,255,.9);box-shadow:0 2px 10px rgba(0,0,0,.3)"></div>'
      : '<svg width="30" height="30" viewBox="0 0 30 30" style="filter:drop-shadow(0 2px 3px rgba(0,0,0,.35))"><path d="M4 2 L4 23 L9.6 17.6 L13.4 26 L17.2 24.3 L13.5 16.2 L21 16.2 Z" fill="#0F2A22" stroke="#FFFFFF" stroke-width="1.8" stroke-linejoin="round"/></svg>';
    el.style.cssText = 'position:fixed;left:0;top:0;z-index:2147483647;pointer-events:none;will-change:transform;';
    document.documentElement.appendChild(el);
    place();
  };
  addEventListener('mousemove', (e) => { pos = { x: e.clientX, y: e.clientY }; try { sessionStorage.setItem(KEY, JSON.stringify(pos)); } catch {} if (!el || !el.isConnected) install(); place(); }, true);
  addEventListener('mousedown', (e) => {
    const r = document.createElement('div');
    r.style.cssText = 'position:fixed;z-index:2147483646;pointer-events:none;left:' + (e.clientX - 22) + 'px;top:' + (e.clientY - 22) + 'px;width:44px;height:44px;border-radius:50%;border:3px solid #0A6370;background:rgba(212,240,106,.35);transform:scale(.3);opacity:1;transition:transform .45s ease-out,opacity .5s ease-out';
    document.documentElement.appendChild(r);
    requestAnimationFrame(() => { r.style.transform = 'scale(1.25)'; r.style.opacity = '0'; });
    setTimeout(() => r.remove(), 600);
  }, true);
  if (document.readyState === 'loading') addEventListener('DOMContentLoaded', install); else install();
  new MutationObserver(() => { if (!document.getElementById('__demo_cursor')) install(); }).observe(document.documentElement, { childList: true });
})();`;

const mousePos = new WeakMap();
const ease = (t) => (t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2);
async function glide(page, x, y, ms) {
  const from = mousePos.get(page) ?? { x: 720, y: 460 };
  const dist = Math.hypot(x - from.x, y - from.y);
  const dur = ms ?? Math.min(1100, 380 + dist * 0.75);
  const steps = Math.max(8, Math.round(dur / 16));
  // lengkung kecil agar tidak terlihat seperti garis lurus robot
  const bend = Math.min(60, dist * 0.08);
  for (let i = 1; i <= steps; i++) {
    const t = ease(i / steps);
    const off = Math.sin(Math.PI * t) * bend;
    const nx = from.x + (x - from.x) * t + off * 0.35;
    const ny = from.y + (y - from.y) * t - off * 0.25;
    await page.mouse.move(nx, ny);
    await sleep(dur / steps);
  }
  await page.mouse.move(x, y);
  mousePos.set(page, { x, y });
}
async function ensureVisible(page, loc, margin = 140) {
  await loc.waitFor({ state: 'visible', timeout: 30000 });
  for (let i = 0; i < 40; i++) {
    const b = await loc.boundingBox();
    const vh = page.viewportSize().height;
    if (!b) break;
    let dy = 0;
    if (b.y < margin) dy = b.y - margin;
    else if (b.y + b.height > vh - margin) dy = Math.min(b.y + b.height - (vh - margin), b.y - margin);
    if (Math.abs(dy) < 4) break;
    await smoothScroll(page, dy);
  }
}
async function smoothScroll(page, dy, ms) {
  const dur = ms ?? Math.min(1400, 450 + Math.abs(dy) * 0.9);
  const steps = Math.max(10, Math.round(dur / 16));
  const start = await page.evaluate(() => scrollY);
  await page.evaluate(() => { document.documentElement.style.scrollBehavior = 'auto'; });
  for (let i = 1; i <= steps; i++) {
    const y = start + dy * ease(i / steps);
    await page.evaluate((v) => window.scrollTo(0, v), y);
    await sleep(dur / steps);
  }
  await sleep(120);
}
async function reveal(page, loc) {
  // elemen di dalam wadah bergulir (mis. isi dialog): gulir halus ke tengah wadah
  const vh = page.viewportSize().height;
  const bb = await loc.boundingBox();
  if (bb && bb.y >= 8 && bb.y + bb.height <= vh - 8) return;
  await loc.evaluate((el) => el.scrollIntoView({ block: 'center', behavior: 'smooth' }));
  await sleep(750);
}
async function hover(page, loc, { scroll = true } = {}) {
  if (scroll) await ensureVisible(page, loc);
  await loc.waitFor({ state: 'visible', timeout: 30000 });
  await reveal(page, loc);
  const b = await loc.boundingBox();
  if (!b) throw new Error('elemen tanpa kotak');
  await glide(page, b.x + b.width / 2, b.y + b.height / 2);
}
async function click(page, loc, { pause = 260, scroll = true } = {}) {
  await hover(page, loc, { scroll });
  await sleep(pause);
  if (cur && openIv) cur.clicks.push(now());
  await page.mouse.down();
  await sleep(70);
  await page.mouse.up();
  await sleep(350);
}
async function typeIn(page, loc, text) {
  await click(page, loc);
  await loc.pressSequentially(text, { delay: 85 });
}
async function tap(page, loc) { // pemindai: sentuhan
  const b = await loc.boundingBox();
  await glide(page, b.x + b.width / 2, b.y + b.height / 2, 450);
  await sleep(200);
  if (cur && openIv) cur.clicks.push(now());
  await page.mouse.down(); await sleep(60); await page.mouse.up();
  await sleep(300);
}

// ---------- perekam screencast ----------
class Rec {
  constructor(name, page, size) { this.name = name; this.page = page; this.size = size; this.frames = []; this.dir = path.join(OUT, 'frames', name); fs.mkdirSync(this.dir, { recursive: true }); this.n = 0; }
  async start() {
    this.cdp = await this.page.context().newCDPSession(this.page);
    this.cdp.on('Page.screencastFrame', async (f) => {
      const file = `f${String(++this.n).padStart(6, '0')}.jpg`;
      fs.writeFileSync(path.join(this.dir, file), Buffer.from(f.data, 'base64'));
      this.frames.push([f.metadata.timestamp, file]);
      try { await this.cdp.send('Page.screencastFrameAck', { sessionId: f.sessionId }); } catch { /* halaman ditutup */ }
    });
    await this.cdp.send('Page.startScreencast', { format: 'jpeg', quality: 92, maxWidth: this.size[0], maxHeight: this.size[1], everyNthFrame: 1 });
  }
  async stop() { try { await this.cdp.send('Page.stopScreencast'); } catch { /* sudah berhenti */ } }
}

// ---------- garis waktu ----------
let cur = null; // section aktif
let openIv = null;
const TL = { sections: [], recs: {} };
function section(id, title) { cur = { id, title, iv: [], caps: [], overlays: [], clicks: [], sfx: [] }; TL.sections.push(cur); openIv = null; log('== bagian', id, title); }
function show(src) { const t = now(); if (openIv) { openIv.b = t; cur.iv.push(openIv); } openIv = { src, a: t, b: null }; }
function pause() { if (openIv) { openIv.b = now(); cur.iv.push(openIv); openIv = null; } }
function endSection() { pause(); }
// caption: muncul sekarang selama dur detik keluaran (assemble memotong bila melewati akhir bagian)
function cap(text, dur = 4.5, opts = {}) { cur.caps.push({ t: now(), dur, text, ...opts }); log('caption:', text); }
// bingkai beku (jeda tayang) untuk hasil yang di aplikasi hanya tampil singkat (VALID menutup sendiri 1,5 dtk)
function freezeFrame(hold) { const t = now(); if (openIv) { openIv.b = t; cur.iv.push(openIv); cur.iv.push({ src: openIv.src, a: t, b: t, hold }); openIv = { src: openIv.src, a: t, b: null }; } }
function sfx(s, v = 0.5) { cur.sfx.push({ t: now(), s, v }); }
function overlay(kind, dur, data = {}) { cur.overlays.push({ t: now(), dur, kind, ...data }); }
async function hold(ms) { await sleep(ms); }
function saveTL() { fs.writeFileSync(path.join(OUT, 'timeline.json'), JSON.stringify(TL, null, 1)); }

async function dbg(page, name) { if (DEBUG_SHOTS) await page.screenshot({ path: path.join(OUT, 'debug', name + '.png') }).catch(() => {}); }

// ---------- main ----------
buildSim();
const evRes = await api('GET', `/api/v1/events/${EVENT_SLUG}`);
if (evRes.status !== 200) throw new Error('Event A tidak ditemukan; jalankan make demo-reset');
const EVENT = evRes.json;
const tokPanitia = await apiLogin(ACC.panitia);
const tokPeserta = await apiLogin(ACC.peserta);
const me = (await api('GET', '/api/v1/me', { token: tokPanitia })).json;
const ORG = me.memberships.find((m) => m.org_slug === 'bem-unipi').org_id;
const pesertaMe = (await api('GET', '/api/v1/me', { token: tokPeserta })).json;
const PESERTA_ID = pesertaMe.id ?? pesertaMe.user?.id;
const existing = ((await api('GET', '/api/v1/me/registrations?limit=100', { token: tokPeserta })).json?.items ?? [])
  .find((r) => r.event?.slug === EVENT_SLUG && !['cancelled', 'expired'].includes(r.status));
if (existing) throw new Error('peserta sudah terdaftar di Event A; jalankan make demo-reset dulu');
log('org', ORG.slice(0, 8), 'event', EVENT.id.slice(0, 8));

// --force-device-scale-factor: screencast CDP mengirim piksel perangkat (1440x810 CSS => 1920x1080);
// emulasi deviceScaleFactor Playwright tidak berpengaruh pada ukuran bingkai screencast.
const browser = await chromium.launch({ channel: 'chrome', args: ['--hide-scrollbars', '--force-device-scale-factor=1.3333333'] });
const VIEW = { width: 1440, height: 810 };
async function newCtx(extra = {}) {
  const ctx = await browser.newContext({ baseURL: BASE, viewport: VIEW, locale: 'id-ID', timezoneId: 'Asia/Jakarta', colorScheme: 'light', acceptDownloads: true, ...extra });
  await ctx.addInitScript(CURSOR_JS);
  await ctx.addInitScript(() => {
    // sembunyikan scrollbar & caret berkedip, matikan animasi berlebih tidak perlu
    const s = document.createElement('style');
    s.textContent = 'html{scrollbar-width:none} ::-webkit-scrollbar{display:none} *{caret-color:#0A6370}';
    (document.head || document.documentElement).appendChild(s);
  });
  return ctx;
}
async function uiLogin(ctx, email) {
  const p = await ctx.newPage();
  await p.goto('/login');
  await p.getByLabel('Email', { exact: true }).fill(email);
  await p.getByLabel('Kata sandi', { exact: true }).fill(PASSWORD);
  await p.getByRole('button', { name: 'Masuk', exact: true }).click();
  await p.waitForURL((u) => !/\/login/.test(u.pathname), { timeout: 30000 });
  return p;
}
const ctxP = await newCtx();
const ctxK = await newCtx();
const ctxA = await newCtx();
const pP = await uiLogin(ctxP, ACC.peserta);
const pK = await uiLogin(ctxK, ACC.panitia);
const pA = await uiLogin(ctxA, ACC.admin);
for (const p of [pP, pK, pA]) mousePos.set(p, { x: 760, y: 470 });

const recP = new Rec('peserta', pP, [1920, 1080]);
const recK = new Rec('panitia', pK, [1920, 1080]);
const recA = new Rec('admin', pA, [1920, 1080]);
TL.recs = { peserta: recP.frames, panitia: recK.frames, admin: recA.frames };

let scanBrowser = null;
try {
  // ======================= 01 DAFTAR DAN BAYAR =======================
  await pP.goto('/events');
  await pP.getByRole('heading', { level: 1 }).first().waitFor();
  await pP.mouse.move(980, 300); mousePos.set(pP, { x: 980, y: 300 });
  await sleep(1200);
  await recP.start();
  await sleep(400);
  section('s1', 'Daftar dan bayar');
  show('peserta');
  cap('Peserta yang sudah masuk membuka daftar event', 3.6);
  await hold(1400);
  const card = pP.getByRole('link', { name: /Seminar Nasional Kepemimpinan Mahasiswa/ }).first();
  await click(pP, card);
  await pP.waitForURL(/\/events\/seminar-nasional-bem/);
  await pP.getByRole('heading', { level: 1 }).first().waitFor();
  await hold(900);
  cap('Event berbayar Rp25.000 yang sedang berlangsung', 3.6);
  await hold(1600);
  await click(pP, pP.getByRole('button', { name: 'Daftar event' }).first(), { scroll: false });
  const dlg = pP.getByRole('dialog');
  await dlg.getByRole('heading', { name: 'Persetujuan pemrosesan data pribadi' }).waitFor();
  await hold(700);
  cap('Persetujuan data pribadi: kotak terpisah dan tidak tercentang otomatis (UU PDP)', 5.5);
  await hold(1200);
  await click(pP, dlg.getByLabel(/Saya menyetujui pemrosesan data pribadi/), { scroll: false });
  await hold(300);
  await click(pP, dlg.getByLabel(/Saya berusia 18 tahun atau lebih/), { scroll: false });
  await hold(500);
  await click(pP, dlg.getByRole('button', { name: 'Daftar event' }), { scroll: false });
  await pP.waitForURL(/\/app\/pendaftaran\/[0-9a-f-]{36}/, { timeout: 30000 });
  const REG_ID = new URL(pP.url()).pathname.split('/').pop();
  const picker = pP.locator('section[aria-labelledby="pilih-metode"]');
  await picker.waitFor({ timeout: 30000 });
  await hold(900);
  await dbg(pP, 's1-picker');
  const qris = picker.locator('label:has(input[type="radio"][value="QRIS"])').first();
  const qrisTarget = (await qris.count()) ? qris : picker.locator('input[type="radio"][value="QRIS"]');
  await ensureVisible(pP, qrisTarget, 200);
  cap('Pilih kanal pembayaran: QRIS lewat Tripay sandbox', 4);
  await click(pP, qrisTarget);
  await picker.getByText('Total bayar', { exact: true }).waitFor();
  await hold(900);
  const snk = picker.getByRole('checkbox', { name: /Syarat dan Ketentuan/ });
  await ensureVisible(pP, snk, 220);
  cap('Centang Syarat dan Ketentuan: tiket berbayar tidak dapat di-refund', 4);
  await click(pP, snk);
  await hold(600);
  await click(pP, picker.getByRole('button', { name: 'Lanjutkan', exact: true }));
  const conf = pP.getByRole('dialog');
  await conf.getByRole('heading', { name: 'Konfirmasi pembayaran' }).waitFor();
  await hold(1200);
  const [payRes] = await Promise.all([
    pP.waitForResponse((r) => r.request().method() === 'POST' && /\/api\/v1\/registrations\/[^/]+\/payments$/.test(new URL(r.url()).pathname), { timeout: 90000 }),
    click(pP, conf.getByRole('button', { name: 'Buat kode pembayaran' }), { scroll: false }),
  ]);
  const payment = await payRes.json();
  const REFERENCE = payment.reference;
  if (!REFERENCE || payment.simulated) throw new Error('pembayaran sandbox tidak terbentuk');
  await pP.getByRole('heading', { name: 'Selesaikan pembayaran' }).waitFor({ timeout: 30000 });
  await hold(800);
  cap('Transaksi dibuat di Tripay sandbox; instruksi bayar QRIS tampil', 4.5);
  await dbg(pP, 's1-instruksi');
  // gulir sedikit agar QR dan instruksi terlihat
  const payHead = pP.getByRole('heading', { name: 'Selesaikan pembayaran' });
  await ensureVisible(pP, payHead, 120);
  await hold(2600);
  await smoothScroll(pP, 260);
  await hold(1500);
  // callback PAID oleh tripaysim
  cap('Callback disimulasikan dengan tripaysim (HMAC asli), mode sandbox', 7, { tone: 'honest' });
  const tSim = now();
  const simOut = await tripaysimPaid(REFERENCE);
  overlay('terminal', 6.5, { t: tSim + 0.4, cmd: 'tripaysim -reference DEV-T**** -fetch -scenario paid', out: simOut });
  log('tripaysim', simOut);
  // status berubah lewat SSE tanpa muat ulang
  await poll(async () => (await pP.getByText(/Lunas|Tiket terbit|Tiket Anda/).first().isVisible()) || null, { timeout: 60000, every: 300, what: 'status lunas di UI' });
  sfx('chime', 0.4);
  await hold(Math.max(0, tSim * 1000 + 5600 - Date.now()));
  await smoothScroll(pP, -(await pP.evaluate(() => scrollY)), 900);
  await hold(800);
  cap('Status berubah menjadi lunas lewat server-sent events, tanpa muat ulang', 4.5);
  await dbg(pP, 's1-lunas');
  await hold(4200);
  endSection();
  saveTL();

  // ======================= 02 TIKET TERBIT =======================
  section('s2', 'Tiket terbit');
  // tunggu tiket terbit (outbox -> RabbitMQ -> worker); jeda tunggu dipotong
  await poll(async () => {
    const r = await api('GET', `/api/v1/me/registrations/${REG_ID}`, { token: tokPeserta });
    return r.json?.ticket ? true : null;
  }, { timeout: 120000, what: 'tiket terbit' });
  show('peserta');
  cap('Lunas tercatat, event tiket ditulis ke outbox lalu dikirim lewat RabbitMQ', 4.8);
  await hold(1500);
  await hover(pP, pP.getByText('Tiket siap dipindai').first());
  await hold(2600);
  await click(pP, pP.getByRole('link', { name: 'Lihat tiket' }).first());
  await pP.waitForURL(/\/app\/tiket/);
  const qrImg = pP.getByRole('img', { name: /Kode QR tiket/ }).first();
  await qrImg.waitFor({ timeout: 30000 });
  await hold(700);
  cap('Worker menerbitkan tiket dengan kode QR dan kode pendek', 4.5);
  await ensureVisible(pP, qrImg, 120);
  await hover(pP, qrImg);
  await hold(2600);
  cap('Kode pendek di bawah QR untuk check-in manual bila kamera bermasalah', 4.2);
  await hover(pP, pP.getByText('Kode tiket', { exact: true }).first());
  await hold(3600);
  await dbg(pP, 's2-tiket');
  pause();
  // ambil PNG QR asli untuk kamera palsu (di luar rekaman)
  await pP.mouse.move(1300, 760); mousePos.set(pP, { x: 1300, y: 760 });
  await pP.evaluate(() => { const c = document.getElementById('__demo_cursor'); if (c) c.style.visibility = 'hidden'; });
  await qrImg.screenshot({ path: path.join(OUT, 'assets', 'qr.png') });
  await pP.evaluate(() => { const c = document.getElementById('__demo_cursor'); if (c) c.style.visibility = ''; });
  const shortCode = (await pP.getByText('Kode tiket', { exact: true }).first().locator('xpath=following-sibling::p[1]').innerText().catch(() => '')).replace(/[^0-9A-Za-z]/g, '');
  log('kode pendek', shortCode ? shortCode.slice(0, 2) + '******' : '-');
  show('peserta');
  await smoothScroll(pP, -(await pP.evaluate(() => scrollY)), 700);
  await click(pP, pP.locator('a[href="/app/aktivitas"]:visible').first(), { scroll: false });
  await pP.waitForURL(/\/app\/aktivitas/);
  await pP.getByRole('heading', { level: 1 }).first().waitFor();
  await hold(700);
  cap('Riwayat aktivitas peserta: persetujuan, tagihan, pembayaran diterima, tiket terbit', 5.2);
  await dbg(pP, 's2-aktivitas');
  await hold(2600);
  await smoothScroll(pP, 320);
  await hold(3000);
  endSection();
  saveTL();

  // ---------- persiapan pemindai (tidak terekam) ----------
  await poll(async () => {
    const r = await api('GET', `/api/v1/me/registrations/${REG_ID}`, { token: tokPeserta });
    return r.json?.ticket?.ready_to_scan ? true : null;
  }, { timeout: 180000, what: 'tiket tersinkron ke absensi' });
  const y4m = path.join(OUT, 'assets', 'qr.y4m');
  execFileSync('ffmpeg', ['-y', '-v', 'error', '-loop', '1', '-i', path.join(OUT, 'assets', 'qr.png'), '-vf',
    'scale=440:440:flags=neighbor,pad=1280:720:(ow-iw)/2:(oh-ih)/2:color=white,format=yuv420p', '-t', '2', '-r', '30', y4m]);
  // perangkat gerbang baru lewat panel (halaman panitia terpisah, tidak terekam)
  const pK2 = await ctxK.newPage();
  await pK2.goto(`/panel/${ORG}/events/${EVENT.id}/gerbang`);
  await pK2.getByRole('heading', { name: 'Gerbang & perangkat' }).first().waitFor();
  await pK2.getByRole('button', { name: 'Tambah perangkat' }).first().click();
  const gd = pK2.getByRole('dialog');
  await gd.getByLabel('Label perangkat').fill('HP Gerbang Utama');
  await gd.getByRole('button', { name: 'Tambah perangkat' }).click();
  const enrollEl = gd.getByTestId('enroll-code');
  await enrollEl.waitFor({ timeout: 30000 });
  const enrollCode = (await enrollEl.innerText()).trim();
  await pK2.close();
  scanBrowser = await chromium.launch({
    channel: 'chrome',
    args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', `--use-file-for-fake-video-capture=${y4m}`, '--hide-scrollbars', '--force-device-scale-factor=2'],
  });
  const ctxS = await scanBrowser.newContext({ baseURL: BASE, viewport: { width: 400, height: 820 }, locale: 'id-ID', timezoneId: 'Asia/Jakarta', permissions: ['camera'] });
  await ctxS.addInitScript(() => { window.__demoTouch = true; });
  await ctxS.addInitScript(CURSOR_JS);
  const pS = await ctxS.newPage();
  await pS.goto('/absensi/pasang');
  await pS.locator('#enroll-form').waitFor({ timeout: 30000 });
  await pS.locator('#enroll-code').fill(enrollCode);
  await pS.locator('#btn-enroll-code').click();
  await pS.locator('#home-actions').waitFor({ state: 'visible', timeout: 30000 });
  await sleep(2500);
  mousePos.set(pS, { x: 200, y: 600 });
  await pS.mouse.move(200, 600);
  await dbg(pS, 's3-scanner-home');
  const recS = new Rec('scanner', pS, [800, 1640]);
  TL.recs.scanner = recS.frames;

  // panel panitia: ringkasan dengan kartu "Hadir sekarang" (viewport sempit untuk layar terbelah)
  await pK.setViewportSize({ width: 1010, height: 810 });
  await pK.goto(`/panel/${ORG}`);
  await pK.getByText('Hadir sekarang').first().waitFor({ timeout: 30000 });
  await sleep(1500);
  const hadirCard = pK.getByText('Hadir sekarang').first();
  await hadirCard.scrollIntoViewIfNeeded();
  await pK.evaluate(() => { const h = [...document.querySelectorAll('h2,h3')].find((e) => /Hadir sekarang/.test(e.textContent)); if (h) window.scrollTo(0, h.getBoundingClientRect().top + scrollY - 140); });
  await pK.mouse.move(700, 700); mousePos.set(pK, { x: 700, y: 700 });
  await sleep(800);
  await dbg(pK, 's3-panel');
  await recK.start();
  await recS.start();
  await sleep(1000);

  // ======================= 03 SCAN QR DI GERBANG =======================
  section('s3', 'Scan QR di gerbang');
  show('gate');
  cap('Pemindai milik sistem absensi mitra (HP petugas) dan panel panitia berjalan bersamaan', 5);
  await hold(5200);
  cap('Kamera HP disimulasikan dengan berkas video berisi QR tiket asli', 5.5, { tone: 'honest' });
  await hold(2600);
  await tap(pS, pS.locator('#btn-start'));
  const valid = pS.locator('#result[data-tone="valid"]:not([hidden])');
  await valid.waitFor({ state: 'visible', timeout: 30000 });
  const tValid = Date.now();
  sfx('chime', 0.5);
  await sleep(250);
  freezeFrame(2.2);
  cap('Pindaian pertama: VALID. Kehadiran dikirim ke layanan inti lewat webhook bertanda tangan', 5.5);
  await dbg(pS, 's3-valid');
  await hold(3400);
  cap('Penghitung hadir di panel panitia naik secara langsung', 4.5);
  await glide(pK, 330, 300, 900);
  await hold(4200);
  await dbg(pK, 's3-panel-after');
  // berhenti, lalu pindai ulang tiket yang sama. Perangkat yang sama dalam <=30 dtk menjawab
  // "Sudah tercatat" (idempoten), jadi tunggu >30 dtk; jeda tunggu dipotong dari video.
  await tap(pS, pS.locator('#btn-stop'));
  await hold(1200);
  pause();
  await sleep(Math.max(0, tValid + 36000 - Date.now()));
  show('gate');
  await hold(600);
  await tap(pS, pS.locator('#btn-start'));
  const used = pS.locator('#result[data-tone="used"]:not([hidden])');
  await used.waitFor({ state: 'visible', timeout: 40000 });
  sfx('thud', 0.6);
  cap('Pindai ulang tiket yang sama: SUDAH DIPAKAI, tiket tidak bisa dititipkan', 5.5);
  await dbg(pS, 's3-used');
  await hold(5600);
  endSection();
  await recS.stop();
  saveTL();
  await scanBrowser.close(); scanBrowser = null;

  // ======================= 04 HADIR DAN SERTIFIKAT =======================
  await recK.stop();
  await pK.setViewportSize(VIEW);
  await pK.goto(`/panel/${ORG}/events/${EVENT.id}`);
  await pK.getByRole('button', { name: 'Tutup event' }).first().waitFor({ timeout: 30000 });
  await pK.mouse.move(900, 300); mousePos.set(pK, { x: 900, y: 300 });
  await sleep(800);
  await recK.start();
  await sleep(500);
  section('s4', 'Hadir dan sertifikat');
  show('panitia');
  cap('Acara selesai: panitia menutup event dari panel', 4);
  await hold(2600);
  await click(pK, pK.getByRole('button', { name: 'Tutup event' }).first(), { scroll: false });
  const cd = pK.getByRole('dialog');
  await cd.getByText(/peserta hadir akan menerima sertifikat/).waitFor({ timeout: 30000 });
  await hold(800);
  cap('Konfirmasi dulu: peserta hadir akan menerima sertifikat', 4.2);
  await dbg(pK, 's4-dialog');
  const early = cd.getByRole('checkbox', { name: /Saya mengerti perangkat gerbang/ });
  if (await early.count()) { await hold(900); await click(pK, early, { scroll: false }); }
  await hold(700);
  await click(pK, cd.getByRole('button', { name: 'Tutup event' }), { scroll: false });
  await pK.getByText(/Event ditutup/).first().waitFor({ timeout: 30000 });
  cap('Event ditutup; perangkat gerbang dicabut dan penerbitan sertifikat diantrekan', 4.2);
  await hold(3600);
  pause();
  // tunggu sertifikat peserta demo terbit (jeda dipotong)
  const CERT = await poll(async () => {
    const r = await api('GET', '/api/v1/me/certificates', { token: tokPeserta });
    return r.json?.items?.find((c) => (c.event_id ?? c.event?.id) === EVENT.id && c.verify_code) ?? null;
  }, { timeout: 240000, what: 'sertifikat terbit' });
  await sleep(4000);
  await pK.goto(`/panel/${ORG}/events/${EVENT.id}/sertifikat`);
  await pK.getByRole('heading', { level: 1 }).first().waitFor();
  await sleep(2000);
  show('panitia');
  cap('Sertifikat PDF terbit otomatis untuk setiap peserta hadir, tanpa membuat satu per satu', 5.2);
  await dbg(pK, 's4-sertifikat');
  await hold(2400);
  await smoothScroll(pK, 300);
  await hold(2600);
  pause();
  await recK.stop();
  // peserta mengunduh sertifikat
  await pP.goto('/app/sertifikat');
  await pP.getByRole('heading', { level: 1 }).first().waitFor();
  await sleep(1500);
  show('peserta');
  cap('Peserta mengunduh sertifikat PDF dari akunnya', 4);
  await hold(1200);
  const certCard = pP.locator('article, li, section, div').filter({ hasText: EVENT.title }).filter({ has: pP.getByRole('button', { name: 'Unduh sertifikat' }) }).last();
  const dlBtn = certCard.getByRole('button', { name: 'Unduh sertifikat' }).first();
  const [download] = await Promise.all([pP.waitForEvent('download', { timeout: 60000 }), click(pP, dlBtn)]);
  const pdfPath = path.join(OUT, 'assets', 'sertifikat.pdf');
  await download.saveAs(pdfPath);
  execFileSync('pdftoppm', ['-png', '-r', '110', '-singlefile', pdfPath, path.join(OUT, 'assets', 'sertifikat')]);
  overlay('pdf', 5.2, { t: now() + 0.2, file: 'assets/sertifikat.png', label: 'sertifikat-seminar-nasional-bem.pdf (hasil unduhan)' });
  await hold(5600);
  await dbg(pP, 's4-unduh');
  cap('Kode sertifikat dapat diverifikasi siapa pun di halaman publik /verify', 4.6);
  await glide(pP, 720, 60, 600);
  await pP.goto(`/verify/${CERT.verify_code}`);
  await pP.getByText('Sertifikat valid').first().waitFor({ timeout: 30000 });
  await hold(800);
  await hover(pP, pP.getByText('Sertifikat valid').first());
  await dbg(pP, 's4-verify');
  await hold(4400);
  endSection();
  saveTL();

  // ======================= 05 VIEW 360 DAN AUDIT TRAIL =======================
  await pK.goto(`/panel/${ORG}/events/${EVENT.id}/peserta`);
  await pK.getByRole('heading', { level: 1 }).first().waitFor();
  await sleep(1500);
  await pK.mouse.move(800, 300); mousePos.set(pK, { x: 800, y: 300 });
  await recK.start();
  await sleep(500);
  section('s5', 'View 360 dan audit trail');
  show('panitia');
  cap('Panel panitia: daftar peserta event', 3.2);
  await hold(1000);
  const row = pK.getByRole('row').filter({ hasText: 'Peserta Demo' }).first();
  let via360 = false;
  if (await row.isVisible().catch(() => false)) {
    const l = row.getByRole('link', { name: 'Lihat 360' });
    if (await l.count()) { await click(pK, l); via360 = true; }
  }
  if (!via360) { await glide(pK, 720, 120, 500); await pK.goto(`/panel/${ORG}/peserta/${PESERTA_ID}`); }
  await pK.waitForURL(/\/peserta\/[0-9a-f-]{36}/);
  await pK.getByRole('heading', { level: 1 }).first().waitFor();
  await hold(900);
  cap('View 360 peserta: daftar, bayar, tiket, hadir, dan sertifikat dalam satu halaman', 5);
  await dbg(pK, 's5-360');
  await hold(3200);
  await smoothScroll(pK, 520);
  cap('Setiap aktivitas diberi badge sistem sumber dan request_id untuk ditelusuri', 5);
  await hold(2800);
  await smoothScroll(pK, 420);
  await hold(2200);
  await dbg(pK, 's5-360b');
  // ledger / keuangan event
  await glide(pK, 720, 120, 500);
  await pK.goto(`/panel/${ORG}/events/${EVENT.id}/keuangan`);
  await pK.getByText('Pemasukan tiket').first().waitFor({ timeout: 30000 });
  await hold(600);
  cap('Ledger keuangan: pemasukan tiket sandbox, sponsor, pengeluaran, dan pembalikan', 5);
  await hold(1600);
  await smoothScroll(pK, 640);
  await hold(1400);
  await smoothScroll(pK, 520);
  await hold(2600);
  await dbg(pK, 's5-ledger');
  pause();
  await recK.stop();
  // admin: verifikasi rantai audit + integrasi/DLQ
  await pA.goto('/admin/audit');
  await pA.getByRole('button', { name: /Verifikasi rantai audit/ }).first().waitFor({ timeout: 30000 });
  await pA.mouse.move(900, 500); mousePos.set(pA, { x: 900, y: 500 });
  await sleep(1200);
  await recA.start();
  await sleep(500);
  show('admin');
  cap('Audit trail berantai HMAC: setiap entri terkunci ke entri sebelumnya', 4.6);
  await hold(1400);
  await click(pA, pA.getByRole('button', { name: /Verifikasi rantai audit/ }).first());
  await pA.getByText(/utuh|valid|tidak ada perubahan/i).first().waitFor({ timeout: 60000 }).catch(() => {});
  await hold(900);
  cap('Verifikasi rantai: seluruh entri utuh, tidak ada yang diubah diam-diam', 4.6);
  await dbg(pA, 's5-verify');
  await hold(3200);
  await glide(pA, 260, 340, 600);
  await click(pA, pA.getByRole('link', { name: 'Integrasi' }).first(), { scroll: false });
  await pA.getByText('Kesehatan layanan').first().waitFor({ timeout: 30000 });
  await hold(800);
  cap('Panel Integrasi: kesehatan core, RabbitMQ, sistem absensi mitra, Tripay, dan email', 4.8);
  await hold(2600);
  const dlqRow = pA.getByRole('row').filter({ hasText: 'absensi-sync.dlq' }).first();
  await ensureVisible(pA, dlqRow, 260);
  cap('Pesan yang gagal berkali-kali masuk DLQ; admin dapat mengintip lalu mengirim ulang', 5.4);
  await hold(1200);
  await click(pA, dlqRow.getByRole('button', { name: /Lihat pesan/ }));
  const dlqDlg = pA.getByRole('dialog').first();
  await dlqDlg.waitFor({ timeout: 30000 }).catch(() => {});
  await hold(1500);
  const peek = dlqDlg.getByText('Isi pesan (disamarkan)').first();
  if (await peek.count()) { await click(pA, peek, { scroll: false }); }
  await hold(900);
  await dbg(pA, 's5-dlq');
  await hold(4200);
  endSection();
  await recA.stop();
  await recP.stop();
  saveTL();
  log('selesai; frame:', Object.fromEntries(Object.entries(TL.recs).map(([k, v]) => [k, v.length])));
} catch (e) {
  for (const [n, p] of [['err-peserta', pP], ['err-panitia', pK], ['err-admin', pA]]) await p.screenshot({ path: path.join(OUT, 'debug', n + '.png') }).catch(() => {});
  saveTL();
  console.error('GAGAL:', scrub(e.stack || e.message));
  process.exitCode = 1;
} finally {
  if (scanBrowser) await scanBrowser.close().catch(() => {});
  await browser.close();
}
