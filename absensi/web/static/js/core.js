// Logika murni UI pemindai petugas gerbang (tanpa DOM), agar bisa diuji
// dengan `node --test absensi/web/tests/*.test.mjs`. Teks yang tampil ke
// petugas berasal dari docs/design/MICROCOPY.md §18; teks baru paket
// siap-produksi (gagal kirim, belum terverifikasi, kunci manual, suara,
// pemindaian tertunda, peramban dalam aplikasi) dicatat di
// docs/decisions/prod-E2.md untuk disinkronkan ke MICROCOPY.

// Alfabet Crockford base32: 0-9 dan A-Z tanpa I, L, O, U.
export const CROCKFORD_RE = /^[0-9A-HJKMNP-TV-Z]+$/;
export const SHORT_CODE_LEN = 8;
// Isi QR penuh (pass_code): core membangkitkan 32 karakter Crockford, tetapi
// absensi menerima 16 sampai 128 karakter ASCII cetak tanpa spasi dan meng-hash
// string mentahnya (codes.ValidPassCode). Klien mengikuti aturan yang sama.
export const FULL_CODE_MIN = 16;
export const FULL_CODE_MAX = 128;
const PRINTABLE_RE = /^[\x21-\x7E]+$/;

export const SCAN_TIMEOUT_MS = 5500;
export const REPEAT_WINDOW_MS = 10000;
export const VALID_DISMISS_MS = 1500;

// Spasi, strip ASCII, dan tanda hubung Unicode (U+2010 s.d. U+2015, U+2212).
const SEPARATORS_RE = /[\s\-\u2010-\u2015\u2212]+/g;

/**
 * Normalisasi Crockford (PLAN §4d): huruf besar, buang spasi/strip,
 * O -> 0, I/L -> 1, tolak U dan karakter lain.
 * @param {unknown} raw
 * @returns {{ok: true, value: string} | {ok: false, reason: 'empty'|'u'|'char'}}
 */
export function normalizeCode(raw) {
  if (typeof raw !== 'string') return { ok: false, reason: 'empty' };
  let s = raw.toUpperCase().replace(SEPARATORS_RE, '');
  if (s === '') return { ok: false, reason: 'empty' };
  s = s.replace(/O/g, '0').replace(/[IL]/g, '1');
  if (s.includes('U')) return { ok: false, reason: 'u' };
  if (!CROCKFORD_RE.test(s)) return { ok: false, reason: 'char' };
  return { ok: true, value: s };
}

/**
 * Normalisasi kode pendek 8 karakter (input manual dan kode pemasangan).
 * @returns {{ok: true, value: string} | {ok: false, reason: 'empty'|'u'|'char'|'length'}}
 */
export function normalizeShortCode(raw) {
  const n = normalizeCode(raw);
  if (!n.ok) return n;
  if (n.value.length !== SHORT_CODE_LEN) return { ok: false, reason: 'length' };
  return n;
}

/** Pesan validasi input kode pendek, sapaan Anda. */
export function shortCodeError(reason) {
  switch (reason) {
    case 'empty':
      return 'Ketik 8 karakter kode tiket.';
    case 'u':
      return 'Kode tiket tidak memakai huruf U. Periksa lagi kodenya.';
    case 'char':
      return 'Kode hanya berisi huruf dan angka. Periksa lagi kodenya.';
    case 'length':
      return 'Kode tiket harus 8 karakter.';
    default:
      return 'Kode tidak valid. Periksa lagi kodenya.';
  }
}

/**
 * Format tampilan saat mengetik: huruf besar, O/I/L langsung dinormalisasi,
 * maksimal 8 karakter, strip disisipkan setelah 4 karakter (K7Q2-9MXA).
 * Karakter di luar alfabet (mis. U) dibiarkan agar galatnya bisa dijelaskan.
 */
export function formatShortCodeInput(raw) {
  const s = String(raw || '')
    .toUpperCase()
    .replace(/[^0-9A-Z]/g, '')
    .replace(/O/g, '0')
    .replace(/[IL]/g, '1')
    .slice(0, SHORT_CODE_LEN);
  return s.length > 4 ? s.slice(0, 4) + '-' + s.slice(4) : s;
}

/**
 * Klasifikasi isi QR hasil kamera. Kode pendek 8 karakter dinormalisasi
 * Crockford dan dikirim sebagai short_code. Kode penuh dikirim apa adanya
 * (setelah trim) sebagai code karena server meng-hash string mentah. Selain
 * itu INVALID_FORMAT lokal tanpa request (aturan sama dengan server).
 * @returns {{field: 'code'|'short_code', value: string} | {field: null}}
 */
export function classifyScanned(raw) {
  if (typeof raw !== 'string') return { field: null };
  const t = raw.trim();
  const short = normalizeShortCode(t);
  if (short.ok) return { field: 'short_code', value: short.value };
  if (t.length >= FULL_CODE_MIN && t.length <= FULL_CODE_MAX && PRINTABLE_RE.test(t)) {
    return { field: 'code', value: t };
  }
  return { field: null };
}

/** UUID v4 untuk client_scan_id; cadangan getRandomValues di konteks tidak aman. */
export function uuidv4(cryptoObj = globalThis.crypto) {
  if (cryptoObj && typeof cryptoObj.randomUUID === 'function') {
    try {
      return cryptoObj.randomUUID();
    } catch {
      // randomUUID hanya di konteks aman; lanjut ke cadangan.
    }
  }
  const b = new Uint8Array(16);
  if (cryptoObj && typeof cryptoObj.getRandomValues === 'function') {
    cryptoObj.getRandomValues(b);
  } else {
    for (let i = 0; i < 16; i++) b[i] = Math.floor(Math.random() * 256);
  }
  b[6] = (b[6] & 0x0f) | 0x40;
  b[8] = (b[8] & 0x3f) | 0x80;
  const h = Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

/** Status yang boleh diulang dengan client_scan_id yang sama (UX-05). */
export function isRetryableStatus(status) {
  return status === 0 || status === 408 || status === 425 || status === 429 || status >= 500;
}

// ---------- Jawaban absensi vs gangguan infrastruktur (BL-32) ----------

const PROBLEM_JSON_RE = /^application\/problem\+json\s*(;|$)/i;

/**
 * Galat terstruktur dari absensi: Content-Type application/problem+json dengan
 * field code. Halaman HTML tantangan CDN, galat JSON gateway ({"error": ...}),
 * timeout, dan galat jaringan bukan jawaban absensi.
 * @param {{contentType?: string, data?: unknown}} r hasil request()
 */
export function isAbsensiProblem(r) {
  return Boolean(
    r &&
      PROBLEM_JSON_RE.test(String(r.contentType || '').trim()) &&
      r.data &&
      typeof r.data === 'object' &&
      typeof r.data.code === 'string' &&
      r.data.code !== '',
  );
}

/** ScanResult sah dari absensi: respons 2xx JSON dengan field result. */
export function isScanResult(r) {
  return Boolean(
    r && r.ok && r.data && typeof r.data === 'object' && typeof r.data.result === 'string' && r.data.result !== '',
  );
}

/**
 * Keputusan atas respons POST /scans. Hanya jawaban absensi yang final;
 * respons lain (timeout, galat jaringan, HTML 403/502 dari CDN atau proxy,
 * galat JSON gateway, 5xx) diulang dengan client_scan_id yang sama. Itu aman
 * karena server men-dedupe (device_id, client_scan_id).
 *   result  : ScanResult, tampilkan hasilnya.
 *   revoked : 401 dari absensi (perangkat dicabut, berakhir, atau tidak dikenal).
 *   locked  : 429 MANUAL_ENTRY_LOCKED (input kode pendek dikunci sementara).
 *   invalid : 400/422 dari absensi (permintaan tidak bisa diproses).
 *   failed  : 4xx lain dari absensi (final, tidak akan pernah diterima).
 *   retry   : selain itu.
 * @returns {'result'|'revoked'|'locked'|'invalid'|'failed'|'retry'}
 */
export function classifyScanResponse(r) {
  if (isScanResult(r)) return 'result';
  if (!isAbsensiProblem(r)) return 'retry';
  const s = r.status;
  if (s === 401) return 'revoked';
  if (s === 429) return r.data.code === 'MANUAL_ENTRY_LOCKED' ? 'locked' : 'retry';
  if (s < 400 || isRetryableStatus(s)) return 'retry';
  if (s === 400 || s === 422) return 'invalid';
  return 'failed';
}

/**
 * Backoff eksponensial dengan jitter (equal jitter): 2 dtk, 4, 8, ... maks 60 dtk.
 * @param {number} attempt percobaan ke-n (mulai 1)
 */
export function backoffDelay(attempt, rand = Math.random) {
  const base = 2000;
  const cap = 60000;
  const n = Math.max(0, Math.floor(attempt) - 1);
  const exp = Math.min(cap, base * 2 ** Math.min(n, 16));
  return Math.round(exp / 2 + rand() * (exp / 2));
}

/**
 * Header Retry-After (detik atau tanggal HTTP) ke milidetik, dibatasi 0..10 menit.
 * @returns {number|null}
 */
export function parseRetryAfter(value, nowMs = Date.now()) {
  if (value == null || value === '') return null;
  const v = String(value).trim();
  let ms;
  if (/^\d+$/.test(v)) {
    ms = Number(v) * 1000;
  } else {
    const t = Date.parse(v);
    if (Number.isNaN(t)) return null;
    ms = t - nowMs;
  }
  return Math.min(600000, Math.max(0, ms));
}

const jamFmt = new Intl.DateTimeFormat('id-ID', {
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
  timeZone: 'Asia/Jakarta',
});
const tanggalJamFmt = new Intl.DateTimeFormat('id-ID', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
  timeZone: 'Asia/Jakarta',
});

