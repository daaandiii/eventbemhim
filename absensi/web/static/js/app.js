// UI pemindai petugas gerbang (vanilla JS, ES module). PLAN §4d bagian UI.
// DOM hanya lewat textContent/createElement; tanpa innerHTML (CSP Trusted Types).
import {
  backoffDelay,
  classifyScanned,
  describeResult,
  formatJam,
  formatShortCodeInput,
  formatTanggalJam,
  isManualLocked,
  isRetryableStatus,
  localInvalidFormat,
  normalizeShortCode,
  parseRetryAfter,
  PENDING_VIEW,
  RecentCodes,
  SCAN_TIMEOUT_MS,
  ScanFlow,
  ScanQueue,
  scanRequestBody,
  shortCodeError,
  uuidv4,
} from './core.js';

const BASE = '/absensi/';
const API = '/absensi/api/v1';
const ZXING_DIR = '/absensi/vendor/zxing-wasm-3.1.3/';
const DEVICE_STORE = 'ebh_absensi_device_v1';
const QUEUE_PREFIX = 'ebh_absensi_queue_v1:';
const PAGE_TITLE = 'Absensi QR untuk Petugas Gerbang';
const HINT_AIM = 'Arahkan kamera ke kode QR tiket.';

const $ = (id) => document.getElementById(id);

const el = {
  home: $('view-home'),
  main: $('utama'),
  homeLead: $('home-lead'),
  homeNotice: $('home-notice'),
  homeHint: $('home-hint'),
  homeActions: $('home-actions'),
  btnStart: $('btn-start'),
  btnHomeManual: $('btn-home-manual'),
  enroll: $('home-enroll'),
  enrollTokenText: $('enroll-token-text'),
  enrollTokenBox: $('enroll-token-box'),
  btnEnrollToken: $('btn-enroll-token'),
  btnEnrollUseCode: $('btn-enroll-use-code'),
  enrollForm: $('enroll-form'),
  enrollCode: $('enroll-code'),
  enrollError: $('enroll-error'),
  btnEnrollCode: $('btn-enroll-code'),
  scan: $('view-scan'),
  video: $('video'),
  scanDevice: $('scan-device'),
  scanQueue: $('scan-queue'),
  scanQueueText: $('scan-queue-text'),
  btnStop: $('btn-stop'),
  scanHint: $('scan-hint'),
  camProblem: $('camera-problem'),
  camProblemTitle: $('camera-problem-title'),
  camProblemText: $('camera-problem-text'),
  camProblemSteps: $('camera-problem-steps'),
  btnCamRetry: $('btn-camera-retry'),
  btnManual: $('btn-manual'),
  manual: $('manual'),
  manualForm: $('manual-form'),
  manualCode: $('manual-code'),
  manualError: $('manual-error'),
  btnManualSubmit: $('btn-manual-submit'),
  btnManualBack: $('btn-manual-back'),
  result: $('result'),
  resultTitle: $('result-title'),
  resultDetail: $('result-detail'),
  resultMeta: $('result-meta'),
  resultNext: $('result-next'),
  live: $('live'),
  toast: $('toast'),
};

const st = {
  device: $('st-device'),
  valid: $('st-valid'),
  camera: $('st-camera'),
  decoder: $('st-decoder'),
  wake: $('st-wake'),
  queue: $('st-queue'),
};

// ---------- Penyimpanan (selalu dibungkus try/catch) ----------

function pickStorage(kind) {
  try {
    const s = window[kind];
    s.setItem('__ebh_t', '1');
    s.removeItem('__ebh_t');
    return s;
  } catch {
    return null;
  }
}

const session = pickStorage('sessionStorage');
const local = pickStorage('localStorage');

function loadDevice() {
  try {
    const raw = session ? session.getItem(DEVICE_STORE) : null;
    if (!raw) return null;
    const d = JSON.parse(raw);
    if (d && typeof d.device_key === 'string' && typeof d.device_id === 'string') return d;
  } catch {
    // Data rusak: anggap belum terpasang.
  }
  return null;
}

function saveDevice(d) {
  try {
    if (session) session.setItem(DEVICE_STORE, JSON.stringify(d));
  } catch {
    // Tetap di memori selama tab terbuka.
  }
}

function clearDevice() {
  try {
    if (session) session.removeItem(DEVICE_STORE);
  } catch {
    // abaikan
  }
}

let device = loadDevice();
let queue = device ? new ScanQueue(local, QUEUE_PREFIX + device.device_id) : null;

// ---------- Utilitas ----------

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function named(name, message = name) {
  const e = new Error(message);
  e.name = name;
  return e;
}

function setSt(node, state, text) {
  node.dataset.state = state;
  node.textContent = text;
}

function setNotice(notice) {
  if (!notice) {
    el.homeNotice.hidden = true;
    el.homeNotice.textContent = '';
    return;
  }
  el.homeNotice.className = `notice notice-${notice.tone || 'neutral'}`;
  el.homeNotice.textContent = notice.text;
  el.homeNotice.hidden = false;
}

function setFieldError(input, node, text) {
  node.textContent = text;
  node.hidden = false;
  input.setAttribute('aria-invalid', 'true');
}

function clearFieldError(input, node) {
  node.textContent = '';
  node.hidden = true;
  input.removeAttribute('aria-invalid');
}

