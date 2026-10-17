// UI pemindai petugas gerbang (vanilla JS, ES module). PLAN §4d bagian UI.
// DOM hanya lewat textContent/createElement; tanpa innerHTML (CSP Trusted Types).
import {
  adoptedMismatch,
  adoptOrphans,
  backoffDelay,
  classifyPackResponse,
  classifyScanned,
  classifyScanResponse,
  clockOffset,
  CONFLICT_STORE,
  conflictEntry,
  describeConflict,
  describeFailed,
  describePending,
  describeResult,
  DEVICE_STORE,
  DeviceStore,
  FailedScans,
  failedEntry,
  FailureWindow,
  formatJam,
  formatShortCodeInput,
  formatTanggalJam,
  isAbsensiProblem,
  isInAppBrowser,
  isRetryableStatus,
  localInvalidFormat,
  manualLockedView,
  manualLockFieldText,
  migrateLegacyQueues,
  normalizeShortCode,
  OFFLINE_PACK_PREFIX,
  offlineConflict,
  OfflineConflicts,
  offlineKey,
  offlineStatus,
  OfflineStore,
  offlineSupported,
  offlineUsable,
  offlineUseKeys,
  offlineVerdict,
  offlineView,
  PACK_MIN_GAP_MS,
  PACK_REFRESH_MS,
  packRetryDelay,
  parseOfflinePack,
  parseRetryAfter,
  parseSoundPref,
  PENDING_VIEW,
  pendingList,
  pendingView,
  queueStatusText,
  RecentCodes,
  removeOrphans,
  retireQueue,
  SCAN_PREFIX,
  SCAN_TIMEOUT_MS,
  ScanFlow,
  ScanQueue,
  ScanStore,
  scanRequestBody,
  scanValue,
  serverUse,
  settleQueued,
  shortCodeError,
  toneFor,
  usedVerdict,
  uuidv4,
} from './core.js';

// Impor di atas WAJIB relatif ('./core.js'): index.html memuat app.js dari URL
// berversi /absensi/v/<versi>/js/app.js, sehingga core.js ikut versi yang sama.
const BASE = '/absensi/';
const API = '/absensi/api/v1';
const ZXING_DIR = '/absensi/vendor/zxing-wasm-3.1.3/';
// Service worker harus di /absensi/ (bukan URL berversi) agar scope-nya /absensi/.
const SW_URL = '/absensi/sw.js';
const FAILED_STORE = 'ebh_absensi_failed_v1';
const SOUND_STORE = 'ebh_absensi_sound_v1';
const PAGE_TITLE = 'Absensi QR untuk Petugas Gerbang';
const HINT_AIM = 'Arahkan kamera ke kode QR tiket.';

const $ = (id) => document.getElementById(id);

const el = {
  home: $('view-home'),
  main: $('utama'),
  homeLead: $('home-lead'),
  homeNotice: $('home-notice'),
  homeHint: $('home-hint'),
  failedCard: $('failed-card'),
  failedList: $('failed-list'),
  btnFailedClear: $('btn-failed-clear'),
  conflictCard: $('conflict-card'),
  conflictList: $('conflict-list'),
  btnConflictClear: $('btn-conflict-clear'),
  pendingCard: $('pending-card'),
  pendingList: $('pending-list'),
  pendingQrHint: $('pending-qr-hint'),
  btnPendingSend: $('btn-pending-send'),
  btnPendingClear: $('btn-pending-clear'),
  homeActions: $('home-actions'),
  btnStart: $('btn-start'),
  btnHomeManual: $('btn-home-manual'),
  btnUnpair: $('btn-unpair'),
  enroll: $('home-enroll'),
  inappWarning: $('inapp-warning'),
  btnInappCopy: $('btn-inapp-copy'),
  inappUrlLabel: $('inapp-url-label'),
  inappUrl: $('inapp-url'),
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
  btnSound: $('btn-sound'),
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
  sound: $('st-sound'),
  queue: $('st-queue'),
  offline: $('st-offline'),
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

// Kunci perangkat di localStorage sampai valid_until + 6 jam (BL-52); versi
// lama menyimpannya di sessionStorage sehingga hilang saat tab ditutup.
const deviceStore = new DeviceStore(local, session);
// Antrean semua perangkat di peramban ini, satu kunci per pemindaian.
const scanStore = new ScanStore(local);
// Pemindaian yang gagal dikirim secara final; tetap ada setelah perangkat dicabut.
const failed = new FailedScans(local, FAILED_STORE);
// Paket verifikasi offline dan pemakaian lokal per perangkat (BL-61).
const offlineStore = new OfflineStore(local);
// Pemindaian lolos offline yang ditolak server saat sinkron (mis. duplikat lintas perangkat).
const conflicts = new OfflineConflicts(local, CONFLICT_STORE);

let device = null;
let queue = null;
// Paket offline perangkat aktif: {pack, index, checkedAt, offsetMs}, atau null.
let offline = null;

function setDevice(d) {
  device = d;
  queue = d ? new ScanQueue(scanStore, d) : null;
  // Paket milik pemasangan lama tidak dipakai lagi.
  offlineStore.prune(d ? d.device_id : '');
  offline = d ? offlineStore.load(d) : null;
  resetPackState();
}

function sameDevice(a, b) {
  return (a ? a.device_id : '') === (b ? b.device_id : '');
}

// Antrean pemasangan lama yang kuncinya sudah tidak ada (tab ditutup di versi
// lama, pasang ulang, atau perangkat dilepas) dikirim ulang dengan kunci
// perangkat aktif bila event-nya sama (lihat entryStatus di core.js).
function adoptQueued() {
  if (!device) return 0;
  const n = adoptOrphans(scanStore, device);
  if (n > 0) updateQueueUI();
  return n;
}

function adoptedText(n) {
  return `${n} pemindaian dari pemasangan lama akan dikirim dengan perangkat ini.`;
}

// Minta penyimpanan persisten agar kunci dan antrean tidak dibuang peramban
// saat memori HP penuh. Chrome dan Safari memutuskan sendiri tanpa dialog.
function requestPersistentStorage() {
  try {
    const s = navigator.storage;
    if (!s || typeof s.persist !== 'function') return;
    const already = typeof s.persisted === 'function' ? s.persisted() : Promise.resolve(false);
    Promise.resolve(already)
      .then((yes) => (yes ? true : s.persist()))
      .catch(() => {});
  } catch {
    // abaikan
  }
}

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
    else if (tone === 'offline') navigator.vibrate([80, 60, 80]);
    else if (tone === 'rejected' || tone === 'used') navigator.vibrate([180, 80, 180]);
    else navigator.vibrate([50, 60, 50]);
  } catch {
    // abaikan
  }
}