function toDate(v) {
  if (v == null || v === '') return null;
  const d = v instanceof Date ? v : new Date(v);
  return Number.isNaN(d.getTime()) ? null : d;
}

/** "09.12" (WIB). Mengembalikan '' bila waktu tidak valid. */
export function formatJam(v) {
  const d = toDate(v);
  return d ? jamFmt.format(d).replace(':', '.') : '';
}

/** "17 Okt 2026 09.12 WIB". */
export function formatTanggalJam(v) {
  const d = toDate(v);
  if (!d) return '';
  const parts = tanggalJamFmt.formatToParts(d);
  const get = (type) => (parts.find((p) => p.type === type) || {}).value || '';
  return `${get('day')} ${get('month').replace('.', '')} ${get('year')} ${get('hour')}.${get('minute')} WIB`;
}

// Teks hasil scan (MICROCOPY §18). tone = kelas warna palet scanner.
const RESULTS = {
  VALID: { tone: 'valid', title: 'Valid', detail: 'Tiket diterima. Silakan masuk.' },
  ALREADY_RECORDED: {
    tone: 'neutral',
    title: 'Sudah tercatat',
    detail: 'Pemindaian ini sudah diterima perangkat ini barusan. Tidak perlu memindai ulang.',
  },
  DUPLIKAT: { tone: 'used', title: 'Sudah dipakai', detail: 'Tiket ini sudah dipakai sebelumnya.' },
  SALAH_EVENT: { tone: 'rejected', title: 'Ditolak', detail: 'Tiket ini untuk event lain.' },
  DICABUT: { tone: 'rejected', title: 'Ditolak', detail: 'Tiket ini sudah dicabut. Arahkan ke meja panitia.' },
  BELUM_DIBUKA: { tone: 'rejected', title: 'Belum berlaku', detail: 'Tiket belum berlaku saat ini.' },
  KEDALUWARSA: { tone: 'rejected', title: 'Kedaluwarsa', detail: 'Masa berlaku tiket sudah berakhir.' },
  TIDAK_DIKENAL: { tone: 'rejected', title: 'Tidak dikenal', detail: 'Kode tidak terdaftar. Arahkan ke meja panitia.' },
  INVALID_FORMAT: {
    tone: 'rejected',
    title: 'Format salah',
    detail: 'Ini bukan kode tiket. Pindai ulang atau ketik kode tiket.',
  },
};

export const PENDING_VIEW = Object.freeze({
  tone: 'pending',
  title: 'Menunggu sinyal',
  detail: 'Belum terverifikasi. Pemindaian disimpan dan dikirim otomatis saat sinyal kembali.',
  autoDismissMs: 0,
});

// Respons HTTP yang bukan jawaban absensi (CDN, proxy, server sibuk): sinyal
// ada, tetapi tiket belum diperiksa. Warna sama dengan menunggu sinyal.
export const SERVER_PENDING_VIEW = Object.freeze({
  tone: 'pending',
  title: 'Belum terverifikasi',
  detail: 'Server belum bisa memeriksa tiket ini. Pemindaian disimpan dan dikirim ulang otomatis.',
  autoDismissMs: 0,
});

/** Tampilan tunda: tanpa respons HTTP berarti sinyal, selain itu server. */
export function pendingView(r) {
  return !r || !r.status ? PENDING_VIEW : SERVER_PENDING_VIEW;
}

function lockSeconds(retryAfterMs) {
  const ms = Number(retryAfterMs) > 0 ? Number(retryAfterMs) : 60000;
  return Math.max(1, Math.ceil(ms / 1000));
}

/**
 * Layar 429 MANUAL_ENTRY_LOCKED. Netral, bukan "Ditolak": kode yang baru
 * diketik belum diperiksa sama sekali.
 */
export function manualLockedView(retryAfterMs) {
  return {
    tone: 'neutral',
    title: 'Input manual dikunci',
    detail: `Terlalu banyak kode tidak dikenal dari perangkat ini. Kode ini belum diperiksa. Tunggu ${lockSeconds(retryAfterMs)} detik, lalu ketik ulang.`,
    autoDismissMs: 0,
  };
}

/** Pesan di bawah kolom input manual selama kunci berlaku. */
export function manualLockFieldText(leftMs) {
  return `Terlalu banyak kode tidak dikenal. Tunggu ${lockSeconds(leftMs)} detik sebelum mengetik lagi.`;
}

/**
 * Ubah ScanResult dari server menjadi tampilan. Detail memakai templat
 * MICROCOPY bila datanya ada, lalu `message` server, lalu teks umum.
 * Hanya VALID yang menutup sendiri (1,5 dtk); sisanya harus diketuk.
 */
export function describeResult(res) {
  const code = res && typeof res.result === 'string' ? res.result : '';
  const base = RESULTS[code];
  const serverMsg = res && typeof res.message === 'string' ? res.message.trim() : '';
  if (!base) {
    return {
      tone: 'rejected',
      title: 'Ditolak',
      detail: serverMsg || 'Hasil tidak dikenali. Arahkan ke meja panitia.',
      autoDismissMs: 0,
    };
  }
  let detail = base.detail;
  if (code === 'DUPLIKAT') {
    const jam = formatJam(res.first_used_at);
    const label = typeof res.first_used_device_label === 'string' ? res.first_used_device_label.trim() : '';
    if (jam && label) detail = `Sudah dipakai pukul ${jam} WIB di ${label}.`;
    else if (serverMsg) detail = serverMsg;
    else if (jam) detail = `Sudah dipakai pukul ${jam} WIB.`;
  } else if (code === 'BELUM_DIBUKA' || code === 'KEDALUWARSA') {
    // ScanResult tidak memuat jendela pass; jam ada di message server.
    if (serverMsg) detail = serverMsg;
  }
  return {
    tone: base.tone,
    title: base.title,
    detail,
    autoDismissMs: code === 'VALID' ? VALID_DISMISS_MS : 0,
  };
}

/** Tampilan untuk INVALID_FORMAT yang diputuskan lokal (isi QR bukan kode tiket). */
export function localInvalidFormat() {
  return describeResult({ result: 'INVALID_FORMAT' });
}

/** Penjaga kode berulang: kode sama dalam <= windowMs tidak dikirim ulang. */
export class RecentCodes {
  constructor(windowMs = REPEAT_WINDOW_MS) {
    this.windowMs = windowMs;
    this.seen = new Map();
  }

  isRecent(key, now = Date.now()) {
    const t = this.seen.get(key);
    return t !== undefined && now - t <= this.windowMs;
  }

  mark(key, now = Date.now()) {
    this.seen.set(key, now);
    if (this.seen.size > 64) {
      for (const [k, t] of this.seen) {
        if (now - t > this.windowMs) this.seen.delete(k);
      }
    }
  }
}

// Transisi sah mesin status pemindai.
//   idle -> starting -> scanning <-> submitting -> result -> scanning
//   scanning <-> manual ; manual -> submitting ; * -> idle ; starting -> blocked
const TRANSITIONS = {
  idle: ['starting', 'manual', 'blocked'],
  starting: ['scanning', 'blocked', 'manual', 'result', 'idle'],
  scanning: ['submitting', 'result', 'manual', 'starting', 'blocked', 'idle'],
  submitting: ['result', 'manual', 'idle'],
  result: ['scanning', 'manual', 'starting', 'blocked', 'idle'],
  manual: ['submitting', 'result', 'scanning', 'starting', 'blocked', 'idle'],
  blocked: ['starting', 'scanning', 'manual', 'result', 'idle'],
};

export class ScanFlow {
  constructor() {
    this.state = 'idle';
    this.listeners = [];
  }

  can(next) {
    return next === this.state || (TRANSITIONS[this.state] || []).includes(next);
  }

  to(next) {
    if (!this.can(next)) return false;
    const prev = this.state;
    this.state = next;
    if (prev !== next) for (const fn of this.listeners) fn(next, prev);
    return true;
  }

  /** Deteksi kamera hanya diproses di status scanning (dijeda saat submit). */
  acceptsDetection() {
    return this.state === 'scanning';
  }

  onChange(fn) {
    this.listeners.push(fn);
  }
}

/**
 * Daftar entri {id, ...} di Storage (localStorage) dengan cadangan memori bila
 * penyimpanan diblokir atau penuh.
 */