function setBusy(btn, busy, text) {
  if (busy) {
    btn.dataset.label = btn.textContent;
    btn.textContent = text;
    btn.disabled = true;
  } else {
    if (btn.dataset.label) btn.textContent = btn.dataset.label;
    btn.disabled = false;
  }
}

function announce(text) {
  el.live.textContent = '';
  setTimeout(() => {
    el.live.textContent = text;
  }, 60);
}

let toastTimer = 0;
function toast(text, ms = 2600) {
  el.toast.textContent = text;
  el.toast.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    el.toast.hidden = true;
  }, ms);
}

function vibrate(tone) {
  try {
    if (!navigator.vibrate) return;
    if (tone === 'valid') navigator.vibrate(80);
    else if (tone === 'rejected' || tone === 'used') navigator.vibrate([180, 80, 180]);
    else navigator.vibrate([50, 60, 50]);
  } catch {
    // abaikan
  }
}

function problemDetail(data) {
  return data && typeof data.detail === 'string' ? data.detail.trim() : '';
}

// ---------- API ----------

async function request(path, { body, deviceKey, timeoutMs = SCAN_TIMEOUT_MS } = {}) {
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), timeoutMs);
  const headers = { 'Content-Type': 'application/json', Accept: 'application/json, application/problem+json' };
  if (deviceKey) headers['X-Device-Key'] = deviceKey;
  try {
    const res = await fetch(API + path, {
      method: 'POST',
      headers,
      body: JSON.stringify(body || {}),
      signal: ctrl.signal,
      credentials: 'omit',
      cache: 'no-store',
      referrerPolicy: 'no-referrer',
    });
    let data = null;
    if ((res.headers.get('Content-Type') || '').includes('json')) {
      try {
        data = await res.json();
      } catch {
        data = null;
      }
    }
    return { status: res.status, ok: res.ok, data, retryAfterMs: parseRetryAfter(res.headers.get('Retry-After')) };
  } catch {
    return { status: 0, ok: false, data: null, error: ctrl.signal.aborted ? 'timeout' : 'network', retryAfterMs: null };
  } finally {
    clearTimeout(timer);
  }
}

// ---------- Mesin status & status pemindai ----------

const flow = new ScanFlow();
const recent = new RecentCodes();

function go(next) {
  const ok = flow.to(next);
  if (!ok && typeof console !== 'undefined') console.warn(`transisi ditolak: ${flow.state} -> ${next}`);
  return ok;
}

let scanActive = false;
let manualFromHome = false;
let lastSource = 'camera'; // sumber kiriman terakhir: camera | manual
let manualLockedUntil = 0;
let lockTimer = 0;
let cameraState = 'off'; // off | starting | on | error
let detectorFailed = false;

// ---------- Beranda & pasang perangkat ----------

let enrollToken = null;