// ---------- Suara (WebAudio, tanpa berkas audio) ----------
// iPhone tidak mendukung getaran, jadi bunyi adalah satu-satunya umpan balik
// non-visual. AudioContext hanya boleh dibuat/dilanjutkan di dalam ketukan
// pengguna (kebijakan autoplay iOS/Chrome): unlockAudio dipanggil dari handler
// "Mulai memindai", input manual, dan tombol hasil.

const AudioCtor = window.AudioContext || window.webkitAudioContext || null;
let audioCtx = null;
let soundOn = loadSoundPref();

function loadSoundPref() {
  try {
    return parseSoundPref(local ? local.getItem(SOUND_STORE) : null);
  } catch {
    return true;
  }
}

function saveSoundPref(on) {
  try {
    if (local) local.setItem(SOUND_STORE, on ? 'on' : 'off');
  } catch {
    // Tetap berlaku selama tab terbuka.
  }
}

// resume() di Safari lama tidak selalu mengembalikan Promise.
function resumeAudio() {
  try {
    if (!audioCtx || audioCtx.state === 'running') return;
    const p = audioCtx.resume();
    if (p && typeof p.catch === 'function') p.catch(() => {});
  } catch {
    // abaikan; ketukan berikutnya mencoba lagi
  }
}

function unlockAudio() {
  if (!soundOn || !AudioCtor) return;
  if (!audioCtx) {
    // iPhone: tanpa sesi "playback", bunyi Web Audio ikut hilang saat sakelar senyap aktif.
    try {
      if (navigator.audioSession) navigator.audioSession.type = 'playback';
    } catch {
      // API tidak tersedia: abaikan.
    }
    try {
      audioCtx = new AudioCtor();
    } catch {
      audioCtx = null;
      return;
    }
  }
  resumeAudio();
  try {
    // Buffer hening satu sampel: membuka keluaran audio di Safari lama.
    const src = audioCtx.createBufferSource();
    src.buffer = audioCtx.createBuffer(1, 1, 22050);
    src.connect(audioCtx.destination);
    src.start(0);
  } catch {
    // abaikan
  }
}

function beep(tone) {
  if (!soundOn || !audioCtx) return;
  const seq = toneFor(tone);
  if (seq.length === 0) return;
  try {
    resumeAudio();
    let t = audioCtx.currentTime + 0.02;
    for (const n of seq) {
      const dur = n.ms / 1000;
      if (n.hz > 0) {
        const osc = audioCtx.createOscillator();
        const amp = audioCtx.createGain();
        osc.type = n.wave;
        osc.frequency.setValueAtTime(n.hz, t);
        // Amplop naik/turun 10 ms agar tidak terdengar "klik".
        amp.gain.setValueAtTime(0.0001, t);
        amp.gain.exponentialRampToValueAtTime(n.gain, t + 0.01);
        amp.gain.setValueAtTime(n.gain, t + Math.max(0.011, dur - 0.012));
        amp.gain.exponentialRampToValueAtTime(0.0001, t + dur);
        osc.connect(amp);
        amp.connect(audioCtx.destination);
        osc.start(t);
        osc.stop(t + dur + 0.02);
      }
      t += dur;
    }
  } catch {
    // Audio gagal tidak boleh mengganggu pemindaian.
  }
}

function renderSound() {
  el.btnSound.hidden = !AudioCtor;
  el.btnSound.setAttribute('aria-pressed', soundOn ? 'false' : 'true');
  if (!AudioCtor) setSt(st.sound, 'bad', 'Tidak didukung');
  else if (soundOn) setSt(st.sound, 'ok', 'Aktif');
  else setSt(st.sound, 'warn', 'Dibisukan');
}

function setSound(on) {
  soundOn = on;
  saveSoundPref(on);
  renderSound();
  if (on) {
    unlockAudio();
    beep('neutral'); // bunyi uji agar petugas bisa mengatur volume
  }
}

function problemDetail(data) {
  return data && typeof data.detail === 'string' ? data.detail.trim() : '';
}

// ---------- API ----------