export class StoredList {
  constructor(storage, key) {
    this.storage = storage;
    this.key = key;
    this.memory = [];
  }

  list() {
    try {
      const raw = this.storage ? this.storage.getItem(this.key) : null;
      if (raw == null) return this.memory.slice();
      const arr = JSON.parse(raw);
      return Array.isArray(arr) ? arr.filter((x) => x && typeof x.id === 'string') : [];
    } catch {
      return this.memory.slice();
    }
  }

  save(items) {
    this.memory = items.slice();
    try {
      if (!this.storage) return;
      if (items.length === 0) this.storage.removeItem(this.key);
      else this.storage.setItem(this.key, JSON.stringify(items));
    } catch {
      // Penyimpanan penuh atau diblokir (mode privat): tetap di memori.
    }
  }

  size() {
    return this.list().length;
  }

  add(item) {
    this.addAll([item]);
  }

  /** Tambah beberapa entri sekaligus (satu kali tulis); id sama diganti. */
  addAll(newItems) {
    const ids = new Set(newItems.map((x) => x.id));
    this.save(this.list().filter((x) => !ids.has(x.id)).concat(newItems));
  }

  remove(id) {
    this.save(this.list().filter((x) => x.id !== id));
  }

  clear() {
    this.save([]);
  }
}

// ---------- Penyimpanan perangkat dan antrean (BL-52) ----------

/** Rekaman perangkat aktif (localStorage; versi lama menyimpannya di sessionStorage). */
export const DEVICE_STORE = 'ebh_absensi_device_v1';
/** Antrean: satu kunci per pemindaian, ebh_absensi_scan_v2:<client_scan_id>. */
export const SCAN_PREFIX = 'ebh_absensi_scan_v2:';
/** Antrean format lama: satu array per perangkat, ebh_absensi_queue_v1:<device_id>. */
export const LEGACY_QUEUE_PREFIX = 'ebh_absensi_queue_v1:';
/** Kunci perangkat masih diterima server 6 jam setelah valid_until (DeviceGrace). */
export const DEVICE_GRACE_MS = 6 * 60 * 60 * 1000;
/**
 * Entri format lama tidak mencatat event. Entri itu hanya diadopsi bila
 * dipindai paling lama 6 jam lalu (sama dengan batas scanned_at di server),
 * karena hampir pasti berasal dari event yang sama.
 */
export const ORPHAN_MAX_AGE_MS = 6 * 60 * 60 * 1000;

function readItem(storage, key) {
  try {
    return storage ? storage.getItem(key) : null;
  } catch {
    return null;
  }
}

function writeItem(storage, key, value) {
  try {
    if (!storage) return false;
    storage.setItem(key, value);
    return true;
  } catch {
    return false; // penuh atau diblokir
  }
}

function removeItem(storage, key) {
  try {
    if (storage) storage.removeItem(key);
  } catch {
    // abaikan
  }
}

/** Semua kunci berawalan prefix (dikumpulkan dulu, baru dibaca). */
function storageKeys(storage, prefix) {
  const keys = [];
  if (!storage) return keys;
  try {
    for (let i = 0; i < storage.length; i++) {
      const k = storage.key(i);
      if (typeof k === 'string' && k.startsWith(prefix)) keys.push(k);
    }
  } catch {
    // Penyimpanan diblokir: hanya cadangan memori.
  }
  return keys;
}

const str = (v) => (typeof v === 'string' ? v : '');

/**
 * Rekaman perangkat yang sah, atau null. device_id, device_key, dan
 * valid_until (untuk kedaluwarsa) wajib ada; rekaman rusak dianggap belum
 * terpasang.
 * @param {unknown} raw string JSON atau objek
 */
export function parseDevice(raw) {
  let d = raw;
  if (typeof raw === 'string') {
    try {
      d = JSON.parse(raw);
    } catch {
      return null;
    }
  }
  if (!d || typeof d !== 'object') return null;
  if (!str(d.device_id) || !str(d.device_key) || Number.isNaN(Date.parse(str(d.valid_until)))) return null;
  return {
    device_id: d.device_id,
    device_key: d.device_key,
    event_ref: str(d.event_ref),
    label: str(d.label),
    valid_from: str(d.valid_from),
    valid_until: d.valid_until,
  };
}

/** Kunci perangkat kedaluwarsa: lewat valid_until + kelonggaran server (gagal tertutup). */
export function deviceExpired(d, now = Date.now()) {
  const until = Date.parse(d && d.valid_until);
  return Number.isNaN(until) || now > until + DEVICE_GRACE_MS;
}

/**
 * Kunci perangkat di localStorage: bertahan saat tab ditutup, dimuat ulang,
 * atau dibuka dari tab lain, sampai valid_until + kelonggaran. Bila
 * localStorage diblokir, cadangannya sessionStorage lalu memori.
 */
export class DeviceStore {
  constructor(local, session, key = DEVICE_STORE) {
    this.local = local;
    this.session = session;
    this.key = key;
    // Hanya terisi bila rekaman gagal disimpan di penyimpanan mana pun.
    this.memory = null;
  }

  /**
   * Muat perangkat aktif. Rekaman versi lama di sessionStorage dipindah ke
   * localStorage. Rekaman kedaluwarsa dihapus dan dikembalikan sebagai
   * `expired`; antreannya tidak ikut dihapus.
   * @returns {{device: object|null, expired: object|null, migrated: boolean}}
   */
  load(now = Date.now()) {
    let d = parseDevice(readItem(this.local, this.key));
    let fromSession = false;
    if (!d) {
      d = parseDevice(readItem(this.session, this.key));
      fromSession = Boolean(d);
    }
    if (!d && this.memory) d = this.memory;
    if (!d) {
      this.clear(); // rekaman rusak tidak dipakai lagi
      return { device: null, expired: null, migrated: false };
    }
    if (deviceExpired(d, now)) {
      this.clear();
      return { device: null, expired: d, migrated: false };
    }
    const migrated = fromSession && this.save(d) === 'local';
    return { device: d, expired: null, migrated };
  }

  /** @returns {'local'|'session'|'memory'} tempat rekaman tersimpan */
  save(d) {
    const raw = JSON.stringify(d);
    this.memory = null;
    if (writeItem(this.local, this.key, raw)) {
      removeItem(this.session, this.key);
      return 'local';
    }
    if (writeItem(this.session, this.key, raw)) return 'session';
    this.memory = d;
    return 'memory';
  }

  clear() {
    this.memory = null;
    removeItem(this.local, this.key);
    removeItem(this.session, this.key);
  }
}

function parseEntry(raw) {
  let e = raw;
  if (typeof raw === 'string') {
    try {
      e = JSON.parse(raw);
    } catch {
      return null;
    }
  }
  if (!e || typeof e !== 'object' || !str(e.id) || typeof e.device_id !== 'string') return null;
  if (typeof e.code !== 'string' && typeof e.short_code !== 'string') return null;
  return e;
}

/**
 * Antrean pemindaian di localStorage, satu kunci per entri. Menambah atau
 * menghapus satu entri tidak menulis ulang entri lain, jadi dua tab yang
 * memakai perangkat yang sama tidak saling menimpa antrean. Cadangan memori
 * dipakai bila penyimpanan diblokir atau penuh.
 */
export class ScanStore {
  constructor(storage, prefix = SCAN_PREFIX) {
    this.storage = storage;
    this.prefix = prefix;
    this.memory = new Map();
  }

  all() {
    const byId = new Map();
    for (const k of storageKeys(this.storage, this.prefix)) {
      const e = parseEntry(readItem(this.storage, k));
      if (e && k === this.prefix + e.id) byId.set(e.id, e);
    }
    // Entri yang gagal disimpan lebih baru daripada salinan tersimpan.
    for (const [id, e] of this.memory) byId.set(id, { ...e });
    return [...byId.values()];
  }

  get(id) {
    if (this.memory.has(id)) return { ...this.memory.get(id) };
    return parseEntry(readItem(this.storage, this.prefix + id));
  }

  /** @returns {boolean} true bila tersimpan di localStorage (bukan hanya memori) */
  put(entry) {
    if (writeItem(this.storage, this.prefix + entry.id, JSON.stringify(entry))) {
      this.memory.delete(entry.id);
      return true;
    }
    this.memory.set(entry.id, { ...entry });
    return false;
  }

  remove(id) {
    this.memory.delete(id);
    removeItem(this.storage, this.prefix + id);
  }
}

/**
 * Antrean satu perangkat di atas ScanStore. Entri:
 * {id, device_id, event_ref, device_label, code?|short_code?, scanned_at,
 *  created_at, attempts, next_at, origin_label?}. Pengiriman ulang selalu
 * memakai id (client_scan_id) yang sama.
 */
export class ScanQueue {
  constructor(store, device) {
    this.store = store;
    this.device = device;
  }

  list() {
    return this.store.all().filter((x) => x.device_id === this.device.device_id);
  }

  size() {
    return this.list().length;
  }

