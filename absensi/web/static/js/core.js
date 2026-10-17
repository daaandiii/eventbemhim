// Logika murni UI pemindai petugas gerbang (tanpa DOM), agar bisa diuji
// dengan `node --test absensi/web/tests/`. Semua teks yang tampil ke petugas
// berasal dari docs/design/MICROCOPY.md §18.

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

/**
 * Problem 429 karena input kode pendek dikunci sementara (bukan laju perangkat).
 * Body tanpa kode (server lama) dianggap kunci manual agar perilaku lama tetap.
 */
export function isManualLocked(problem) {
  const code = problem && typeof problem.code === 'string' ? problem.code : '';
  return code === '' || code === 'MANUAL_ENTRY_LOCKED' || code === 'TOO_MANY_REQUESTS';
}

/** Status yang boleh diulang dengan client_scan_id yang sama (UX-05). */
export function isRetryableStatus(status) {
  return status === 0 || status === 408 || status === 425 || status === 429 || status >= 500;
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
 * Antrean pemindaian yang belum terkirim (localStorage), per perangkat.
 * Entri: {id, code?|short_code?, scanned_at, attempts, next_at, created_at}.
 * Pengiriman ulang selalu memakai id (client_scan_id) yang sama.
 */
export class ScanQueue {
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
    const items = this.list().filter((x) => x.id !== item.id);
    items.push({ attempts: 0, next_at: 0, ...item });
    this.save(items);
  }

  remove(id) {
    this.save(this.list().filter((x) => x.id !== id));
  }

  update(id, patch) {
    this.save(this.list().map((x) => (x.id === id ? { ...x, ...patch } : x)));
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

  /** Saat event `online`: semua entri langsung jatuh tempo. */
  makeAllDue() {
    const items = this.list();
    if (items.length) this.save(items.map((x) => ({ ...x, next_at: 0 })));
  }
}

/** Body POST /scans dari entri antrean (tanpa field internal). */
export function scanRequestBody(item) {
  const body = { client_scan_id: item.id, scanned_at: item.scanned_at };
  if (item.code) body.code = item.code;
  else if (item.short_code) body.short_code = item.short_code;
  return body;
}