async function request(path, { method = 'POST', body, deviceKey, ifNoneMatch, timeoutMs = SCAN_TIMEOUT_MS } = {}) {
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), timeoutMs);
  const headers = { Accept: 'application/json, application/problem+json' };
  const init = { method, headers, signal: ctrl.signal, credentials: 'omit', cache: 'no-store', referrerPolicy: 'no-referrer' };
  if (method === 'POST') {
    headers['Content-Type'] = 'application/json';
    init.body = JSON.stringify(body || {});
  }
  if (deviceKey) headers['X-Device-Key'] = deviceKey;
  // Versi paket offline yang sudah dimiliki: server menjawab 304 bila sama.
  if (ifNoneMatch) headers['If-None-Match'] = `"${ifNoneMatch}"`;
  try {
    const res = await fetch(API + path, init);
    // contentType dipakai untuk membedakan jawaban absensi (problem+json) dari
    // halaman galat CDN/proxy (lihat classifyScanResponse).
    const contentType = res.headers.get('Content-Type') || '';
    let data = null;
    if (contentType.includes('json')) {
      try {
        data = await res.json();
      } catch {
        data = null;
      }
    }
    return { status: res.status, ok: res.ok, data, contentType, retryAfterMs: parseRetryAfter(res.headers.get('Retry-After')) };
  } catch {
    return {
      status: 0,
      ok: false,
      data: null,
      contentType: '',
      error: ctrl.signal.aborted ? 'timeout' : 'network',
      retryAfterMs: null,
    };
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
// Problem 401 dari kiriman antrean saat layar hasil masih tampil: layar
// "Perangkat dicabut" ditunda sampai hasil itu ditutup petugas.
let revokedProblem = null;

// ---------- Beranda & pasang perangkat ----------

let enrollToken = null;

// Aplikasi Layar Utama (iOS) tidak memuat token "Safari/" di user agent;
// jangan dianggap peramban dalam aplikasi.
const standalone = (() => {
  try {
    return navigator.standalone === true || window.matchMedia('(display-mode: standalone)').matches;
  } catch {
    return false;
  }
})();
const inAppBrowser = isInAppBrowser(navigator.userAgent || '', { standalone });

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
  renderInApp(tokenMode);
  if (enrollMode && device && !opts.notice) {
    const n = queue ? queue.size() : 0;
    const kept = n > 0 ? ` ${n} pemindaian yang belum terkirim tetap disimpan dan dikirim ulang bila event-nya sama.` : '';
    setNotice({
      tone: 'neutral',
      text: `Perangkat ini sudah terpasang sebagai ${device.label || 'pemindai'}. Memasang ulang akan mengganti pemasangan lama.${kept}`,
    });
  }

  updateQueueUI(); // termasuk daftar pemindaian tertunda
  renderFailed();
  renderConflicts();
  renderOfflineStatus();
  renderSound();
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
  if (r.status === 0) {
    return r.error === 'timeout'
      ? 'Server terlalu lama merespons. Coba lagi sebentar lagi.'
      : 'Koneksi terputus. Periksa internet Anda, lalu coba lagi.';
  }
  const fromAbsensi = isAbsensiProblem(r);
  // Detail server (Bahasa Indonesia) lebih spesifik, mis. token sudah dipakai.
  const detail = fromAbsensi ? problemDetail(r.data) : '';
  if (detail && (r.status === 401 || r.status === 409 || r.status === 410 || r.status === 429)) return detail;
  if (r.status === 429) return 'Terlalu banyak percobaan. Tunggu sebentar, lalu coba lagi.';
  // Halaman galat CDN/proxy (mis. HTML 403): kode belum diperiksa absensi.
  if (!fromAbsensi) return 'Perangkat belum bisa dipasang. Coba lagi sebentar lagi.';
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
    const rec = {
      device_id: d.device_id,
      device_key: d.device_key,
      event_ref: typeof d.event_ref === 'string' ? d.event_ref : '',
      label: typeof d.label === 'string' ? d.label : '',
      valid_from: d.valid_from,
      valid_until: d.valid_until,
    };
    deviceStore.save(rec);
    setDevice(rec);
    revokedProblem = null;
    enrollToken = null;
    el.enrollCode.value = '';
    history.replaceState(null, '', BASE);
    const adopted = adoptQueued();
    const text = `Perangkat terpasang untuk ${device.label || 'gerbang ini'}.${adopted > 0 ? ` ${adoptedText(adopted)}` : ''}`;
    renderHome({ notice: { tone: 'valid', text }, focus: true });
    requestPersistentStorage();
    flushQueue();
    refreshPack(true);
    return;
  }
  const msg = enrollErrorText(r, tokenMode);
  if (tokenMode) {
    // Token hanya dibuang bila absensi sendiri menolaknya (problem+json 4xx);
    // galat CDN/proxy tidak pernah membakar tautan pemasangan.
    const final = isAbsensiProblem(r) && r.status !== 429 && !isRetryableStatus(r.status);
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

// ---------- Peramban dalam aplikasi (BL-52) ----------
// Token dan kode pemasangan sekali pakai. Di WebView aplikasi lain kamera dan
// penyimpanan kunci bisa tidak berfungsi, jadi petugas diperingatkan sebelum
// menukarnya; menyalin tautan menjadi aksi utama. Tidak pernah memblokir.

function renderInApp(tokenMode) {
  const show = inAppBrowser && !el.enroll.hidden;
  el.inappWarning.hidden = !show;
  if (!show) {
    el.inappUrlLabel.hidden = true;
    el.inappUrl.hidden = true;
  }
  const demote = show && tokenMode;
  el.btnEnrollToken.textContent = demote ? 'Tetap pasang di sini' : 'Pasang perangkat';
  el.btnEnrollToken.className = `btn ${demote ? 'btn-secondary' : 'btn-primary'}`;
}

el.btnInappCopy.addEventListener('click', async () => {
  const url = location.href;
  let copied = false;
  try {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      await navigator.clipboard.writeText(url);
      copied = true;
    }
  } catch {
    copied = false;
  }
  if (copied) {
    toast('Tautan disalin. Buka Chrome atau Safari, lalu tempel di kolom alamat.', 5000);
    return;
  }
  // WebView sering menolak akses papan klip: tampilkan tautan untuk disalin manual.
  el.inappUrl.value = url;
  el.inappUrlLabel.hidden = false;
  el.inappUrl.hidden = false;
  el.inappUrl.focus();
  el.inappUrl.select();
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
  refreshPack(); // daftar offline terbaru sebelum gerbang ramai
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
    showQueued(queued, false);
    return;
  }
  submitScan({ [c.field]: c.value }, 'camera');
}

// Kode yang masih di antrean dipindai lagi. Bila sudah lolos offline, petugas
// melihat "Sudah tercatat" (<= 30 dtk) atau "Sudah dipakai", bukan menunggu sinyal.
function showQueued(queued, manual) {
  if (queued.offline === 'lolos') {
    const v = usedVerdict({ at: queued.scanned_at, by: '' }, serverNow());
    showResult(offlineView(v), { at: queued.scanned_at, manual, offline: true });
    return;
  }
  showResult(PENDING_VIEW, { at: queued.scanned_at, manual });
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
    // Jam server menurut paket offline bila jam HP meleset lebih dari 1 menit.
    scanned_at: new Date(serverNow()).toISOString(),
    created_at: Date.now(),
    attempts: 0,
    next_at: 0,
  };
  go('submitting');
  setHint('Memeriksa tiket...');
  const noSignal = navigator.onLine === false;
  if (noSignal || (Date.now() < breakerUntil && offlineReady())) {
    // Tanpa sinyal, atau server baru saja tidak menjawab: periksa dengan
    // daftar offline tanpa menunggu timeout per tiket (BL-61).
    if (await decideOffline(item, source, null)) return;
    if (noSignal) {
      enqueue(item, null);
      showResult(PENDING_VIEW, { at: item.scanned_at, manual: source === 'manual' });
      return;
    }
  }
  showBusySoon();
  const r = await request('/scans', { body: scanRequestBody(item), deviceKey: device.device_key });
  await handleLiveResponse(r, item, source);
}

