import type { PaymentChannel } from "@/api/types";

/**
 * Pilihan kanal checkout (PLAN §7): server sudah memotong allowlist ∩ aktif ∩ rentang min/max;
 * klien menyembunyikan kanal retail (biaya kasir Rp3.000) dan mengurutkan QRIS, VA, e-wallet.
 */

export type ChannelGroupKey = "qris" | "va" | "ewallet";

export function channelGroup(
  channel: Pick<PaymentChannel, "group" | "code">,
): ChannelGroupKey | null {
  const g = channel.group.toLowerCase();
  if (g.includes("qris") || channel.code.startsWith("QRIS")) return "qris";
  if (g.includes("virtual")) return "va";
  if (g.includes("wallet")) return "ewallet";
  return null; // Convenience Store / retail dan grup lain disembunyikan
}

const ORDER: ChannelGroupKey[] = ["qris", "va", "ewallet"];

export function groupChannels(
  channels: PaymentChannel[],
  amount: number,
): { key: ChannelGroupKey; items: PaymentChannel[] }[] {
  const inRange = channels.filter((c) => {
    const legacy = c as PaymentChannel & LegacyChannel;
    const min = num(c.minimum_amount_idr) ?? (num(legacy.min_amount) || undefined);
    const max = num(c.maximum_amount_idr) ?? (num(legacy.max_amount) || undefined);
    return (min === undefined || amount >= min) && (max === undefined || amount <= max);
  });
  return ORDER.map((key) => ({
    key,
    items: inRange.filter((c) => channelGroup(c) === key),
  })).filter((g) => g.items.length > 0);
}

/** Bentuk lama respons kanal (sebelum channel_view backend): fee_flat, min_amount, max_amount. */
type LegacyChannel = { fee_flat?: number; min_amount?: number; max_amount?: number };

function num(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}

/** Estimasi biaya peserta: pakai fee_customer_idr dari server bila ada. */
export function channelFee(channel: PaymentChannel, amount: number): number {
  if (typeof channel.fee_customer_idr === "number") return channel.fee_customer_idr;
  const legacy = channel as PaymentChannel & LegacyChannel;
  const flat = num(channel.fee_flat_idr) ?? num(legacy.fee_flat) ?? 0;
  const percent = num(channel.fee_percent) ?? 0;
  return Math.ceil(flat + (amount * percent) / 100);
}