function parseEnrollToken() {
  const params = new URLSearchParams(location.hash.replace(/^#/, ''));
  const t = (params.get('t') || '').trim();
  return t.length >= 16 && t.length <= 512 ? t : null;
}

function isEnrollPath() {
  return /\/pasang\/?$/.test(location.pathname);
}

function renderHome(opts = {}) {
  el.home.hidden = false;
  el.scan.hidden = true;
  el.home.inert = false;
  document.title = PAGE_TITLE;
  setNotice(opts.notice || null);

  const enrollMode = isEnrollPath();
  if (enrollMode) {
    el.homeLead.textContent = 'Pasang HP ini sebagai pemindai gerbang dengan tautan atau kode dari panel panitia.';
  } else {
    el.homeLead.textContent = 'Periksa status perangkat ini, lalu mulai memindai tiket peserta.';
  }

  if (device) {
    setSt(st.device, 'ok', device.label || 'Terpasang');
    renderValidity();
  } else {
    setSt(st.device, 'bad', 'Belum terpasang');
    setSt(st.valid, 'wait', 'Belum ada');
  }

  el.homeActions.hidden = !device || enrollMode;
  el.enroll.hidden = Boolean(device) && !enrollMode;
  const tokenMode = enrollMode && Boolean(enrollToken);
  el.enrollTokenText.hidden = !tokenMode;
  el.enrollTokenBox.hidden = !tokenMode;
  el.enrollForm.hidden = tokenMode;
  if (enrollMode && device && !opts.notice) {
    setNotice({
      tone: 'neutral',
      text: `Perangkat ini sudah terpasang sebagai ${device.label || 'pemindai'}. Memasang ulang akan mengganti pemasangan lama.`,
    });
  }

  updateQueueUI();
  checkCamera();
  checkDecoder();
  checkWake();
  if (opts.focus) el.main.focus({ preventScroll: false });
}

function renderValidity() {
  const now = Date.now();
  const from = Date.parse(device.valid_from);
  const until = Date.parse(device.valid_until);
  if (!Number.isNaN(until) && now > until) {
    setSt(st.valid, 'bad', `Berakhir ${formatTanggalJam(device.valid_until)}`);
  } else if (!Number.isNaN(from) && now < from) {
    setSt(st.valid, 'warn', `Mulai ${formatTanggalJam(device.valid_from)}`);
  } else if (!Number.isNaN(until)) {
    setSt(st.valid, 'ok', `Sampai ${formatTanggalJam(device.valid_until)}`);
  } else {
    setSt(st.valid, 'warn', 'Tidak diketahui');
  }
}

function hintLines() {
  const lines = [];
  if (el.homeHint.dataset.camera) lines.push(el.homeHint.dataset.camera);
  if (el.homeHint.dataset.wake) lines.push(el.homeHint.dataset.wake);
  el.homeHint.textContent = lines.join(' ');
  el.homeHint.hidden = lines.length === 0;
}

async function checkCamera() {
  el.homeHint.dataset.camera = '';
  if (!window.isSecureContext) {
    setSt(st.camera, 'bad', 'Butuh HTTPS');
    el.homeHint.dataset.camera = 'Kamera hanya bisa dipakai lewat alamat HTTPS.';
    hintLines();
    return;
  }
  if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
    setSt(st.camera, 'bad', 'Tidak didukung');
    hintLines();
    return;
  }
  let state = 'prompt';
  try {
    if (navigator.permissions && navigator.permissions.query) {
      state = (await navigator.permissions.query({ name: 'camera' })).state;
    }
  } catch {
    state = 'prompt';
  }
  if (state === 'granted') setSt(st.camera, 'ok', 'Diizinkan');
  else if (state === 'denied') {
    setSt(st.camera, 'bad', 'Ditolak');
    el.homeHint.dataset.camera = 'Izinkan kamera di pengaturan situs pada peramban, lalu muat ulang halaman ini.';
  } else setSt(st.camera, 'warn', 'Diminta saat mulai');
  hintLines();
}

function checkWake() {
  if ('wakeLock' in navigator) {
    setSt(st.wake, 'ok', 'Didukung');
    el.homeHint.dataset.wake = '';
  } else {
    setSt(st.wake, 'warn', 'Tidak didukung');
    el.homeHint.dataset.wake = 'Atur kunci layar otomatis ke Tidak pernah selama bertugas.';
  }
  hintLines();
}

async function checkDecoder() {
  if (detectorKind) {
    setSt(st.decoder, 'ok', detectorKind === 'native' ? 'Bawaan peramban' : 'Siap (zxing-wasm 3.1.3)');
    return;
  }
  setSt(st.decoder, 'wait', 'Memeriksa');
  const native = await nativeSupportsQR();
  if (!native) setSt(st.decoder, 'wait', 'Menyiapkan (sekitar 1 MB)');
  try {
    await ensureDetector();
    setSt(st.decoder, 'ok', detectorKind === 'native' ? 'Bawaan peramban' : 'Siap (zxing-wasm 3.1.3)');
  } catch {
    setSt(st.decoder, 'bad', 'Gagal disiapkan');
  }
}

function enrollErrorText(r, tokenMode) {
  // Detail server (Bahasa Indonesia) lebih spesifik, mis. token sudah dipakai.
  const detail = problemDetail(r.data);
  if (detail && (r.status === 401 || r.status === 409 || r.status === 410 || r.status === 429)) return detail;
  if (r.status === 0) {
    return r.error === 'timeout'
      ? 'Server terlalu lama merespons. Coba lagi sebentar lagi.'
      : 'Koneksi terputus. Periksa internet Anda, lalu coba lagi.';
  }
  if (r.status === 429) return 'Terlalu banyak percobaan. Tunggu sebentar, lalu coba lagi.';
  if (r.status === 400 || r.status === 422) {
    return tokenMode
      ? 'Tautan pemasangan tidak valid. Minta kode baru di panel panitia.'
      : 'Kode pemasangan tidak valid. Periksa lagi 8 karakternya.';
  }
  if (r.status === 401 || r.status === 404 || r.status === 409 || r.status === 410) {
    return tokenMode
      ? 'Kode pemasangan kedaluwarsa. Minta kode baru di panel panitia.'
      : 'Kode pemasangan salah atau kedaluwarsa. Minta kode baru di panel panitia.';
  }
  return 'Perangkat belum bisa dipasang. Coba lagi sebentar lagi.';
}

async function enroll(body, btn, tokenMode) {
  setBusy(btn, true, 'Memasang...');
  const r = await request('/devices/enroll', { body, timeoutMs: 10000 });
  setBusy(btn, false);
  const d = r.data;
  if (r.ok && d && typeof d.device_key === 'string' && typeof d.device_id === 'string') {
    device = {
      device_id: d.device_id,
      device_key: d.device_key,
      event_ref: d.event_ref,
      label: typeof d.label === 'string' ? d.label : '',
      valid_from: d.valid_from,
      valid_until: d.valid_until,
    };
    saveDevice(device);
    queue = new ScanQueue(local, QUEUE_PREFIX + device.device_id);
    enrollToken = null;
    el.enrollCode.value = '';
    history.replaceState(null, '', BASE);
    renderHome({ notice: { tone: 'valid', text: `Perangkat terpasang untuk ${device.label || 'gerbang ini'}.` }, focus: true });
    flushQueue();
    return;
  }
  const msg = enrollErrorText(r, tokenMode);
  if (tokenMode) {
    const final = r.status !== 0 && r.status !== 429 && !isRetryableStatus(r.status);
    if (final) {
      // Token sekali pakai sudah tidak berguna: buang dari alamat dan tampilkan form kode.
      enrollToken = null;
      history.replaceState(null, '', location.pathname);
      renderHome();
    }
    setNotice({ tone: 'rejected', text: msg });
  } else {
    setFieldError(el.enrollCode, el.enrollError, msg);
    el.enrollCode.focus();
  }
}

el.btnEnrollToken.addEventListener('click', () => {
  if (enrollToken) enroll({ enroll_token: enrollToken }, el.btnEnrollToken, true);
});

el.btnEnrollUseCode.addEventListener('click', () => {
  el.enrollTokenText.hidden = true;
  el.enrollTokenBox.hidden = true;
  el.enrollForm.hidden = false;
  el.enrollCode.focus();
});

el.enrollCode.addEventListener('input', () => {
  el.enrollCode.value = formatShortCodeInput(el.enrollCode.value);
  clearFieldError(el.enrollCode, el.enrollError);
});

el.enrollForm.addEventListener('submit', (e) => {
  e.preventDefault();
  const n = normalizeShortCode(el.enrollCode.value);
  if (!n.ok) {
    const text = n.reason === 'length' || n.reason === 'empty' ? 'Kode pemasangan harus 8 karakter.' : shortCodeError(n.reason).replace('tiket', 'pemasangan');
    setFieldError(el.enrollCode, el.enrollError, text);
    el.enrollCode.focus();
    return;
  }
  clearFieldError(el.enrollCode, el.enrollError);
  enroll({ enroll_code: n.value }, el.btnEnrollCode, false);
});

// ---------- Pembaca QR: native atau ponyfill zxing-wasm ----------

let detector = null;
let detectorKind = '';
let detectorPromise = null;
let zxingPromise = null;
// ?decoder=zxing memaksa ponyfill (uji di peramban yang punya BarcodeDetector).
const forceZxing = new URLSearchParams(location.search).get('decoder') === 'zxing';

async function nativeSupportsQR() {
  if (forceZxing || !('BarcodeDetector' in window)) return false;
  try {
    const formats = await window.BarcodeDetector.getSupportedFormats();
    return Array.isArray(formats) && formats.includes('qr_code');
  } catch {
    return false;
  }
}

function prepareZxing() {
  if (!zxingPromise) {
    const api = window.BarcodeDetectionAPI;
    if (!api || typeof api.prepareZXingModule !== 'function') {
      return Promise.reject(named('DecoderError', 'ponyfill tidak termuat'));
    }
    zxingPromise = Promise.resolve(
      api.prepareZXingModule({
        overrides: {
          // Wasm di-host sendiri (tanpa CDN); default ponyfill menunjuk jsDelivr.
          locateFile: (path, prefix) => (path.endsWith('.wasm') ? ZXING_DIR + path : prefix + path),
        },
        fireImmediately: true,
      }),
    ).catch((err) => {
      zxingPromise = null;
      throw err;
    });
  }
  return zxingPromise;
}

function ensureDetector() {
  if (!detectorPromise) {
    detectorPromise = (async () => {
      if (await nativeSupportsQR()) {
        detector = new window.BarcodeDetector({ formats: ['qr_code'] });
        detectorKind = 'native';
        return detector;
      }
      await prepareZxing();
      detector = new window.BarcodeDetectionAPI.BarcodeDetector({ formats: ['qr_code'] });
      detectorKind = 'zxing';
      return detector;
    })().catch((err) => {
      detectorPromise = null;
      detector = null;
      detectorKind = '';
      throw err;
    });
  }
  return detectorPromise;
}

// ---------- Kamera & Wake Lock ----------

let stream = null;
let restartTries = 0;
let wakeLock = null;

async function requestWakeLock() {
  if (!('wakeLock' in navigator) || document.visibilityState !== 'visible' || wakeLock) return;
  try {
    wakeLock = await navigator.wakeLock.request('screen');
    wakeLock.addEventListener('release', () => {
      wakeLock = null;
    });
  } catch {
    wakeLock = null;
  }
}

function releaseWakeLock() {
  if (wakeLock) {
    wakeLock.release().catch(() => {});
    wakeLock = null;
  }
}

async function startCamera() {
  if (!window.isSecureContext) throw named('InsecureContextError');
  if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) throw named('NotSupportedError');
  cameraState = 'starting';
  const s = await navigator.mediaDevices.getUserMedia({
    audio: false,
    video: { facingMode: { ideal: 'environment' }, width: { ideal: 1280 }, height: { ideal: 720 } },
  });
  if (!scanActive) {
    s.getTracks().forEach((t) => t.stop());
    cameraState = 'off';
    throw named('AbortError');
  }
  stream = s;
  for (const t of s.getVideoTracks()) t.addEventListener('ended', onTrackEnded);
  el.video.srcObject = s;
  try {
    await el.video.play();
  } catch {
    // Video muted + playsinline biasanya diizinkan autoplay; frame tetap dibaca.
  }
  cameraState = 'on';
}