  /** Tambah atau ganti entri (id sama diganti), ditandai perangkat ini. */
  add(item) {
    this.store.put({
      attempts: 0,
      next_at: 0,
      ...item,
      device_id: this.device.device_id,
      event_ref: this.device.event_ref || '',
      device_label: this.device.label || '',
    });
  }

  update(id, patch) {
    const cur = this.store.get(id);
    // Entri yang sudah terkirim (mis. oleh tab lain) tidak dihidupkan lagi.
    if (!cur || cur.device_id !== this.device.device_id) return;
    this.store.put({ ...cur, ...patch });
  }

  remove(id) {
    this.store.remove(id);
  }

  clear() {
    for (const x of this.list()) this.store.remove(x.id);
  }

  findByValue(field, value) {
    return this.list().find((x) => x[field] === value) || null;
  }

  /** Entri jatuh tempo paling awal (urut created_at agar FIFO). */
  nextDue(now = Date.now()) {
    const due = this.list().filter((x) => (x.next_at || 0) <= now);
    due.sort((a, b) => (a.created_at || 0) - (b.created_at || 0));
    return due[0] || null;
  }

  nextDueAt() {
    const items = this.list();
    if (items.length === 0) return null;
    return Math.min(...items.map((x) => x.next_at || 0));
  }

  /** Saat event `online` atau "Kirim sekarang": semua entri langsung jatuh tempo. */
  makeAllDue() {
    for (const x of this.list()) {
      if (x.next_at) this.store.put({ ...x, next_at: 0 });
    }
  }
}

/**
 * Pindahkan antrean format lama (array per perangkat) ke entri per kunci.
 * Entri lama tidak mencatat event: event_ref dan label hanya diisi bila
 * perangkatnya sama dengan perangkat aktif. Semua entri ditulis dulu, baru
 * kunci lama dihapus, dan entri yang sudah ada tidak ditimpa, jadi aman bila
 * terputus di tengah atau dijalankan berulang. Kunci lama yang rusak dibiarkan.
 * @returns {number} jumlah entri yang dipindah
 */
export function migrateLegacyQueues(storage, store, device = null) {
  let moved = 0;
  for (const key of storageKeys(storage, LEGACY_QUEUE_PREFIX)) {
    const deviceId = key.slice(LEGACY_QUEUE_PREFIX.length);
    let arr;
    try {
      arr = JSON.parse(readItem(storage, key));
    } catch {
      continue;
    }
    if (!deviceId || !Array.isArray(arr)) continue;
    const own = Boolean(device && device.device_id === deviceId);
    let persisted = true;
    for (const x of arr) {
      if (!x || !str(x.id) || (typeof x.code !== 'string' && typeof x.short_code !== 'string')) continue;
      if (store.get(x.id)) continue;
      const ok = store.put({
        attempts: 0,
        next_at: 0,
        created_at: 0,
        ...x,
        device_id: deviceId,
        event_ref: own ? device.event_ref : '',
        device_label: own ? device.label : '',
      });
      if (!ok) persisted = false;
      moved += 1;
    }
    // Penyimpanan penuh: kunci lama tetap ada agar entri tidak hilang saat muat ulang.
    if (persisted) removeItem(storage, key);
  }
  return moved;
}

/**
 * Status entri antrean terhadap perangkat aktif (device null = belum terpasang):
 *   own          milik perangkat aktif, dikirim otomatis.
 *   adoptable    dari pemasangan lama yang kuncinya sudah tidak ada, boleh
 *                dikirim ulang dengan kunci perangkat aktif: event sama, atau
 *                event tidak tercatat (format lama) dan dipindai paling lama
 *                6 jam lalu.
 *   wait         belum ada perangkat aktif; menunggu pemasangan untuk event yang sama.
 *   other_event  milik event lain, tidak pernah dikirim dengan perangkat ini.
 *   stale        format lama yang dipindai lebih dari 6 jam lalu, tidak dikirim otomatis.
 * @returns {'own'|'adoptable'|'wait'|'other_event'|'stale'}
 */
export function entryStatus(entry, device, now = Date.now()) {
  if (device && entry.device_id === device.device_id) return 'own';
  const known = str(entry.event_ref) !== '';
  if (!known) {
    const at = Date.parse(str(entry.scanned_at));
    if (Number.isNaN(at) || now - at > ORPHAN_MAX_AGE_MS) return 'stale';
  }
  if (!device) return 'wait';
  if (known && entry.event_ref !== device.event_ref) return 'other_event';
  return 'adoptable';
}

/**
 * Adopsi entri pemasangan lama yang boleh dikirim ulang dengan kunci
 * perangkat aktif. id (client_scan_id) dipertahankan. Server men-dedupe per
 * perangkat, jadi pemindaian yang ternyata sudah diterima dari pemasangan
 * lama dijawab DUPLIKAT, tidak dicatat dua kali.
 * @returns {number} jumlah entri yang diadopsi
 */
export function adoptOrphans(store, device, now = Date.now()) {
  if (!device) return 0;
  let n = 0;
  for (const e of store.all()) {
    if (entryStatus(e, device, now) !== 'adoptable') continue;
    store.put({
      ...e,
      device_id: device.device_id,
      event_ref: device.event_ref || str(e.event_ref),
      device_label: device.label || '',
      origin_label: str(e.origin_label) || str(e.device_label),
      adopted: true,
      attempts: 0,
      next_at: 0,
    });
    n += 1;
  }
  return n;
}

/**
 * Entri adopsi format lama (tanpa event) yang dijawab SALAH_EVENT ternyata
 * berasal dari event lain: kehadirannya tidak tercatat di event mana pun.
 * Pemanggil mencatatnya di daftar gagal kirim agar tidak hilang diam-diam.
 */
export function adoptedMismatch(item, r) {
  return Boolean(item && item.adopted && r && r.data && r.data.result === 'SALAH_EVENT');
}

/** Semua entri antrean di peramban ini (aktif dan pemasangan lama), terlama dulu. */
export function pendingList(store, device, now = Date.now()) {
  return store
    .all()
    .map((entry) => ({ entry, status: entryStatus(entry, device, now) }))
    .sort((a, b) => (a.entry.created_at || 0) - (b.entry.created_at || 0) || str(a.entry.scanned_at).localeCompare(str(b.entry.scanned_at)));
}

/** Hapus entri yang bukan milik perangkat aktif (setelah dilaporkan ke panitia). */
export function removeOrphans(store, device) {
  let n = 0;
  for (const e of store.all()) {
    if (device && e.device_id === device.device_id) continue;
    store.remove(e.id);
    n += 1;
  }
  return n;
}

/** "Kode K7Q2-9MXA" atau "QR berakhiran ABCD" (QR penuh adalah kredensial). */
function codeLabel(entry) {
  const sc = str(entry && entry.short_code);
  if (sc.length === SHORT_CODE_LEN) return `Kode ${sc.slice(0, 4)}-${sc.slice(4)}`;
  if (sc) return `Kode ${sc}`;
  const tail = str(entry && entry.code) ? entry.code.slice(-4) : str(entry && entry.code_tail);
  return tail ? `QR berakhiran ${tail}` : 'Kode tidak tercatat';
}

/**
 * Baris layar "Pemindaian tertunda": {title, detail}. Kode pendek ditampilkan
 * utuh agar panitia bisa check-in manual di panel bila pemindaian tidak
 * pernah terkirim.
 * @param {{entry: object, status: string}} item hasil pendingList
 */
export function describePending(item) {
  const e = item.entry;
  const when = formatTanggalJam(e.scanned_at);
  const title = when ? `${codeLabel(e)}, dipindai ${when}` : codeLabel(e);
  const from = str(e.origin_label) || str(e.device_label);
  const asal = from ? `Dari pemasangan lama (${from}).` : 'Dari pemasangan lama.';
  let detail;
  switch (item.status) {
    case 'own': {
      // Lolos offline (BL-61): peserta sudah masuk, server belum memeriksa.
      const base = e.offline === 'lolos' ? 'Lolos offline, menunggu dikirim' : 'Menunggu dikirim';
      detail = e.attempts > 0 ? `${base}, sudah dicoba ${e.attempts} kali.` : `${base}.`;
      if (str(e.origin_label)) detail += ` Dipindai di ${e.origin_label}.`;
      break;
    }
    case 'wait':
      detail = `${asal} Dikirim otomatis setelah HP ini dipasang lagi untuk event yang sama.`;
      break;
    case 'other_event':
      detail = `${asal} Untuk event lain, tidak dikirim dengan perangkat ini.`;
      break;
    case 'stale':
      detail = `${asal} Dipindai lebih dari 6 jam lalu, tidak dikirim otomatis.`;
      break;
    default:
      detail = `${asal} Akan dikirim dengan perangkat ini.`;
  }
  return { title, detail };
}

/** Teks status "Antrean" di beranda. */
export function queueStatusText(own, orphans) {
  if (own > 0 && orphans > 0) return `${own} menunggu dikirim, ${orphans} dari pemasangan lama`;
  if (own > 0) return `${own} pemindaian menunggu dikirim`;
  if (orphans > 0) return `${orphans} pemindaian dari pemasangan lama`;
  return 'Kosong';
}