function enqueue(item, retryAfterMs) {
  if (!queue) {
    // Perangkat dipensiunkan (401) saat kiriman ini berjalan: jangan hilang diam-diam.
    moveToFailed([item], { reason: 'Perangkat sudah tidak terpasang sebelum pemindaian ini terkirim.' });
    return;
  }
  const attempts = (item.attempts || 0) + 1;
  queue.add({ ...item, attempts, next_at: Date.now() + (retryAfterMs ?? backoffDelay(attempts)) });
  updateQueueUI();
  scheduleFlush();
}

// Hanya jawaban absensi yang final (classifyScanResponse). HTML 403 tantangan
// CDN, 502 proxy, atau timeout tidak pernah tampil sebagai "Ditolak": tiket
// diperiksa dengan daftar offline bila ada (BL-61), selain itu tampil netral;
// keduanya diantrekan ulang dengan client_scan_id yang sama.
async function handleLiveResponse(r, item, source) {
  const meta = { at: item.scanned_at, manual: source === 'manual' };
  const kind = classifyScanResponse(r);
  if (kind !== 'retry') breakerUntil = 0; // absensi menjawab: kembali daring
  if (kind === 'result') {
    showResult(describeResult(r.data), meta);
    recordServerUse(device, item, r.data);
    return;
  }
  if (kind === 'revoked') {
    onRevoked(r.data);
    return;
  }
  if (!device) {
    // Perangkat dipensiunkan oleh kiriman antrean (401) saat kiriman ini berjalan.
    moveToFailed([item], { reason: 'Perangkat sudah tidak terpasang sebelum pemindaian ini terkirim.' });
    showRevokedScreen(revokedProblem);
    return;
  }
  switch (kind) {
    case 'locked':
      // Kunci input kode pendek. Dari kamera (QR berisi kode pendek) cukup
      // diantrekan ulang sesuai Retry-After. Kunci ini kontrol keamanan
      // server, jadi tidak pernah dilewati dengan daftar offline.
      if (source === 'manual') {
        onManualLocked(r.retryAfterMs);
        return;
      }
      enqueue(item, r.retryAfterMs);
      showResult(pendingView(r), meta);
      return;
    case 'invalid': {
      const v = localInvalidFormat();
      showResult({ ...v, detail: problemDetail(r.data) || v.detail }, meta);
      return;
    }
    case 'failed': {
      const detail = problemDetail(r.data) || 'Server tidak bisa memproses pemindaian ini.';
      showResult({ tone: 'rejected', title: 'Tidak bisa diperiksa', detail: `${detail} Arahkan ke meja panitia.`, autoDismissMs: 0 }, meta);
      return;
    }
    default:
      break;
  }
  // Server tidak menjawab (sinyal, CDN, proxy, 5xx). Kiriman ini mungkin
  // sudah sampai; antrean memakai client_scan_id yang sama, jadi aman.
  breakerUntil = Date.now() + OFFLINE_BREAKER_MS;
  if (await decideOffline(item, source, r.retryAfterMs)) return;
  enqueue(item, r.retryAfterMs);
  showResult(pendingView(r), meta);
}

// ---------- Verifikasi offline (BL-61) ----------
// Paket pass event diunduh selagi ada sinyal (GET /scans/offline-pack).
// Saat server tidak terjangkau, QR yang cocok tampil "Lolos offline"
// (bukan Valid) lalu diantrekan seperti biasa; kode pendek (tag 20 bit) tidak
// pernah lolos offline dan tampil "Minta QR tiket"; server tetap yang memutuskan
// saat sinkron, dan penolakan (mis. duplikat lintas perangkat) tampil di kartu
// "Hasil sinkron offline perlu dicek". Putusan offline yang menolak tidak
// diantrekan: peserta diarahkan ke meja panitia.

// Setelah kiriman langsung gagal, pindaian berikutnya selama jendela ini
// langsung diperiksa offline tanpa menunggu timeout 5,5 dtk per tiket.
// Jawaban absensi apa pun (langsung atau dari antrean) menutupnya lagi.
const OFFLINE_BREAKER_MS = 20000;
const PACK_TIMEOUT_MS = 20000;

let breakerUntil = 0;
const offlineGuard = new FailureWindow(10, 60000);
let packLoading = false;
let packError = '';
let packFailures = 0;
let packNextAt = 0;
let packTimer = 0;
// Naik setiap perangkat berganti: jawaban unduhan lama diabaikan.
let packSeq = 0;

// Jam server menurut paket terakhir (selisih di bawah 1 menit diabaikan).
function serverNow() {
  return Date.now() + (offline ? offline.offsetMs : 0);
}

function offlineReady() {
  return Boolean(device && offlineUsable(offline) && offlineSupported());
}

function resetPackState() {
  clearTimeout(packTimer);
  packSeq += 1;
  packLoading = false;
  packError = '';
  packFailures = 0;
  packNextAt = 0;
  breakerUntil = 0;
}

// Paket aktif setelah menunggu hash: paket boleh diperbarui (tab ini atau tab
// lain) selama itu asal event dan perangkatnya sama.
function currentPack(dev, eventRef) {
  return device === dev && offline && offline.pack.event_ref === eventRef ? offline : null;
}

/**
 * Putuskan pindaian dengan daftar offline. true bila sudah ditangani (layar
 * hasil tampil); false bila tidak ada daftar yang bisa dipakai, dan pemanggil
 * kembali ke alur "Menunggu sinyal".
 */
async function decideOffline(item, source, retryAfterMs) {
  if (!offlineReady()) return false;
  const dev = device;
  const eventRef = offline.pack.event_ref;
  const manual = source === 'manual';
  // Cermin kunci kode pendek server (berlaku untuk setiap short_code, diketik
  // maupun QR berisi kode pendek): tebakan tetap dibatasi offline.
  const short = scanValue(item).field === 'short_code';
  if (short) {
    const wait = offlineGuard.retryAfter(Date.now());
    if (wait > 0) {
      if (manual) onManualLocked(wait);
      else showResult(offlineView({ kind: 'short_check' }), { at: item.scanned_at, offline: true });
      return true;
    }
  }
  const key = await offlineKey(scanValue(item), eventRef);
  const snap = currentPack(dev, eventRef);
  if (!key || !snap) return false;
  const v = offlineVerdict(snap.index, key, offlineStore.uses(dev.device_id), serverNow());
  if (v.kind === 'lolos') {
    const keys = offlineUseKeys(snap.index, key);
    offlineStore.addUses(dev.device_id, keys, { at: item.scanned_at, by: '' });
    enqueue({ ...item, offline: 'lolos', offline_keys: keys }, retryAfterMs);
  } else if (v.kind === 'unknown' && short) {
    offlineGuard.record(Date.now());
  }
  showResult(offlineView(v, { checkedAt: snap.checkedAt }), { at: item.scanned_at, manual, offline: true });
  return true;
}