function stopCamera() {
  if (stream) {
    for (const t of stream.getTracks()) {
      t.removeEventListener('ended', onTrackEnded);
      t.stop();
    }
  }
  stream = null;
  el.video.srcObject = null;
  cameraState = 'off';
}

async function onTrackEnded() {
  if (!scanActive) return;
  stopCamera();
  if (restartTries >= 3) {
    cameraState = 'error';
    showCameraProblem(named('NotReadableError'));
    if (flow.state === 'scanning' || flow.state === 'starting') go('blocked');
    return;
  }
  restartTries += 1;
  await sleep(400 * restartTries);
  if (scanActive) bootCamera();
}

function cameraTrackAlive() {
  const t = stream && stream.getVideoTracks()[0];
  return Boolean(t && t.readyState === 'live');
}

function showCameraProblem(err) {
  const name = err && err.name;
  let title = 'Kamera tidak bisa dipakai';
  let text = 'Kamera tidak bisa dibuka. Muat ulang halaman, atau ketik kode tiket di bawah.';
  let steps = false;
  if (name === 'NotAllowedError' || name === 'SecurityError' || name === 'PermissionDeniedError') {
    title = 'Izin kamera ditolak';
    text = 'Izin kamera ditolak. Izinkan kamera di pengaturan peramban, atau ketik kode tiket di bawah.';
    steps = true;
  } else if (name === 'InsecureContextError') {
    text = 'Kamera hanya bisa dipakai lewat alamat HTTPS. Buka halaman ini lewat https://, atau ketik kode tiket di bawah.';
  } else if (name === 'NotSupportedError') {
    text = 'Peramban ini tidak mendukung kamera. Pakai Chrome atau Safari versi terbaru, atau ketik kode tiket di bawah.';
  } else if (name === 'DecoderError') {
    title = 'Pembaca QR belum siap';
    text = 'Pembaca QR gagal disiapkan. Periksa koneksi, lalu ketuk Coba lagi, atau ketik kode tiket di bawah.';
  }
  el.camProblemTitle.textContent = title;
  el.camProblemText.textContent = text;
  el.camProblemSteps.hidden = !steps;
  el.camProblem.hidden = false;
  el.scanHint.hidden = true;
  el.scan.dataset.camera = 'blocked';
}

