import type { PaymentChannel } from "@/api/types";

/**
 * Pilihan kanal checkout (PLAN §7). Server memotong allowlist ∩ aktif ∩ rentang min/max; sejak
 * PAYMENT_CHANNELS_ALLOWLIST=* daftar mengikuti kanal aktif di dasbor Tripay. Klien tidak
 * menyembunyikan kanal karena grupnya: semua dikelompokkan lalu diurutkan QRIS, Virtual Account,
 * E-wallet, Gerai ritel, dan kanal bergrup tak dikenal ("Lainnya") paling akhir.
 */

export type ChannelGroupKey = "qris" | "va" | "ewallet" | "retail" | "other";

/** Urutan grup di pemilih kanal (DECISIONS 17-10: gerai ritel sesudah QRIS, VA, e-wallet). */
export const CHANNEL_GROUP_ORDER: readonly ChannelGroupKey[] = [
  "qris",
  "va",
  "ewallet",
  "retail",
  "other",
];

/**
 * group_key per kanal (qris | va | ewallet | retail | other) kini ada di schema.d.ts sebagai enum.
 * Tipe lokal sengaja melonggarkannya ke string agar respons lama (tanpa group_key) maupun nilai
 * tak dikenal tetap diterima; payment_mode di daftar kanal tidak dibaca di sini.
 */
export type CheckoutChannel = Omit<PaymentChannel, "group_key"> & { group_key?: string | null };

type GroupFields = Pick<CheckoutChannel, "code" | "group" | "group_key">;

/** Gerai ritel yang dikenal walau nama grup Tripay berubah (sama dengan backend). */
const RETAIL_CODES = new Set(["ALFAMART", "ALFAMIDI", "INDOMARET"]);

/** E-wallet yang dibayar lewat aplikasi mitra (sama dengan redirectChannels backend). */
const EWALLET_CODES = new Set(["DANA", "SHOPEEPAY", "OVO", "LINKAJA"]);

function isGroupKey(value: string | undefined): value is ChannelGroupKey {
  return value !== undefined && (CHANNEL_GROUP_ORDER as readonly string[]).includes(value);
}

/**
 * Grup kanal. group_key dari server dipakai bila nilainya dikenal; selain itu diturunkan dari teks
 * group Tripay dan kode kanal dengan aturan yang sama dengan backend: kode QRIS* selalu qris walau
 * Tripay memasukkannya ke E-Wallet, dan "Convenience Store" atau ALFAMART, ALFAMIDI, INDOMARET
 * menjadi retail. Grup lain menjadi "other" (tampil di "Lainnya"), tidak disembunyikan.
 */
export function channelGroup(channel: GroupFields): ChannelGroupKey {
  const key = typeof channel.group_key === "string" ? channel.group_key.toLowerCase() : undefined;
  if (isGroupKey(key)) return key;
  const code = channel.code.toUpperCase();
  const group = (channel.group ?? "").toLowerCase();
  if (code.startsWith("QRIS") || group.includes("qris")) return "qris";
  if (group.includes("virtual")) return "va";
  if (group.includes("wallet")) return "ewallet";
  if (RETAIL_CODES.has(code) || /convenience|retail|store/.test(group)) return "retail";
  return "other";
}

/**
 * Grup metode sebuah pembayaran. Payment hanya membawa kode kanal, jadi pakai kanal yang sama di
 * daftar kanal bila tersedia (cache pemilih), selain itu turunkan dari kode Tripay saja.
 */
export function methodGroup(method: string, channels?: readonly GroupFields[]): ChannelGroupKey {
  const channel = channels?.find((c) => c.code === method);
  if (channel) return channelGroup(channel);
  const code = method.toUpperCase();
  if (code.startsWith("QRIS")) return "qris";
  if (RETAIL_CODES.has(code)) return "retail";
  if (EWALLET_CODES.has(code)) return "ewallet";
  if (code.endsWith("VA")) return "va";
  return "other";
}

/** Kanal dalam rentang nominal, dikelompokkan sesuai CHANNEL_GROUP_ORDER; grup kosong dibuang. */
export function groupChannels<C extends CheckoutChannel>(
  channels: readonly C[],
  amount: number,
): { key: ChannelGroupKey; items: C[] }[] {
  const inRange = channels.filter((c) => {
    const legacy = c as C & LegacyChannel;
    const min = num(c.minimum_amount_idr) ?? (num(legacy.min_amount) || undefined);
    const max = num(c.maximum_amount_idr) ?? (num(legacy.max_amount) || undefined);
    return (min === undefined || amount >= min) && (max === undefined || amount <= max);
  });
  return CHANNEL_GROUP_ORDER.map((key) => ({
    key,
    items: inRange.filter((c) => channelGroup(c) === key),
  })).filter((g) => g.items.length > 0);
}

/** Bentuk lama respons kanal (sebelum channel_view backend): fee_flat, min_amount, max_amount. */
type LegacyChannel = { fee_flat?: number; min_amount?: number; max_amount?: number };

function num(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}

/** Estimasi biaya peserta: pakai fee_customer_idr dari server bila ada (sama untuk semua grup). */
export function channelFee(channel: CheckoutChannel, amount: number): number {
  if (typeof channel.fee_customer_idr === "number") return channel.fee_customer_idr;
  const legacy = channel as CheckoutChannel & LegacyChannel;
  const flat = num(channel.fee_flat_idr) ?? num(legacy.fee_flat) ?? 0;
  const percent = num(channel.fee_percent) ?? 0;
  return Math.ceil(flat + (amount * percent) / 100);
}