// Jawaban server untuk satu kode dicatat sebagai pemakaian lokal, agar tiket
// yang sudah dipakai tidak lolos offline lagi sebelum daftar diperbarui.
// Pindaian lolos offline yang ditolak server (selain DUPLIKAT) tidak memakai
// pass, jadi tanda pemakaiannya dihapus.
async function recordServerUse(dev, item, res) {
  try {
    if (!dev || !offline || !res) return;
    const eventRef = offline.pack.event_ref;
    const use = serverUse(res, item.scanned_at);
    const lolos = item.offline === 'lolos' && Array.isArray(item.offline_keys);
    if (!use && !lolos) return;
    let keys = lolos ? item.offline_keys : null;
    if (!keys) {
      const key = await offlineKey(scanValue(item), eventRef);
      const snap = currentPack(dev, eventRef);
      if (!key || !snap) return;
      keys = offlineUseKeys(snap.index, key);
    }
    if (device !== dev) return;
    if (use) offlineStore.addUses(dev.device_id, keys, use);
    else offlineStore.removeUses(dev.device_id, keys);
  } catch {
    // Catatan lokal saja; server tetap sumber kebenaran.
  }
}

function renderOfflineStatus() {
  const s = offlineStatus({ device: Boolean(device), supported: offlineSupported(), offline, loading: packLoading, error: packError });
  setSt(st.offline, s.state, s.text);
}

function schedulePack(ms) {
  clearTimeout(packTimer);
  if (!device) return;
  packTimer = setTimeout(() => refreshPack(), Math.max(1000, ms));
}

// Unduh daftar offline. Tanpa force, paling sering tiap PACK_MIN_GAP_MS;
// gagal diulang dengan backoff sampai 5 menit; berhasil diperbarui tiap 3 menit.
async function refreshPack(force = false) {
  if (!device || packLoading) return;
  if (!offlineSupported()) {
    renderOfflineStatus();
    return;
  }
  const now = Date.now();
  if (!force && now < packNextAt) {
    schedulePack(packNextAt - now);
    return;
  }
  if (navigator.onLine === false) {
    schedulePack(PACK_MIN_GAP_MS);
    return;
  }
  clearTimeout(packTimer);
  const dev = device;
  const seq = ++packSeq;
  const known = offline ? offline.pack.version : '';
  packLoading = true;
  renderOfflineStatus();
  const r = await request('/scans/offline-pack', { method: 'GET', deviceKey: dev.device_key, ifNoneMatch: known, timeoutMs: PACK_TIMEOUT_MS });
  if (seq !== packSeq || device !== dev) return; // perangkat berganti selama unduhan
  packLoading = false;
  const at = Date.now();
  const outcome = classifyPackResponse(r, known !== '' && Boolean(offline));
  if (outcome === 'revoked') {
    // Perangkat dicabut atau berakhir: sama dengan jawaban 401 di antrean.
    onQueueRevoked(r.data);
    return;
  }
  let ok = false;
  if (outcome === 'unchanged') {
    offlineStore.touch(dev, at);
    offline = { ...offline, checkedAt: at };
    ok = true;
  } else if (outcome === 'pack') {
    // Paket rusak, format lain, atau milik perangkat lain ditolak utuh; paket lama tetap dipakai.
    const pack = parseOfflinePack(r.data, dev);
    if (pack) {
      offline = offlineStore.save(dev, pack, { checkedAt: at, offsetMs: clockOffset(pack.generated_at, at) });
      ok = true;
    }
  }
  let wait;
  if (ok) {
    packError = '';
    packFailures = 0;
    packNextAt = at + PACK_MIN_GAP_MS;
    wait = PACK_REFRESH_MS;
  } else {
    packFailures += 1;
    packError = outcome === 'too_large' ? 'too_large' : 'error';
    wait = packRetryDelay(outcome, packFailures, r.retryAfterMs);
    packNextAt = at + wait;
  }
  renderOfflineStatus();
  schedulePack(wait);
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
  if (meta.offline) parts.push('diperiksa offline');
  el.resultMeta.textContent = parts.join(', ');
  el.resultNext.textContent = after ? 'Kembali ke beranda' : 'Pindai berikutnya';
  el.resultNext.hidden = false;
  el.result.hidden = false;
  el.home.inert = true;
  el.scan.inert = true;
  el.manual.hidden = true;
  announce(`${view.title}. ${view.detail}`);
  vibrate(view.tone);
  beep(view.tone);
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
  if (revokedProblem || !device) {
    // Perangkat dicabut saat hasil tadi tampil: beri tahu sebelum memindai lagi.
    showRevokedScreen(revokedProblem);
    return;
  }
  // Input manual dari beranda, atau kamera tidak bisa dipakai: kembali ke form manual.
  if (manualFromHome || (lastSource === 'manual' && scanActive && el.scan.dataset.camera === 'blocked')) {
    openManual(manualFromHome);
    return;
  }
  resumeScanning();
}