function hideCameraProblem() {
  el.camProblem.hidden = true;
  el.scanHint.hidden = false;
  delete el.scan.dataset.camera;
}

async function bootCamera() {
  hideCameraProblem();
  setHint('Menyiapkan kamera...');
  try {
    await startCamera();
    restartTries = 0;
  } catch (err) {
    if (!scanActive) return;
    cameraState = 'error';
    showCameraProblem(err);
    if (flow.state === 'starting' || flow.state === 'scanning') go('blocked');
    return;
  }
  if (detectorFailed) {
    showCameraProblem(named('DecoderError'));
    if (flow.state === 'starting' || flow.state === 'scanning') go('blocked');
    return;
  }
  // Termasuk 'scanning': kamera yang dinyalakan ulang setelah track berakhir.
  if (flow.state === 'starting' || flow.state === 'blocked' || flow.state === 'scanning') resumeScanning();
}

async function bootDetector() {
  try {
    await ensureDetector();
    detectorFailed = false;
  } catch {
    if (!scanActive) return;
    detectorFailed = true;
    showCameraProblem(named('DecoderError'));
    if (flow.state === 'starting' || flow.state === 'scanning') go('blocked');
    return;
  }
  if (scanActive && (flow.state === 'starting' || flow.state === 'blocked') && cameraState === 'on') resumeScanning();
}

function setHint(text) {
  el.scanHint.textContent = text;
}

// ---------- Pemindai ----------

function startScanner() {
  if (!device || scanActive) return;
  scanActive = true;
  el.home.hidden = true;
  el.scan.hidden = false;
  document.title = `Pemindai gerbang | ${PAGE_TITLE}`;
  if (!history.state || history.state.view !== 'scan') history.pushState({ view: 'scan' }, '', `${location.pathname}${location.search}#pindai`);
  el.scanDevice.textContent = `Perangkat: ${device.label || 'tanpa label'}`;
  updateQueueUI();
  go('starting');
  requestWakeLock();
  startLoop();
  bootDetector();
  bootCamera();
  el.btnManual.focus({ preventScroll: true });
}

function stopScanner() {
  scanActive = false;
  stopLoop();
  stopCamera();
  releaseWakeLock();
  clearTimeout(resultTimer);
  clearTimeout(busyTimer);
  el.result.hidden = true;
  el.manual.hidden = true;
  el.home.inert = false;
  el.scan.inert = false;
  hideCameraProblem();
  go('idle');
}

function resumeScanning() {
  if (!scanActive) {
    go('idle');
    return;
  }
  if (cameraState === 'on' && detector && !detectorFailed) {
    go('scanning');
    hideCameraProblem();
    setHint(HINT_AIM);
  } else if (cameraState === 'error' || detectorFailed) {
    go('blocked');
  } else {
    go('starting');
    setHint(cameraState === 'on' ? 'Menyiapkan pembaca QR...' : 'Menyiapkan kamera...');
  }
}

let loopId = 0;

function startLoop() {
  const id = ++loopId;
  (async () => {
    while (id === loopId) {
      if (flow.acceptsDetection() && detector && el.video.readyState >= 2 && !document.hidden) {
        try {
          const codes = await detector.detect(el.video);
          if (id !== loopId) return;
          if (flow.acceptsDetection() && codes && codes.length) {
            const raw = pickCode(codes);
            if (raw) onDetected(raw);
          }
        } catch {
          // Frame belum siap atau galat sesaat: coba lagi di putaran berikutnya.
        }
      }
      await sleep(detectorKind === 'native' ? 120 : 220);
    }
  })();
}