// ---------- Peramban dalam aplikasi (BL-52) ----------

// Penanda WebView Android ("; wv)") dan aplikasi yang membuka tautan di
// peramban sendiri. Hanya untuk peringatan, tidak pernah memblokir.
const IN_APP_RE =
  /; wv\)|\bFBAN\/|\bFBAV\/|\bFB_IAB\b|\bFBIOS\b|Instagram|\bLine\/|musical_ly|Bytedance|\bTikTok\b|Snapchat|MicroMessenger|LinkedInApp|Pinterest|KAKAOTALK|Twitter|WhatsApp|\bGSA\//i;

/**
 * Halaman terbuka di peramban dalam aplikasi lain? Di sana kamera dan
 * penyimpanan bisa tidak berfungsi, padahal token dan kode pemasangan hanya
 * bisa dipakai sekali. WebView iOS tidak memuat token "Safari/" (Safari,
 * Chrome, Firefox, dan Edge iOS memuatnya). Aplikasi Layar Utama
 * (standalone) juga tanpa token itu, jadi dikecualikan.
 * @param {string} ua navigator.userAgent
 * @param {{standalone?: boolean}} opts
 */
export function isInAppBrowser(ua, { standalone = false } = {}) {
  if (typeof ua !== 'string' || ua === '') return false;
  if (IN_APP_RE.test(ua)) return true;
  return /\b(iPhone|iPad|iPod)\b/.test(ua) && !/\bSafari\//.test(ua) && !standalone;
}

/** Body POST /scans dari entri antrean (tanpa field internal). */
export function scanRequestBody(item) {
  const body = { client_scan_id: item.id, scanned_at: item.scanned_at };
  if (item.code) body.code = item.code;
  else if (item.short_code) body.short_code = item.short_code;
  return body;
}

// ---------- Daftar gagal kirim (BL-32) ----------

/**
 * Alasan gagal kirim yang dibaca petugas, dari problem absensi bila ada.
 * @param {unknown} problem body problem+json
 * @param {number} status kode HTTP
 */
export function failedReason(problem, status) {
  const code = problem && typeof problem.code === 'string' ? problem.code : '';
  if (code === 'DEVICE_REVOKED') return 'Perangkat dicabut panitia sebelum pemindaian ini terkirim.';
  if (code === 'DEVICE_EXPIRED') return 'Masa tugas perangkat berakhir sebelum pemindaian ini terkirim.';
  if (code === 'DEVICE_KEY_INVALID') return 'Kunci perangkat tidak dikenal server.';
  const detail = problem && typeof problem.detail === 'string' ? problem.detail.trim() : '';
  if (detail) return detail;
  return status ? `Server menolak pemindaian ini (HTTP ${status}).` : 'Pemindaian ini tidak bisa dikirim.';
}

/**
 * Entri daftar gagal kirim dari entri antrean. Kode QR penuh adalah
 * kredensial tiket dan tidak pernah dikirim ulang dari daftar ini, jadi yang
 * disimpan hanya 4 karakter terakhirnya. Kode pendek disimpan utuh karena
 * tercetak di tiket dan dipakai panitia untuk mencari peserta.
 * @param {{id: string, code?: string, short_code?: string, scanned_at?: string, created_at?: number}} item
 * @param {{status?: number, problem?: unknown, reason?: string, deviceLabel?: string}} info
 */
export function failedEntry(item, info = {}, now = Date.now()) {
  const problem = info.problem;
  const entry = {
    id: item.id,
    scanned_at: item.scanned_at || '',
    failed_at: new Date(now).toISOString(),
    status: info.status || 0,
    problem_code: problem && typeof problem.code === 'string' ? problem.code : '',
    reason: info.reason || failedReason(problem, info.status || 0),
    device_label: info.deviceLabel || '',
  };
  if (item.short_code) entry.short_code = item.short_code;
  else if (item.code) entry.code_tail = String(item.code).slice(-4);
  if (item.offline === 'lolos') entry.offline = true;
  return entry;
}

/** Baris tampilan satu entri gagal kirim: {title, detail}. */
export function describeFailed(entry) {
  const kode = codeLabel(entry);
  const when = formatTanggalJam(entry && entry.scanned_at);
  const parts = [entry && entry.reason ? entry.reason : 'Pemindaian ini tidak bisa dikirim.'];
  // Peserta sudah masuk dengan status lolos offline, tetapi server tidak pernah menerimanya.
  if (entry && entry.offline) parts.push('Peserta sudah lolos offline, tetapi kehadirannya belum tercatat di server.');
  if (entry && entry.device_label) parts.push(`Perangkat: ${entry.device_label}.`);
  return { title: when ? `${kode}, dipindai ${when}` : kode, detail: parts.join(' ') };
}

/**
 * Daftar pemindaian yang gagal dikirim secara final (localStorage, satu
 * kunci untuk semua perangkat di peramban ini). Tidak dikirim ulang otomatis;
 * petugas melaporkannya ke panitia. Tetap terlihat setelah perangkat dicabut
 * dan dipasang ulang.
 */
export class FailedScans extends StoredList {
  /** Terbaru dulu (waktu pindai). */
  sorted() {
    return this.list().sort((a, b) => String(b.scanned_at).localeCompare(String(a.scanned_at)));
  }
}

/**
 * Terapkan respons kiriman ulang satu entri antrean. Jawaban final absensi
 * (400/4xx) memindahkan entri ke daftar gagal kirim; gangguan sementara
 * (termasuk HTML 403 dari CDN) menjadwalkan ulang dengan backoff dan tidak
 * pernah membuang entri. 401 diserahkan ke pemanggil (perangkat dipensiunkan).
 * @returns {'result'|'revoked'|'failed'|'retry'}
 */
export function settleQueued(queue, failedList, item, r, ctx = {}) {
  const now = ctx.now ?? Date.now();
  const kind = classifyScanResponse(r);
  if (kind === 'result') {
    queue.remove(item.id);
    return 'result';
  }
  if (kind === 'revoked') return 'revoked';
  if (kind === 'invalid' || kind === 'failed') {
    // Tulis ke daftar gagal dulu, baru hapus dari antrean: tidak ada celah hilang.
    failedList.addAll([failedEntry(item, { status: r.status, problem: r.data, deviceLabel: ctx.deviceLabel }, now)]);
    queue.remove(item.id);
    return 'failed';
  }
  const attempts = (item.attempts || 0) + 1;
  queue.update(item.id, { attempts, next_at: now + (r.retryAfterMs ?? backoffDelay(attempts, ctx.rand)) });
  return 'retry';
}

/**
 * Pindahkan seluruh antrean perangkat yang tidak bisa dikirim lagi (mis.
 * perangkat dicabut) ke daftar gagal kirim. Mengembalikan jumlah entri.
 */
export function retireQueue(queue, failedList, info = {}, now = Date.now()) {
  const items = queue.list();
  if (items.length === 0) return 0;
  failedList.addAll(items.map((it) => failedEntry(it, info, now)));
  queue.clear();
  return items.length;
}

// ---------- Umpan balik suara (BL-70) ----------

// Nada per warna hasil: hz (0 = jeda), ms, bentuk gelombang, gain. VALID dua
// nada naik yang cerah; LOLOS OFFLINE dua nada naik yang lebih rendah dan
// lembut (triangle) agar beda dari VALID; DITOLAK dan SUDAH DIPAKAI dua
// dengung rendah; menunggu sinyal dan netral satu nada tengah. Petugas bisa
// membedakan tanpa menatap layar.
const REJECT_TONE = [
  { hz: 196, ms: 170, wave: 'square', gain: 0.16 },
  { hz: 0, ms: 70 },
  { hz: 196, ms: 220, wave: 'square', gain: 0.16 },
];
const TONES = {
  valid: [
    { hz: 880, ms: 90, wave: 'sine', gain: 0.4 },
    { hz: 1320, ms: 150, wave: 'sine', gain: 0.4 },
  ],
  offline: [
    { hz: 587, ms: 110, wave: 'triangle', gain: 0.4 },
    { hz: 784, ms: 170, wave: 'triangle', gain: 0.4 },
  ],
  rejected: REJECT_TONE,
  used: REJECT_TONE,
  pending: [{ hz: 523, ms: 220, wave: 'triangle', gain: 0.35 }],
  neutral: [{ hz: 523, ms: 220, wave: 'triangle', gain: 0.35 }],
};

/** Urutan nada untuk warna hasil; [] untuk warna tanpa bunyi (mis. busy). */
export function toneFor(tone) {
  return (TONES[tone] || []).map((n) => ({ ...n }));
}

/** Preferensi suara tersimpan ('on'/'off'); bawaan menyala. */
export function parseSoundPref(raw) {
  return raw !== 'off';
}