el.resultNext.addEventListener('click', () => {
  unlockAudio();
  dismissResult();
});
// Hasil VALID dan lolos offline boleh ditutup lebih cepat dengan mengetuk di mana saja.
el.result.addEventListener('click', (e) => {
  const tone = el.result.dataset.tone;
  if (e.target === el.result && (tone === 'valid' || tone === 'offline')) dismissResult();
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

// Perangkat tidak aktif lagi: antrean yang tidak mungkin terkirim dipindah ke
// daftar gagal kirim (tetap terlihat di beranda), lalu kunci perangkat dihapus.
function retireDevice(problem) {
  if (queue) {
    const n = retireQueue(queue, failed, { status: 401, problem, deviceLabel: device ? device.label : '' });
    if (n > 0) toast(`${n} pemindaian tertunda gagal dikirim. Lihat daftarnya di beranda dan laporkan ke panitia.`, 6000);
  }
  deviceStore.clear();
  setDevice(null);
  clearTimeout(flushTimer);
  updateQueueUI();
  renderFailed();
}

function showRevokedScreen(problem) {
  revokedProblem = null;
  showResult(revokedView(problem), {}, () => {
    const wasPushed = history.state && history.state.view === 'scan';
    stopScanner();
    manualFromHome = false;
    renderHome({ focus: true });
    if (wasPushed) history.back();
  });
}

function onRevoked(problem) {
  retireDevice(problem);
  showRevokedScreen(problem);
}

// 401 dari kiriman antrean di latar belakang.
function onQueueRevoked(problem) {
  retireDevice(problem);
  if (flow.state === 'result' || flow.state === 'submitting') {
    // Jangan menimpa hasil pindaian yang sedang dibaca petugas.
    revokedProblem = problem;
  } else if (scanActive || flow.state === 'manual') {
    showRevokedScreen(problem);
  } else {
    renderHome({ notice: { tone: 'rejected', text: revokedView(problem).detail } });
  }
}

// ---------- Daftar gagal kirim ----------

function moveToFailed(items, info) {
  if (items.length === 0) return;
  failed.addAll(items.map((it) => failedEntry(it, { deviceLabel: device ? device.label : '', ...info })));
  renderFailed();
}

function renderFailed() {
  const entries = failed.sorted();
  el.failedCard.hidden = entries.length === 0;
  // textContent + append (bukan replaceChildren) agar tetap jalan di Safari 13.
  el.failedList.textContent = '';
  for (const e of entries) {
    const d = describeFailed(e);
    const li = document.createElement('li');
    li.className = 'scan-item';
    const title = document.createElement('p');
    title.className = 'scan-item-title';
    title.textContent = d.title;
    const detail = document.createElement('p');
    detail.className = 'scan-item-detail';
    detail.textContent = d.detail;
    li.append(title, detail);
    el.failedList.append(li);
  }
}

el.btnFailedClear.addEventListener('click', () => {
  let ok = false;
  try {
    ok = window.confirm('Hapus daftar pemindaian gagal kirim dari HP ini? Pastikan daftarnya sudah dilaporkan ke panitia.');
  } catch {
    ok = false;
  }
  if (!ok) return;
  failed.clear();
  renderFailed();
  el.main.focus({ preventScroll: true });
});

// ---------- Pemindaian tertunda (BL-52) ----------
// Semua entri antrean di HP ini, termasuk milik pemasangan lama, dengan kode
// pendek utuh agar panitia bisa check-in manual di panel bila pemindaian
// tidak pernah terkirim.

function renderPending() {
  const items = pendingList(scanStore, device);
  el.pendingCard.hidden = items.length === 0;
  el.pendingList.textContent = '';
  let own = 0;
  let hasQR = false;
  for (const it of items) {
    if (it.status === 'own') own += 1;
    if (!it.entry.short_code) hasQR = true;
    const d = describePending(it);
    const li = document.createElement('li');
    li.className = 'scan-item';
    const title = document.createElement('p');
    title.className = 'scan-item-title';
    title.textContent = d.title;
    const detail = document.createElement('p');
    detail.className = 'scan-item-detail';
    detail.textContent = d.detail;
    li.append(title, detail);
    el.pendingList.append(li);
  }
  el.pendingQrHint.hidden = !hasQR;
  el.btnPendingSend.hidden = !device || own === 0;
  el.btnPendingClear.hidden = items.length - own === 0;
}

el.btnPendingSend.addEventListener('click', () => {
  if (!queue) return;
  if (navigator.onLine === false) {
    toast('HP sedang tidak tersambung ke internet. Pemindaian dikirim otomatis saat sinyal kembali.', 4000);
    return;
  }
  queue.makeAllDue();
  flushQueue();
});

el.btnPendingClear.addEventListener('click', () => {
  const n = scanStore.all().filter((e) => !device || e.device_id !== device.device_id).length;
  if (n === 0) return;
  let ok = false;
  try {
    ok = window.confirm(
      `Hapus ${n} pemindaian dari pemasangan lama? Pemindaian ini belum diterima server dan tidak bisa dikembalikan. Pastikan kodenya sudah dilaporkan ke panitia.`,
    );
  } catch {
    ok = false;
  }
  if (!ok) return;
  removeOrphans(scanStore, device);
  updateQueueUI();
  el.main.focus({ preventScroll: true });
});

// Lepas perangkat dari HP ini (mis. HP pinjaman). Hanya menghapus kunci di
// peramban; antrean tetap disimpan dan dikirim ulang bila HP ini dipasang
// lagi untuk event yang sama. Pencabutan di server tetap lewat panel panitia.
el.btnUnpair.addEventListener('click', () => {
  if (!device) return;
  const n = queue ? queue.size() : 0;
  const label = device.label || 'ini';
  const msg =
    n > 0
      ? `Lepas perangkat ${label} dari HP ini? ${n} pemindaian yang belum terkirim tetap disimpan dan dikirim setelah HP ini dipasang lagi untuk event yang sama.`
      : `Lepas perangkat ${label} dari HP ini? Anda perlu kode pemasangan baru dari panitia untuk memindai lagi.`;
  let ok = false;
  try {
    ok = window.confirm(msg);
  } catch {
    ok = false;
  }
  if (!ok) return;
  deviceStore.clear();
  setDevice(null);
  clearTimeout(flushTimer);
  renderHome({
    notice: { tone: 'neutral', text: 'Perangkat dilepas dari HP ini. Bila HP ini tidak bertugas lagi, minta panitia mencabut perangkatnya di panel.' },
    focus: true,
  });
});

// ---------- Input manual ----------


function refreshManualLock() {
  clearTimeout(lockTimer);
  const left = manualLockedUntil - Date.now();
  if (left > 0) {
    el.btnManualSubmit.disabled = true;
    setFieldError(el.manualCode, el.manualError, manualLockFieldText(left));
    lockTimer = setTimeout(refreshManualLock, 1000);
  } else {
    el.btnManualSubmit.disabled = false;
    if (el.manualCode.getAttribute('aria-invalid') === 'true' && el.manualError.textContent.startsWith('Terlalu banyak')) {
      clearFieldError(el.manualCode, el.manualError);
    }
  }
}

// 429 MANUAL_ENTRY_LOCKED: hanya kode tidak dikenal/format salah yang dihitung
// server (BL-69). Kode yang baru diketik belum diperiksa, jadi tampil netral.
function onManualLocked(retryAfterMs) {
  manualLockedUntil = Date.now() + (retryAfterMs || 60000);
  showResult(manualLockedView(retryAfterMs), { manual: true });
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
  unlockAudio();
  lastSource = 'manual';
  recent.mark(`short_code:${n.value}`);
  const queued = queue && queue.findByValue('short_code', n.value);
  if (queued) {
    showQueued(queued, true);
    return;
  }
  el.manual.hidden = true;
  submitScan({ short_code: n.value }, 'manual');
});

el.btnManualBack.addEventListener('click', closeManual);
el.btnManual.addEventListener('click', () => {
  unlockAudio();
  lastSource = 'manual';
  openManual(false);
});
el.btnHomeManual.addEventListener('click', () => {
  unlockAudio();
  lastSource = 'manual';
  openManual(true);
});

// ---------- Antrean offline ----------

let flushing = false;
let flushTimer = 0;

// Antrean berisi pindaian tanpa sinyal maupun yang tertahan gangguan server,
// jadi labelnya "menunggu dikirim". Status beranda juga menghitung entri
// pemasangan lama; daftar lengkapnya di kartu "Pemindaian tertunda".
function updateQueueUI() {
  const entries = scanStore.all();
  const own = device ? entries.filter((e) => e.device_id === device.device_id).length : 0;
  const orphans = entries.length - own;
  el.scanQueue.hidden = own === 0;
  el.scanQueueText.textContent = `${own} pemindaian menunggu dikirim`;
  setSt(st.queue, own + orphans > 0 ? 'warn' : 'ok', queueStatusText(own, orphans));
  if (!el.home.hidden) renderPending();
}

function scheduleFlush() {
  clearTimeout(flushTimer);
  if (!queue || !device) return;
  const at = queue.nextDueAt();
  if (at == null) return;
  flushTimer = setTimeout(flushQueue, Math.max(250, at - Date.now()));
}

// Kirim ulang antrean (FIFO, id sama). Keputusan per respons ada di
// settleQueued: entri tidak pernah dibuang; jawaban final absensi dipindah
// ke daftar gagal kirim, gangguan lain dijadwalkan ulang dengan backoff.
async function flushQueue() {
  if (flushing || !queue || !device) return;
  flushing = true;
  clearTimeout(flushTimer);
  const dev = device;
  const q = queue;
  const sum = { sent: 0, rejected: 0, failed: 0, conflicts: 0 };
  try {
    for (;;) {
      if (navigator.onLine === false || device !== dev || queue !== q) break;
      const item = q.nextDue(Date.now());
      if (!item) break;
      const r = await request('/scans', { body: scanRequestBody(item), deviceKey: dev.device_key });
      // Perangkat bisa dicabut atau dipasang ulang selama request berjalan.
      if (device !== dev || queue !== q) break;
      const kind = settleQueued(q, failed, item, r, { deviceLabel: dev.label });
      if (kind === 'result' || kind === 'failed') breakerUntil = 0; // absensi menjawab: kembali daring
      if (kind === 'revoked') {
        onQueueRevoked(r.data);
        break;
      }
      if (kind === 'retry') break;
      if (kind === 'result') {
        sum.sent += 1;
        if (offlineConflict(item, r)) {
          // Sudah lolos offline, tetapi server menolak (mis. duplikat lintas perangkat).
          conflicts.addAll([conflictEntry(item, r.data, { deviceLabel: dev.label })]);
          sum.conflicts += 1;
        } else if (r.data.result !== 'VALID' && r.data.result !== 'ALREADY_RECORDED') {
          sum.rejected += 1;
        }
        recordServerUse(dev, item, r.data);
        if (adoptedMismatch(item, r)) {
          moveToFailed([item], {
            reason: 'Tiket untuk event lain. Pemindaian ini dari pemasangan lama; laporkan ke panitia event asalnya.',
            deviceLabel: item.origin_label || '',
          });
          sum.failed += 1;
        }
      } else {
        sum.failed += 1;
        renderFailed();
      }
      updateQueueUI();
      await sleep(350); // batas server 3 r/s per perangkat
    }
  } finally {
    flushing = false;
    updateQueueUI();
    scheduleFlush();
  }
  if (sum.conflicts > 0) renderConflicts();
  // Satu toast, yang paling perlu ditindaklanjuti lebih dulu.
  if (sum.conflicts > 0) {
    toast(
      `${sum.conflicts} pemindaian yang lolos offline ditolak server, misalnya duplikat lintas perangkat. Lihat daftarnya di beranda, lalu laporkan ke panitia.`,
      7000,
    );
  } else if (sum.failed > 0) {
    toast(`${sum.failed} pemindaian tertunda ditolak server dan tidak dikirim ulang. Lihat daftar gagal kirim di beranda, lalu laporkan ke panitia.`, 6000);
  } else if (sum.sent > 0) {
    toast(
      sum.rejected > 0
        ? `${sum.sent} pemindaian tertunda terkirim, ${sum.rejected} ditolak. Periksa di panel panitia.`
        : `${sum.sent} pemindaian tertunda terkirim.`,
      5000,
    );
  }
  // Pemakaian di perangkat lain ikut terbawa ke daftar offline berikutnya.
  if (sum.sent > 0) refreshPack();
}

// ---------- Hasil sinkron offline (BL-61) ----------

function renderConflicts() {
  const entries = conflicts.sorted();
  el.conflictCard.hidden = entries.length === 0;
  el.conflictList.textContent = '';
  for (const e of entries) {
    const d = describeConflict(e);
    const li = document.createElement('li');
    li.className = 'scan-item';
    const title = document.createElement('p');
    title.className = 'scan-item-title';
    title.textContent = d.title;
    const detail = document.createElement('p');
    detail.className = 'scan-item-detail';
    detail.textContent = d.detail;
    li.append(title, detail);
    el.conflictList.append(li);
  }
}

el.btnConflictClear.addEventListener('click', () => {
  let ok = false;
  try {
    ok = window.confirm('Hapus daftar hasil sinkron offline dari HP ini? Pastikan daftarnya sudah dilaporkan ke panitia.');
  } catch {
    ok = false;
  }
  if (!ok) return;
  conflicts.clear();
  renderConflicts();
  el.main.focus({ preventScroll: true });
});

// ---------- Event global ----------

el.btnStart.addEventListener('click', () => {
  unlockAudio(); // ketukan ini membuka AudioContext (wajib di iOS)
  startScanner();
});

el.btnSound.addEventListener('click', () => setSound(!soundOn));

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
  // iOS menangguhkan AudioContext saat tab di latar; coba lanjutkan (ketukan berikutnya juga membuka).
  resumeAudio();
  if (scanActive) {
    requestWakeLock();
    if (cameraState !== 'starting' && !cameraTrackAlive() && cameraState !== 'error') bootCamera();
  }
  if (device) {
    flushQueue();
    refreshPack();
  }
  checkServiceWorkerUpdate();
});

