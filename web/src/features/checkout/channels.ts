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
  const inRange = channels.filter(
    (c) =>
      (c.minimum_amount_idr == null || amount >= c.minimum_amount_idr) &&
      (c.maximum_amount_idr == null || amount <= c.maximum_amount_idr),
  );
  return ORDER.map((key) => ({
    key,
    items: inRange.filter((c) => channelGroup(c) === key),
  })).filter((g) => g.items.length > 0);
}

/** Estimasi biaya peserta: pakai fee_customer_idr dari server bila ada. */
export function channelFee(channel: PaymentChannel, amount: number): number {
  if (typeof channel.fee_customer_idr === "number") return channel.fee_customer_idr;
  return Math.ceil(channel.fee_flat_idr + (amount * channel.fee_percent) / 100);
}