// ---------- Verifikasi offline (BL-61) ----------
// Selagi ada sinyal, pemindai mengunduh paket pass event perangkat (GET
// /scans/offline-pack, lihat service/offline.go). Bila server tidak
// terjangkau, tiket diperiksa dengan paket itu. Yang cocok tampil "Lolos
// offline" (tidak pernah Valid), diantrekan seperti biasa, dan diputuskan
// server saat sinkron. Paket tanpa data pribadi dan tanpa kode mentah.

export const OFFLINE_FORMAT = 1;
/** Paket per perangkat: {pack, checked_at, offset_ms}. */
export const OFFLINE_PACK_PREFIX = 'ebh_absensi_offline_v1:';
/** Pemakaian lokal per perangkat: {"c:<hash>"|"s:<hash>": {at, by}}. */
export const OFFLINE_USE_PREFIX = 'ebh_absensi_offline_use_v1:';
/** Hasil sinkron yang perlu dicek panitia (semua perangkat di peramban ini). */
export const CONFLICT_STORE = 'ebh_absensi_conflicts_v1';
/** Paket yang terakhir dikonfirmasi server lebih dari 12 jam lalu tidak dipakai. */
export const OFFLINE_MAX_AGE_MS = 12 * 60 * 60 * 1000;
/** Paket lebih tua dari ini ditandai perlu diperbarui di beranda. */
export const OFFLINE_STALE_MS = 30 * 60 * 1000;
/** Sama dengan AlreadyRecordedWindow server (ALREADY_RECORDED). */
export const OFFLINE_RECENT_MS = 30000;
/** Lolos offline menutup sendiri, sedikit lebih lama dari VALID agar warnanya terlihat. */
export const OFFLINE_DISMISS_MS = 2000;
/** Selisih jam HP dan server di bawah ini dianggap derau jaringan. */
export const CLOCK_SKEW_MIN_MS = 60000;
const OFFLINE_TAG_DOMAIN = 'absensi-offline-v1:';
const CODE_HASH_RE = /^[0-9a-f]{16}$/;
const SHORT_TAG_RE = /^[0-9a-f]{5}$/;
const PACK_STATUSES = new Set(['active', 'used', 'revoked']);

function defaultSubtle() {
  try {
    const c = globalThis.crypto;
    return c && c.subtle ? c.subtle : null;
  } catch {
    return null;
  }
}

/** Verifikasi offline butuh WebCrypto, yang hanya ada di konteks aman (HTTPS atau localhost). */
export function offlineSupported(subtle = defaultSubtle()) {
  return Boolean(subtle && typeof subtle.digest === 'function' && typeof TextEncoder === 'function');
}

/** sha256 hex; null bila WebCrypto tidak tersedia atau gagal. */
export async function sha256Hex(text, subtle = defaultSubtle()) {
  if (!offlineSupported(subtle)) return null;
  try {
    const buf = await subtle.digest('SHA-256', new TextEncoder().encode(String(text)));
    return Array.from(new Uint8Array(buf), (b) => b.toString(16).padStart(2, '0')).join('');
  } catch {
    return null;
  }
}

/** Nilai pindaian entri antrean sebagai {field, value} (bentuk classifyScanned). */
export function scanValue(item) {
  if (item && typeof item.code === 'string' && item.code) return { field: 'code', value: item.code };
  if (item && typeof item.short_code === 'string' && item.short_code) return { field: 'short_code', value: item.short_code };
  return null;
}

/**
 * Kunci pemeriksaan offline untuk satu pindaian ({field, value}).
 *   QR penuh   : {code} = 16 hex pertama sha256(isi QR), sama dengan awalan
 *                passes.code_hash di server.
 *   kode pendek: dari sha256("absensi-offline-v1:<event_ref>:<kode>"), tag 5
 *                hex dicocokkan ke paket dan short 16 hex menjadi kunci
 *                pemakaian lokal (kode pendek tidak disimpan mentah).
 * @returns {Promise<{code: string}|{tag: string, short: string}|null>}
 */
export async function offlineKey(c, eventRef, subtle = defaultSubtle()) {
  if (!c || !str(c.value)) return null;
  if (c.field === 'code') {
    const h = await sha256Hex(c.value, subtle);
    return h ? { code: h.slice(0, 16) } : null;
  }
  if (c.field !== 'short_code' || !str(eventRef)) return null;
  const h = await sha256Hex(`${OFFLINE_TAG_DOMAIN}${eventRef}:${c.value}`, subtle);
  return h ? { tag: h.slice(0, 5), short: h.slice(0, 16) } : null;
}

/**
 * Validasi paket dari server untuk perangkat ini. Format lain, event atau
 * perangkat lain, dan entri rusak membuat seluruh paket ditolak (gagal
 * tertutup: tanpa paket, pemindaian tanpa sinyal kembali ke "Menunggu sinyal").
 * @returns {object|null} paket bersih
 */
export function parseOfflinePack(raw, device) {
  let p = raw;
  if (typeof raw === 'string') {
    try {
      p = JSON.parse(raw);
    } catch {
      return null;
    }
  }
  if (!p || typeof p !== 'object' || p.format !== OFFLINE_FORMAT || !device) return null;
  if (!str(p.event_ref) || p.event_ref !== device.event_ref || p.device_id !== device.device_id) return null;
  if (!str(p.version) || Number.isNaN(Date.parse(str(p.generated_at)))) return null;
  if (!Array.isArray(p.windows) || !Array.isArray(p.passes)) return null;
  const windows = [];
  for (const w of p.windows) {
    const from = Date.parse(str(w && w.valid_from));
    const until = Date.parse(str(w && w.valid_until));
    if (Number.isNaN(from) || Number.isNaN(until) || until <= from) return null;
    windows.push({ valid_from: w.valid_from, valid_until: w.valid_until });
  }
  const passes = [];
  for (const x of p.passes) {
    if (!x || !CODE_HASH_RE.test(str(x.code_hash)) || !SHORT_TAG_RE.test(str(x.short_tag))) return null;
    if (!Number.isInteger(x.window) || x.window < 0 || x.window >= windows.length || !PACK_STATUSES.has(x.status)) return null;
    const e = { code_hash: x.code_hash, short_tag: x.short_tag, window: x.window, status: x.status };
    if (x.status === 'used') {
      e.used_at = str(x.used_at);
      e.used_by = str(x.used_by);
    }
    passes.push(e);
  }
  return { format: p.format, event_ref: p.event_ref, device_id: p.device_id, version: p.version, generated_at: p.generated_at, windows, passes };
}

/**
 * Paket bisa dipakai memeriksa offline: ada dan berisi minimal satu pass.
 * Paket kosong (pass belum tersinkron dari core saat diunduh) akan menolak
 * semua tiket dan menahan gerbang, jadi pemindaian kembali ke "Menunggu sinyal".
 */
export function offlineUsable(off) {
  return Boolean(off && off.pack && Array.isArray(off.pack.passes) && off.pack.passes.length > 0);
}

/** Indeks pencarian paket: code_hash ke entri, short_tag ke entri (bisa lebih dari satu). */
export function indexOfflinePack(pack) {
  const windows = pack.windows.map((w) => [Date.parse(w.valid_from), Date.parse(w.valid_until)]);
  const byCode = new Map();
  const byTag = new Map();
  pack.passes.forEach((e, i) => {
    byCode.set(e.code_hash, i);
    const list = byTag.get(e.short_tag);
    if (list) list.push(i);
    else byTag.set(e.short_tag, [i]);
  });
  return { pack, windows, byCode, byTag };
}

/** Pemakaian lokal: perangkat ini dalam 30 dtk = sudah tercatat, selain itu sudah dipakai. */
export function usedVerdict(use, now) {
  const at = str(use && use.at);
  const by = str(use && use.by);
  const t = Date.parse(at);
  if (!by && !Number.isNaN(t) && Math.abs(now - t) <= OFFLINE_RECENT_MS) return { kind: 'recent', at };
  return { kind: 'used', at, by, self: !by };
}

function entryVerdict(index, i, now) {
  const e = index.pack.passes[i];
  if (e.status === 'revoked') return { kind: 'revoked', entry: i };
  if (e.status === 'used') return { kind: 'used', at: e.used_at || '', by: e.used_by || '', self: false, entry: i };
  const [from, until] = index.windows[e.window];
  if (now < from) return { kind: 'not_yet', from: index.pack.windows[e.window].valid_from, entry: i };
  if (now >= until) return { kind: 'expired', until: index.pack.windows[e.window].valid_until, entry: i };
  return { kind: 'lolos', entry: i };
}

/** Kunci pemakaian lokal: QR, kode pendek, dan entri paket bila tag kode pendek unik. */
function useKeys(index, key) {
  const keys = [];
  if (key.code) keys.push(`c:${key.code}`);
  if (key.short) {
    keys.push(`s:${key.short}`);
    const cands = index.byTag.get(key.tag) || [];
    // Tag unik: QR tiket yang sama juga tertolak di HP ini, begitu pula sebaliknya.
    if (cands.length === 1) keys.push(`c:${index.pack.passes[cands[0]].code_hash}`);
  }
  return keys;
}

/** Kunci pemakaian lokal yang dicatat setelah pindaian lolos offline atau VALID. */
export function offlineUseKeys(index, key) {
  return useKeys(index, key);
}