window.addEventListener('online', () => {
  // Pindaian berikutnya mencoba server lagi; gagal = kembali ke daftar offline.
  breakerUntil = 0;
  if (queue) {
    queue.makeAllDue();
    flushQueue();
  }
  refreshPack();
  checkServiceWorkerUpdate();
});

// Tab lain di peramban yang sama berbagi localStorage (BL-52): ikuti
// perubahan perangkat dan antrean agar dua tab tidak memakai kunci berbeda.
window.addEventListener('storage', (e) => {
  if (!local || (e.storageArea && e.storageArea !== local)) return;
  if (e.key === null || e.key === DEVICE_STORE) onDeviceChangedElsewhere();
  else if (e.key.startsWith(SCAN_PREFIX)) updateQueueUI();
  else if (e.key === FAILED_STORE) renderFailed();
  else if (e.key === CONFLICT_STORE) renderConflicts();
  else if (device && e.key === OFFLINE_PACK_PREFIX + device.device_id) {
    // Tab lain mengunduh daftar offline yang lebih baru.
    offline = offlineStore.load(device);
    renderOfflineStatus();
  }
});

function onDeviceChangedElsewhere() {
  const { device: d } = deviceStore.load();
  if (sameDevice(d, device)) {
    updateQueueUI();
    return;
  }
  const wasPushed = history.state && history.state.view === 'scan';
  stopScanner();
  manualFromHome = false;
  revokedProblem = null;
  clearTimeout(flushTimer);
  setDevice(d);
  const adopted = adoptQueued();
  let text = d
    ? `Perangkat di HP ini diganti dari tab lain menjadi ${d.label || 'perangkat baru'}.`
    : 'Perangkat dilepas atau dicabut dari tab lain.';
  if (adopted > 0) text += ` ${adoptedText(adopted)}`;
  renderHome({ notice: { tone: 'neutral', text } });
  if (wasPushed) history.back();
  if (d) {
    flushQueue();
    refreshPack(true);
  }
}