function stopLoop() {
  loopId += 1;
}

// QR terbesar di bingkai = tiket yang paling dekat ke kamera.
function pickCode(codes) {
  let best = null;
  let bestArea = -1;
  for (const c of codes) {
    if (!c || typeof c.rawValue !== 'string' || c.rawValue === '') continue;
    const b = c.boundingBox;
    const area = b ? b.width * b.height : 0;
    if (area > bestArea) {
      best = c.rawValue;
      bestArea = area;
    }
  }
  return best;
}

let lastRepeatToast = 0;

function repeatToast() {
  const now = Date.now();
  if (now - lastRepeatToast < 2500) return;
  lastRepeatToast = now;
  toast('Kode ini baru saja dipindai.');
}

function onDetected(raw) {
  lastSource = 'camera';
  const c = classifyScanned(raw);
  const key = c.field ? `${c.field}:${c.value}` : `raw:${raw.slice(0, 128)}`;
  if (recent.isRecent(key)) {
    repeatToast();
    return;
  }
  recent.mark(key);
  if (!c.field) {
    showResult(localInvalidFormat(), {});
    return;
  }
  const queued = queue && queue.findByValue(c.field, c.value);
  if (queued) {
    // Kiriman lama masih menunggu: tampilkan statusnya, jangan buat kiriman baru.
    showResult(PENDING_VIEW, { at: queued.scanned_at });
    return;
  }
  submitScan({ [c.field]: c.value }, 'camera');
}

let busyTimer = 0;

function showBusySoon() {
  clearTimeout(busyTimer);
  busyTimer = setTimeout(() => {
    if (flow.state !== 'submitting') return;
    el.result.dataset.tone = 'busy';
    el.resultTitle.textContent = 'Memeriksa tiket';
    el.resultDetail.textContent = 'Tunggu sebentar.';
    el.resultMeta.textContent = '';
    el.resultNext.hidden = true;
    el.result.hidden = false;
  }, 300);
}

async function submitScan(payload, source) {
  if (!device) return;
  const item = {
    id: uuidv4(),
    ...payload,
    scanned_at: new Date().toISOString(),
    created_at: Date.now(),
    attempts: 0,
    next_at: 0,
  };
  go('submitting');
  setHint('Memeriksa tiket...');
  if (navigator.onLine === false) {
    enqueue(item, null);
    showResult(PENDING_VIEW, { at: item.scanned_at, manual: source === 'manual' });
    return;
  }
  showBusySoon();
  const r = await request('/scans', { body: scanRequestBody(item), deviceKey: device.device_key });
  handleLiveResponse(r, item, source);
}

function enqueue(item, retryAfterMs) {
  if (!queue) return;
  const attempts = (item.attempts || 0) + 1;
  queue.add({ ...item, attempts, next_at: Date.now() + (retryAfterMs ?? backoffDelay(attempts)) });
  updateQueueUI();
  scheduleFlush();
}

function handleLiveResponse(r, item, source) {
  const meta = { at: item.scanned_at, manual: source === 'manual' };
  if (r.ok && r.data && typeof r.data.result === 'string') {
    showResult(describeResult(r.data), meta);
    return;
  }
  if (r.status === 401) {
    onRevoked(r.data);
    return;
  }
  // 429 MANUAL_ENTRY_LOCKED = input kode pendek dikunci sementara; 429 lain
  // (RATE_LIMITED) bersifat sementara dan diantrekan ulang sesuai Retry-After.
  if (r.status === 429 && source === 'manual' && isManualLocked(r.data)) {
    onManualLocked(r.retryAfterMs);
    return;
  }
  if (r.status === 0 || r.ok || isRetryableStatus(r.status)) {
    // Timeout, galat jaringan, 5xx, 408, 429, atau 2xx tanpa body sah:
    // aman diulang karena server dedupe (device_id, client_scan_id).
    enqueue(item, r.retryAfterMs);
    showResult(PENDING_VIEW, meta);
    return;
  }
  const detail = problemDetail(r.data);
  if (r.status === 400 || r.status === 422) {
    const v = localInvalidFormat();
    showResult({ ...v, detail: detail || v.detail }, meta);
    return;
  }
  showResult(
    {
      tone: 'rejected',
      title: 'Ditolak',
      detail: detail || 'Server menolak pemindaian ini. Coba lagi, atau hubungi panitia.',
      autoDismissMs: 0,
    },
    meta,
  );
}

// ---------- Layar hasil ----------

let resultTimer = 0;
let afterResult = null;

function showResult(view, meta = {}, after = null) {
  clearTimeout(busyTimer);
  clearTimeout(resultTimer);
  go('result');
  afterResult = after;
  el.result.dataset.tone = view.tone;
  el.resultTitle.textContent = view.title;
  el.resultDetail.textContent = view.detail;
  const parts = [];
  const jam = formatJam(meta.at);
  if (jam) parts.push(`Pukul ${jam} WIB`);
  if (meta.manual) parts.push('input manual');
  el.resultMeta.textContent = parts.join(', ');
  el.resultNext.textContent = after ? 'Kembali ke beranda' : 'Pindai berikutnya';
  el.resultNext.hidden = false;
  el.result.hidden = false;
  el.home.inert = true;
  el.scan.inert = true;
  el.manual.hidden = true;
  announce(`${view.title}. ${view.detail}`);
  vibrate(view.tone);
  if (view.autoDismissMs > 0 && !after) {
    resultTimer = setTimeout(dismissResult, view.autoDismissMs);
  } else {
    el.resultNext.focus({ preventScroll: true });
  }
}