const REJECT_ORDER = ['used', 'revoked', 'not_yet', 'expired'];

/**
 * Putusan offline untuk satu pindaian, urutan sama dengan classify() di
 * server: pemakaian (lokal lalu paket), dicabut, belum dibuka, kedaluwarsa.
 *   lolos   : cocok, aktif, dalam jendela, dan belum dipakai menurut HP ini.
 *   recent  : baru saja lolos di HP ini (maksimal 30 dtk), seperti ALREADY_RECORDED.
 *   used    : sudah dipakai menurut paket, atau sudah lolos di HP ini.
 *   revoked, not_yet, expired: seperti DICABUT, BELUM_DIBUKA, KEDALUWARSA.
 *   unknown : tidak ada di paket (kode lain, event lain, atau pass yang lebih
 *             baru dari paket).
 *   short_check: kode pendek cocok dengan tag pass aktif, tetapi tidak
 *             pernah lolos offline. Tag hanya 20 bit, jadi kode karangan atau
 *             salah ketik cocok dengan peluang sekitar A/2^20 per kode (A = pass
 *             aktif; 20.000 pass sekitar 1,9%). Hanya QR (awalan hash 64 bit)
 *             yang bisa lolos offline.
 * Tag kode pendek bisa dimiliki lebih dari satu pass; bila salah satu aktif,
 * putusannya short_check (unique=false bila tag dimiliki lebih dari satu).
 * @param {ReturnType<typeof indexOfflinePack>} index
 * @param {{code?: string, tag?: string, short?: string}} key hasil offlineKey
 * @param {Record<string, {at: string, by?: string}>} uses pemakaian lokal
 * @param {number} now jam server (ms)
 */
export function offlineVerdict(index, key, uses, now) {
  for (const k of useKeys(index, key)) {
    const u = uses && uses[k];
    if (u) return usedVerdict(u, now);
  }
  let cands = [];
  if (key.code) {
    const i = index.byCode.get(key.code);
    if (i !== undefined) cands = [i];
  } else if (key.tag) {
    cands = index.byTag.get(key.tag) || [];
  }
  if (cands.length === 0) return { kind: 'unknown' };
  const verdicts = cands.map((i) => entryVerdict(index, i, now));
  const ok = verdicts.find((v) => v.kind === 'lolos');
  if (ok) {
    const unique = cands.length === 1;
    return key.code ? { ...ok, unique } : { kind: 'short_check', entry: ok.entry, unique };
  }
  for (const kind of REJECT_ORDER) {
    const v = verdicts.find((x) => x.kind === kind);
    if (v) return v;
  }
  return verdicts[0];
}

/**
 * Tampilan putusan offline. "Lolos offline" punya warna dan ikon sendiri dan
 * tidak pernah berjudul Valid (PLAN §4d): server belum memeriksa tiketnya.
 * @param {object} v hasil offlineVerdict
 * @param {{checkedAt?: number}} ctx waktu paket terakhir dikonfirmasi server
 */
export function offlineView(v, ctx = {}) {
  switch (v && v.kind) {
    case 'lolos':
      return {
        tone: 'offline',
        title: 'Lolos offline',
        detail: 'Tiket cocok dengan daftar offline di HP ini. Silakan masuk. Pemindaian dikirim ke server saat sinyal kembali.',
        autoDismissMs: OFFLINE_DISMISS_MS,
      };
    case 'short_check':
      return {
        tone: 'neutral',
        title: 'Minta QR tiket',
        detail: 'Kode pendek tidak bisa dipastikan tanpa sinyal. Pindai QR tiket peserta, atau arahkan ke meja panitia.',
        autoDismissMs: 0,
      };
    case 'recent':
      return {
        tone: 'neutral',
        title: 'Sudah tercatat',
        detail: 'Tiket ini baru saja lolos di HP ini. Tidak perlu memindai ulang.',
        autoDismissMs: 0,
      };
    case 'used': {
      const jam = formatJam(v.at);
      let detail;
      if (v.self) detail = jam ? `Sudah lolos pukul ${jam} WIB di HP ini.` : 'Tiket ini sudah lolos sebelumnya di HP ini.';
      else if (jam && v.by) detail = `Sudah dipakai pukul ${jam} WIB di ${v.by}.`;
      else if (jam) detail = `Sudah dipakai pukul ${jam} WIB.`;
      else detail = 'Tiket ini sudah dipakai sebelumnya.';
      return { tone: 'used', title: 'Sudah dipakai', detail, autoDismissMs: 0 };
    }
    case 'revoked':
      return { tone: 'rejected', title: 'Ditolak', detail: 'Tiket ini sudah dicabut. Arahkan ke meja panitia.', autoDismissMs: 0 };
    case 'not_yet':
      return { tone: 'rejected', title: 'Belum berlaku', detail: `Tiket baru berlaku mulai ${formatTanggalJam(v.from)}.`, autoDismissMs: 0 };
    case 'expired':
      return {
        tone: 'rejected',
        title: 'Kedaluwarsa',
        detail: `Masa berlaku tiket berakhir ${formatTanggalJam(v.until)}. Arahkan ke meja panitia.`,
        autoDismissMs: 0,
      };
    default: {
      const when = formatTanggalJam(ctx.checkedAt);
      return {
        tone: 'rejected',
        title: 'Tidak ada di daftar',
        detail: `Kode ini tidak ada di daftar offline HP ini${when ? ` (diperbarui ${when})` : ''}. Arahkan ke meja panitia untuk dicek.`,
        autoDismissMs: 0,
      };
    }
  }
}

/** Paket diperbarui tiap 3 menit selagi ada sinyal (server: 4 beruntun, lalu 1 per 15 dtk). */
export const PACK_REFRESH_MS = 3 * 60 * 1000;
/** Jarak minimum antarunduhan yang tidak dipaksa. */
export const PACK_MIN_GAP_MS = 30 * 1000;
const PACK_MAX_BACKOFF_MS = 5 * 60 * 1000;
const PACK_TOO_LARGE_RETRY_MS = 30 * 60 * 1000;

/**
 * Keputusan atas respons GET /scans/offline-pack:
 *   pack      : 2xx JSON; isinya divalidasi parseOfflinePack.
 *   unchanged : 304 dan HP sudah punya paket versi itu.
 *   revoked   : 401 dari absensi (perangkat dicabut atau berakhir).
 *   too_large : 422 OFFLINE_PACK_TOO_LARGE (event terlalu besar untuk offline).
 *   retry     : selain itu (tanpa sinyal, halaman CDN, 5xx, 429); paket lama tetap dipakai.
 * @returns {'pack'|'unchanged'|'revoked'|'too_large'|'retry'}
 */
export function classifyPackResponse(r, hasPack) {
  if (!r) return 'retry';
  if (r.status === 304) return hasPack ? 'unchanged' : 'retry';
  if (r.ok && r.data && typeof r.data === 'object') return 'pack';
  if (!isAbsensiProblem(r)) return 'retry';
  if (r.status === 401) return 'revoked';
  if (r.status === 422 && r.data.code === 'OFFLINE_PACK_TOO_LARGE') return 'too_large';
  return 'retry';
}

/** Jeda sebelum mencoba unduh paket lagi setelah gagal ke-n. */
export function packRetryDelay(outcome, failures, retryAfterMs = null) {
  if (outcome === 'too_large') return PACK_TOO_LARGE_RETRY_MS;
  if (retryAfterMs != null) return Math.min(PACK_MAX_BACKOFF_MS, Math.max(PACK_MIN_GAP_MS, retryAfterMs));
  const n = Math.max(1, Math.floor(failures));
  return Math.min(PACK_MAX_BACKOFF_MS, PACK_MIN_GAP_MS * 2 ** Math.min(n - 1, 8));
}

/**
 * Pemakaian lokal dari jawaban server untuk satu kode: VALID dan
 * ALREADY_RECORDED dipakai perangkat ini, DUPLIKAT dipakai perangkat lain;
 * hasil lain tidak memakai pass (null).
 */
export function serverUse(res, scannedAt = '') {
  const result = str(res && res.result);
  if (result === 'VALID') return { at: str(res.scanned_at) || str(scannedAt), by: '' };
  if (result === 'ALREADY_RECORDED') return { at: str(res.first_used_at) || str(scannedAt), by: '' };
  if (result === 'DUPLIKAT') return { at: str(res.first_used_at), by: str(res.first_used_device_label) || 'perangkat lain' };
  return null;
}

/**
 * Selisih jam server dan HP (ms) dari generated_at paket; di bawah satu
 * menit dianggap derau jaringan (0). Dipakai untuk jendela berlaku offline
 * dan scanned_at, agar putusan HP dan server memakai jam yang sama.
 */
export function clockOffset(generatedAt, receivedAtMs) {
  const t = Date.parse(str(generatedAt));
  if (Number.isNaN(t) || !Number.isFinite(receivedAtMs)) return 0;
  const d = t - receivedAtMs;
  return Math.abs(d) >= CLOCK_SKEW_MIN_MS ? d : 0;
}

