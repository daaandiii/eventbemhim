/**
 * idfmt: format angka, uang, dan waktu Bahasa Indonesia (MICROCOPY §2).
 * Semua waktu ditampilkan dalam Asia/Jakarta dengan akhiran "WIB".
 */

export const TZ = "Asia/Jakarta";

const MONTHS_SHORT = [
  "Jan",
  "Feb",
  "Mar",
  "Apr",
  "Mei",
  "Jun",
  "Jul",
  "Agu",
  "Sep",
  "Okt",
  "Nov",
  "Des",
] as const;
const MONTHS_LONG = [
  "Januari",
  "Februari",
  "Maret",
  "April",
  "Mei",
  "Juni",
  "Juli",
  "Agustus",
  "September",
  "Oktober",
  "November",
  "Desember",
] as const;
const DAYS_SHORT = ["Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"] as const;
const DAYS_LONG = ["Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"] as const;

/** WIB = UTC+7 tanpa DST, jadi bagian tanggal bisa dihitung langsung tanpa Intl. */
const WIB_OFFSET_MS = 7 * 60 * 60 * 1000;

type Parts = {
  year: number;
  month: number;
  day: number;
  weekday: number;
  hour: number;
  minute: number;
};

function toDate(value: Date | string | number): Date {
  return value instanceof Date ? value : new Date(value);
}

export function wibParts(value: Date | string | number): Parts {
  const shifted = new Date(toDate(value).getTime() + WIB_OFFSET_MS);
  return {
    year: shifted.getUTCFullYear(),
    month: shifted.getUTCMonth(),
    day: shifted.getUTCDate(),
    weekday: shifted.getUTCDay(),
    hour: shifted.getUTCHours(),
    minute: shifted.getUTCMinutes(),
  };
}

const pad2 = (n: number) => String(n).padStart(2, "0");

/** Titik ribuan: 1.250 */
export function formatNumber(n: number): string {
  const sign = n < 0 ? "-" : "";
  return sign + String(Math.trunc(Math.abs(n))).replace(/\B(?=(\d{3})+(?!\d))/g, ".");
}

/** Rp25.000; 0 = "Gratis" bila freeLabel tidak dimatikan. */
export function formatRupiah(amount: number, opts: { zeroAsFree?: boolean } = {}): string {
  const { zeroAsFree = true } = opts;
  if (amount === 0 && zeroAsFree) return "Gratis";
  const sign = amount < 0 ? "-" : "";
  return `${sign}Rp${formatNumber(Math.abs(amount))}`;
}

/** 79% */
export function formatPercent(ratio: number, digits = 0): string {
  const value = (ratio * 100).toFixed(digits).replace(".", ",");
  return `${value}%`;
}

/** Sabtu, 24 Oktober 2026 */
export function formatDateLong(value: Date | string | number): string {
  const p = wibParts(value);
  return `${DAYS_LONG[p.weekday]}, ${p.day} ${MONTHS_LONG[p.month]} ${p.year}`;
}

/** 24 Okt 2026 */
export function formatDateShort(value: Date | string | number): string {
  const p = wibParts(value);
  return `${p.day} ${MONTHS_SHORT[p.month]} ${p.year}`;
}

/** 09.12 (tanpa zona) */
export function formatClock(value: Date | string | number): string {
  const p = wibParts(value);
  return `${pad2(p.hour)}.${pad2(p.minute)}`;
}

/** 09.12 WIB */
export function formatTime(value: Date | string | number): string {
  return `${formatClock(value)} WIB`;
}

/** Sab, 24 Okt 2026, 09.00 WIB */
export function formatDateTime(value: Date | string | number): string {
  const p = wibParts(value);
  return `${DAYS_SHORT[p.weekday]}, ${p.day} ${MONTHS_SHORT[p.month]} ${p.year}, ${formatTime(value)}`;
}

/** 09.00 sampai 12.00 WIB */
export function formatTimeRange(
  start: Date | string | number,
  end: Date | string | number,
): string {
  return `${formatClock(start)} sampai ${formatClock(end)} WIB`;
}

/** Blok tanggal sampul: { day: "24", month: "Okt" } */
export function dateBlock(value: Date | string | number): { day: string; month: string } {
  const p = wibParts(value);
  return { day: String(p.day), month: MONTHS_SHORT[p.month] };
}

/** baru saja, 3 menit lalu, 2 jam lalu, kemarin, lalu tanggal pendek. */
export function formatRelative(value: Date | string | number, now: Date = new Date()): string {
  const date = toDate(value);
  const diffSec = Math.round((now.getTime() - date.getTime()) / 1000);
  if (diffSec < 60) return "baru saja";
  const minutes = Math.floor(diffSec / 60);
  if (minutes < 60) return `${minutes} menit lalu`;
  const hours = Math.floor(minutes / 60);
  const today = wibParts(now);
  const then = wibParts(date);
  const sameDay = today.year === then.year && today.month === then.month && today.day === then.day;
  if (hours < 24 && sameDay) return `${hours} jam lalu`;
  const yesterday = wibParts(now.getTime() - 24 * 60 * 60 * 1000);
  if (
    yesterday.year === then.year &&
    yesterday.month === then.month &&
    yesterday.day === then.day
  ) {
    return "kemarin";
  }
  if (hours < 24) return `${hours} jam lalu`;
  return formatDateShort(date);
}

/** Kode tiket dikelompokkan 4-4: 7KQ2 9MXA */
export function groupTicketCode(code: string): string {
  return code
    .replace(/\s+/g, "")
    .toUpperCase()
    .replace(/(.{4})(?=.)/g, "$1 ");
}

/** Nomor VA per 4 digit: 8808 1234 5678 9012 */
export function groupVa(num: string): string {
  return num.replace(/\s+/g, "").replace(/(.{4})(?=.)/g, "$1 ");
}

/**
 * Nilai input datetime-local ("2026-10-24T09:00") ditafsirkan sebagai WIB
 * dan dikirim sebagai ISO dengan offset +07:00.
 */
export function datetimeLocalToIso(local: string): string {
  const m = /^(\d{4}-\d{2}-\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/.exec(local);
  if (!m) throw new Error(`Format datetime-local tidak dikenal: ${local}`);
  return `${m[1]}T${m[2]}:${m[3]}:${m[4] ?? "00"}+07:00`;
}

/** Kebalikan datetimeLocalToIso: waktu apa pun ke nilai input datetime-local WIB. */
export function isoToDatetimeLocal(value: Date | string | number): string {
  const p = wibParts(value);
  return `${p.year}-${pad2(p.month + 1)}-${pad2(p.day)}T${pad2(p.hour)}:${pad2(p.minute)}`;
}

/** Sisa menit (dibulatkan ke atas, minimal 0). */
export function minutesUntil(value: Date | string | number, now: Date = new Date()): number {
  return Math.max(0, Math.ceil((toDate(value).getTime() - now.getTime()) / 60000));
}