function dismissResult() {
  clearTimeout(resultTimer);
  if (el.result.hidden) return;
  el.result.hidden = true;
  el.home.inert = false;
  el.scan.inert = false;
  const after = afterResult;
  afterResult = null;
  if (after) {
    after();
    return;
  }
  // Input manual dari beranda, atau kamera tidak bisa dipakai: kembali ke form manual.
  if (manualFromHome || (lastSource === 'manual' && scanActive && el.scan.dataset.camera === 'blocked')) {
    openManual(manualFromHome);
    return;
  }
  resumeScanning();
}

el.resultNext.addEventListener('click', dismissResult);
// Hasil VALID boleh ditutup lebih cepat dengan mengetuk di mana saja.
el.result.addEventListener('click', (e) => {
  if (e.target === el.result && el.result.dataset.tone === 'valid') dismissResult();
});

// 401 dari /scans: DEVICE_REVOKED, DEVICE_EXPIRED, atau DEVICE_KEY_INVALID.
function revokedView(problem) {
  const code = problem && typeof problem.code === 'string' ? problem.code : '';
  if (code === 'DEVICE_EXPIRED') {
    return {
      tone: 'rejected',
      title: 'Masa tugas berakhir',
      detail: 'Masa tugas perangkat ini sudah berakhir. Minta panitia memasang ulang bila masih bertugas.',
      autoDismissMs: 0,
    };
  }
  if (code === 'DEVICE_KEY_INVALID') {
    return {
      tone: 'rejected',
      title: 'Perangkat tidak dikenal',
      detail: problemDetail(problem) || 'Kunci perangkat tidak dikenal. Pasang ulang perangkat ini.',
      autoDismissMs: 0,
    };
  }
  return { tone: 'rejected', title: 'Perangkat dicabut', detail: 'Perangkat ini sudah dicabut. Minta panitia memasang ulang.', autoDismissMs: 0 };
}

function onRevoked(problem) {
  clearDevice();
  device = null;
  showResult(
    revokedView(problem),
    {},
    () => {
      const wasPushed = history.state && history.state.view === 'scan';
      stopScanner();
      manualFromHome = false;
      renderHome({ focus: true });
      if (wasPushed) history.back();
    },
  );
}

// ---------- Input manual ----------


function refreshManualLock() {
  clearTimeout(lockTimer);
  const left = manualLockedUntil - Date.now();
  if (left > 0) {
    el.btnManualSubmit.disabled = true;
    setFieldError(
      el.manualCode,
      el.manualError,
      `Terlalu banyak kode salah. Tunggu ${Math.ceil(left / 1000)} detik sebelum mengetik lagi.`,
    );
    lockTimer = setTimeout(refreshManualLock, 1000);
  } else {
    el.btnManualSubmit.disabled = false;
    if (el.manualCode.getAttribute('aria-invalid') === 'true' && el.manualError.textContent.startsWith('Terlalu banyak')) {
      clearFieldError(el.manualCode, el.manualError);
    }
  }
}

function onManualLocked(retryAfterMs) {
  manualLockedUntil = Date.now() + (retryAfterMs || 60000);
  showResult(
    { tone: 'rejected', title: 'Ditolak', detail: 'Terlalu banyak kode salah. Tunggu 1 menit sebelum mengetik lagi.', autoDismissMs: 0 },
    { manual: true },
  );
}

function openManual(fromHome) {
  manualFromHome = Boolean(fromHome);
  if (!device) return;
  go('manual');
  el.btnManualBack.textContent = manualFromHome || !scanActive ? 'Tutup' : 'Kembali ke kamera';
  el.manual.hidden = false;
  el.home.inert = true;
  el.scan.inert = true;
  el.manualCode.value = '';
  clearFieldError(el.manualCode, el.manualError);
  refreshManualLock();
  el.manualCode.focus();
}

function closeManual() {
  el.manual.hidden = true;
  el.home.inert = false;
  el.scan.inert = false;
  clearTimeout(lockTimer);
  if (manualFromHome || !scanActive) {
    manualFromHome = false;
    go('idle');
    el.btnHomeManual.focus();
    return;
  }
  resumeScanning();
  el.btnManual.focus({ preventScroll: true });
}

el.manualCode.addEventListener('input', () => {
  el.manualCode.value = formatShortCodeInput(el.manualCode.value);
  if (Date.now() >= manualLockedUntil) clearFieldError(el.manualCode, el.manualError);
});

el.manualForm.addEventListener('submit', (e) => {
  e.preventDefault();
  if (Date.now() < manualLockedUntil) {
    refreshManualLock();
    return;
  }
  const n = normalizeShortCode(el.manualCode.value);
  if (!n.ok) {
    setFieldError(el.manualCode, el.manualError, shortCodeError(n.reason));
    el.manualCode.focus();
    return;
  }
  clearFieldError(el.manualCode, el.manualError);
  lastSource = 'manual';
  recent.mark(`short_code:${n.value}`);
  const queued = queue && queue.findByValue('short_code', n.value);
  if (queued) {
    showResult(PENDING_VIEW, { at: queued.scanned_at, manual: true });
    return;
  }
  el.manual.hidden = true;
  submitScan({ short_code: n.value }, 'manual');
});