/**
 * Paket offline dan pemakaian lokal per perangkat di localStorage, dengan
 * cadangan memori selama tab terbuka bila penyimpanan penuh atau diblokir.
 */
export class OfflineStore {
  constructor(storage) {
    this.storage = storage;
    this.memory = new Map(); // kunci storage -> JSON yang gagal disimpan
  }

  read(key) {
    if (this.memory.has(key)) return this.memory.get(key);
    return readItem(this.storage, key);
  }

  write(key, value) {
    if (writeItem(this.storage, key, value)) {
      this.memory.delete(key);
      return true;
    }
    this.memory.set(key, value);
    return false;
  }

  readJSON(key) {
    try {
      const v = JSON.parse(this.read(key));
      return v && typeof v === 'object' && !Array.isArray(v) ? v : null;
    } catch {
      return null;
    }
  }

  /**
   * Paket perangkat yang masih boleh dipakai beserta indeksnya, atau null bila
   * tidak ada, rusak, milik event lain, atau terakhir dikonfirmasi server
   * lebih dari 12 jam lalu.
   * @returns {{pack: object, index: object, checkedAt: number, offsetMs: number}|null}
   */
  load(device, now = Date.now()) {
    if (!device) return null;
    const rec = this.readJSON(OFFLINE_PACK_PREFIX + device.device_id);
    if (!rec) return null;
    const pack = parseOfflinePack(rec.pack, device);
    const checkedAt = Number(rec.checked_at);
    if (!pack || !Number.isFinite(checkedAt) || Math.abs(now - checkedAt) > OFFLINE_MAX_AGE_MS) return null;
    const offsetMs = Number(rec.offset_ms);
    return { pack, index: indexOfflinePack(pack), checkedAt, offsetMs: Number.isFinite(offsetMs) ? offsetMs : 0 };
  }

  /** Simpan paket baru; mengembalikan bentuk yang sama dengan load(). */
  save(device, pack, { checkedAt = Date.now(), offsetMs = 0 } = {}) {
    this.write(OFFLINE_PACK_PREFIX + device.device_id, JSON.stringify({ pack, checked_at: checkedAt, offset_ms: offsetMs }));
    return { pack, index: indexOfflinePack(pack), checkedAt, offsetMs };
  }

  /** Server menjawab 304: isi paket masih terbaru per checkedAt. */
  touch(device, checkedAt = Date.now()) {
    const key = OFFLINE_PACK_PREFIX + device.device_id;
    const rec = this.readJSON(key);
    if (!rec) return false;
    rec.checked_at = checkedAt;
    this.write(key, JSON.stringify(rec));
    return true;
  }

  uses(deviceId) {
    return this.readJSON(OFFLINE_USE_PREFIX + deviceId) || {};
  }

  addUses(deviceId, keys, rec) {
    if (!keys || keys.length === 0) return;
    const u = this.uses(deviceId);
    for (const k of keys) u[k] = { at: str(rec && rec.at), by: str(rec && rec.by) };
    this.write(OFFLINE_USE_PREFIX + deviceId, JSON.stringify(u));
  }

  removeUses(deviceId, keys) {
    const u = this.uses(deviceId);
    let changed = false;
    for (const k of keys || []) {
      if (k in u) {
        delete u[k];
        changed = true;
      }
    }
    if (changed) this.write(OFFLINE_USE_PREFIX + deviceId, JSON.stringify(u));
  }

  /** Hapus paket dan pemakaian lokal perangkat lain (semua bila keepDeviceId kosong). */
  prune(keepDeviceId = '') {
    for (const prefix of [OFFLINE_PACK_PREFIX, OFFLINE_USE_PREFIX]) {
      const keep = keepDeviceId ? prefix + keepDeviceId : '';
      for (const k of storageKeys(this.storage, prefix)) {
        if (k !== keep) removeItem(this.storage, k);
      }
      for (const k of [...this.memory.keys()]) {
        if (k.startsWith(prefix) && k !== keep) this.memory.delete(k);
      }
    }
  }
}

const numberFmt = new Intl.NumberFormat('id-ID');

/**
 * Status "Daftar offline" di beranda: {state, text}.
 * @param {{device: boolean, supported: boolean, offline: object|null, loading?: boolean, error?: string}} s
 */
export function offlineStatus(s, now = Date.now()) {
  if (!s.device) return { state: 'wait', text: 'Belum ada' };
  if (!s.supported) return { state: 'bad', text: 'Tidak didukung peramban ini' };
  if (s.offline) {
    const jam = formatJam(s.offline.checkedAt);
    if (!offlineUsable(s.offline)) return { state: 'warn', text: `Belum ada tiket, diperbarui ${jam} WIB` };
    const n = numberFmt.format(s.offline.pack.passes.length);
    const stale = now - s.offline.checkedAt > OFFLINE_STALE_MS;
    return { state: stale ? 'warn' : 'ok', text: `${n} tiket, diperbarui ${jam} WIB` };
  }
  if (s.error === 'too_large') return { state: 'warn', text: 'Event terlalu besar, hanya daring' };
  if (s.loading) return { state: 'wait', text: 'Mengunduh' };
  return { state: 'warn', text: 'Belum diunduh' };
}

/** Kegagalan dalam jendela geser; cermin kunci input manual server (10 per menit). */
export class FailureWindow {
  constructor(limit = 10, windowMs = 60000) {
    this.limit = limit;
    this.windowMs = windowMs;
    this.times = [];
  }

  prune(now) {
    this.times = this.times.filter((t) => now - t < this.windowMs);
  }

  record(now = Date.now()) {
    this.prune(now);
    this.times.push(now);
  }

  /** Milidetik sampai boleh mencoba lagi; 0 berarti boleh. */
  retryAfter(now = Date.now()) {
    this.prune(now);
    return this.times.length >= this.limit ? this.times[0] + this.windowMs - now : 0;
  }
}

// ---------- Hasil sinkron offline (BL-61) ----------

/**
 * Pemindaian yang lolos offline ternyata tidak diterima server saat sinkron
 * (hasil selain VALID dan ALREADY_RECORDED). DUPLIKAT di sini berarti
 * duplikat lintas perangkat: tiket sudah dipakai di perangkat lain sebelum
 * HP ini tersambung lagi.
 */
export function offlineConflict(item, r) {
  if (!item || item.offline !== 'lolos' || !isScanResult(r)) return false;
  return r.data.result !== 'VALID' && r.data.result !== 'ALREADY_RECORDED';
}

/**
 * Entri daftar hasil sinkron dari entri antrean dan ScanResult. Seperti daftar
 * gagal kirim, kode QR penuh tidak disimpan (hanya 4 karakter terakhir).
 */
export function conflictEntry(item, res, info = {}, now = Date.now()) {
  const entry = {
    id: item.id,
    scanned_at: item.scanned_at || '',
    synced_at: new Date(now).toISOString(),
    result: str(res && res.result),
    message: str(res && res.message),
    first_used_at: str(res && res.first_used_at),
    first_used_device_label: str(res && res.first_used_device_label),
    device_label: info.deviceLabel || '',
  };
  if (item.short_code) entry.short_code = item.short_code;
  else if (item.code) entry.code_tail = String(item.code).slice(-4);
  return entry;
}

const CONFLICT_REASONS = {
  SALAH_EVENT: 'tiket ini untuk event lain.',
  DICABUT: 'tiket sudah dicabut.',
  BELUM_DIBUKA: 'tiket belum berlaku saat dipindai.',
  KEDALUWARSA: 'masa berlaku tiket sudah lewat saat dipindai.',
  TIDAK_DIKENAL: 'kode tidak dikenal.',
  INVALID_FORMAT: 'format kode tidak valid.',
};

/** Baris tampilan satu hasil sinkron: {title, detail}. */
export function describeConflict(e) {
  const when = formatTanggalJam(e && e.scanned_at);
  const title = `${codeLabel(e)}, lolos offline${when ? ` ${when}` : ''}`;
  let detail;
  if (e.result === 'DUPLIKAT') {
    const jam = formatJam(e.first_used_at);
    const at = jam ? ` pukul ${jam} WIB` : '';
    const label = str(e.first_used_device_label);
    detail =
      label && label !== str(e.device_label)
        ? `Duplikat lintas perangkat: tiket sudah dipakai${at} di ${label}.`
        : `Tiket ini ternyata sudah dipakai sebelumnya${at}.`;
  } else {
    detail = `Ditolak server: ${CONFLICT_REASONS[e.result] || str(e.message) || 'hasil tidak dikenali.'}`;
  }
  if (e.device_label) detail += ` Perangkat: ${e.device_label}.`;
  return { title, detail };
}

/** Daftar hasil sinkron offline yang perlu dicek panitia (localStorage). */
export class OfflineConflicts extends StoredList {
  /** Terbaru dulu (waktu pindai). */
  sorted() {
    return this.list().sort((a, b) => String(b.scanned_at).localeCompare(String(a.scanned_at)));
  }
}