// Kunci dan antrean kini bertahan saat tab ditutup, tetapi antrean hanya
// dikirim selama halaman pemindai terbuka (tanpa sinkronisasi latar).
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

// ---------- Service worker (BL-53) ----------
// sw.js menyimpan halaman dan aset berversi agar pemindai tetap bisa dimuat
// ulang tanpa sinyal. register() adalah sink TrustedScriptURL di bawah CSP
// require-trusted-types-for 'script', jadi URL-nya lewat kebijakan Trusted
// Types khusus yang hanya meloloskan SW_URL.

const SW_UPDATE_EVERY_MS = 15 * 60 * 1000;
let swRegistration = null;
let swCheckedAt = 0;

function serviceWorkerURL() {
  const tt = window.trustedTypes;
  if (!tt || typeof tt.createPolicy !== 'function') return SW_URL;
  const policy = tt.createPolicy('absensi-sw', {
    createScriptURL: (u) => {
      if (u !== SW_URL) throw new TypeError('URL service worker tidak diizinkan.');
      return u;
    },
  });
  return policy.createScriptURL(SW_URL);
}

function registerServiceWorker() {
  try {
    if (!('serviceWorker' in navigator) || !window.isSecureContext) return;
    navigator.serviceWorker
      .register(serviceWorkerURL(), { scope: BASE, updateViaCache: 'none' })
      .then((reg) => {
        swRegistration = reg;
        swCheckedAt = Date.now();
      })
      .catch(() => {});
  } catch {
    // Tanpa service worker pemindai tetap jalan; hanya muat ulang tanpa sinyal yang gagal.
  }
}

// Halaman pemindai bisa terbuka berjam-jam tanpa navigasi: periksa versi
// worker sesekali agar perbaikan ikut tersimpan untuk muat ulang tanpa sinyal.
function checkServiceWorkerUpdate() {
  if (!swRegistration || Date.now() - swCheckedAt < SW_UPDATE_EVERY_MS) return;
  swCheckedAt = Date.now();
  try {
    const p = swRegistration.update();
    if (p && typeof p.catch === 'function') p.catch(() => {});
  } catch {
    // abaikan
  }
}

// ---------- Mulai ----------

function boot() {
  const loaded = deviceStore.load();
  setDevice(loaded.device);
  migrateLegacyQueues(local, scanStore, device);
  if (isEnrollPath()) {
    enrollToken = parseEnrollToken();
  } else if (location.hash) {
    history.replaceState(null, '', location.pathname + location.search);
  }
  const adopted = adoptQueued();
  let notice = null;
  if (loaded.expired) {
    notice = {
      tone: 'rejected',
      text: `Masa tugas perangkat ${loaded.expired.label || 'ini'} sudah berakhir. Minta panitia memasang ulang bila masih bertugas.`,
    };
  }
  renderHome({ notice });
  if (adopted > 0) toast(adoptedText(adopted), 5000);
  if (loaded.migrated) requestPersistentStorage();
  if (device && queue && queue.size() > 0) flushQueue();
  if (device) refreshPack(true);
  if (document.readyState === 'complete') registerServiceWorker();
  else window.addEventListener('load', registerServiceWorker, { once: true });
}

boot();