el.btnManualBack.addEventListener('click', closeManual);
el.btnManual.addEventListener('click', () => {
  lastSource = 'manual';
  openManual(false);
});
el.btnHomeManual.addEventListener('click', () => {
  lastSource = 'manual';
  openManual(true);
});

// ---------- Antrean offline ----------

let flushing = false;
let flushTimer = 0;

function updateQueueUI() {
  const n = queue ? queue.size() : 0;
  el.scanQueue.hidden = n === 0;
  el.scanQueueText.textContent = `${n} pemindaian menunggu sinyal`;
  setSt(st.queue, n ? 'warn' : 'ok', n ? `${n} pemindaian menunggu sinyal` : 'Kosong');
}

function scheduleFlush() {
  clearTimeout(flushTimer);
  if (!queue || !device) return;
  const at = queue.nextDueAt();
  if (at == null) return;
  flushTimer = setTimeout(flushQueue, Math.max(250, at - Date.now()));
}

async function flushQueue() {
  if (flushing || !queue || !device) return;
  flushing = true;
  clearTimeout(flushTimer);
  const sum = { sent: 0, rejected: 0, dropped: 0 };
  try {
    for (;;) {
      if (navigator.onLine === false || !device) break;
      const item = queue.nextDue(Date.now());
      if (!item) break;
      const r = await request('/scans', { body: scanRequestBody(item), deviceKey: device.device_key });
      if (r.ok && r.data && typeof r.data.result === 'string') {
        queue.remove(item.id);
        sum.sent += 1;
        if (r.data.result !== 'VALID' && r.data.result !== 'ALREADY_RECORDED') sum.rejected += 1;
      } else if (r.status === 401) {
        if (scanActive && flow.state !== 'submitting' && flow.state !== 'result') onRevoked(r.data);
        else if (!scanActive) {
          clearDevice();
          device = null;
          renderHome({ notice: { tone: 'rejected', text: revokedView(r.data).detail } });
        }
        break;
      } else if (r.status === 0 || r.ok || isRetryableStatus(r.status)) {
        const attempts = (item.attempts || 0) + 1;
        queue.update(item.id, { attempts, next_at: Date.now() + (r.retryAfterMs ?? backoffDelay(attempts)) });
        break;
      } else {
        // 4xx final: request ini tidak akan pernah diterima.
        queue.remove(item.id);
        sum.dropped += 1;
      }
      updateQueueUI();
      await sleep(350); // batas server 3 r/s per perangkat
    }
  } finally {
    flushing = false;
    updateQueueUI();
    scheduleFlush();
  }
  if (sum.sent > 0) {
    toast(
      sum.rejected > 0
        ? `${sum.sent} pemindaian tertunda terkirim, ${sum.rejected} ditolak. Periksa di panel panitia.`
        : `${sum.sent} pemindaian tertunda terkirim.`,
      5000,
    );
  }
  if (sum.dropped > 0) {
    toast(`${sum.dropped} pemindaian tertunda tidak bisa dikirim. Laporkan ke panitia.`, 6000);
  }
}

// ---------- Event global ----------

el.btnStart.addEventListener('click', startScanner);

el.btnStop.addEventListener('click', () => {
  const wasPushed = history.state && history.state.view === 'scan';
  stopScanner();
  renderHome({ focus: true });
  if (wasPushed) history.back();
});

el.btnCamRetry.addEventListener('click', () => {
  hideCameraProblem();
  go('starting');
  if (detectorFailed || !detector) bootDetector();
  if (cameraState !== 'on' || !cameraTrackAlive()) bootCamera();
  else if (!detectorFailed && detector) resumeScanning();
});

window.addEventListener('popstate', (e) => {
  const s = e.state;
  if (scanActive && (!s || s.view !== 'scan')) {
    stopScanner();
    renderHome({ focus: true });
  }
});

document.addEventListener('visibilitychange', () => {
  if (document.visibilityState !== 'visible') return;
  if (scanActive) {
    requestWakeLock();
    if (cameraState !== 'starting' && !cameraTrackAlive() && cameraState !== 'error') bootCamera();
  }
  if (device) flushQueue();
});

window.addEventListener('online', () => {
  if (queue) {
    queue.makeAllDue();
    flushQueue();
  }
});

window.addEventListener('beforeunload', (e) => {
  if (queue && queue.size() > 0) {
    e.preventDefault();
    e.returnValue = '';
  }
});

document.addEventListener('keydown', (e) => {
  if (e.key !== 'Escape') return;
  if (!el.result.hidden && el.resultNext.hidden === false) dismissResult();
  else if (!el.manual.hidden) closeManual();
});

// ---------- Mulai ----------

function boot() {
  if (isEnrollPath()) {
    enrollToken = parseEnrollToken();
  } else if (location.hash) {
    history.replaceState(null, '', location.pathname + location.search);
  }
  renderHome();
  if (device && queue && queue.size() > 0) flushQueue();
}

boot();
