import type { Payment } from "@/api/types";

/**
 * Pelengkap tampilan pembayaran yang hanya ada di respons POST payments / payments/{id}/check
 * (instruksi Tripay, nama kanal) tetapi belum ikut di payment pada GET me/registrations/{id}.
 * Disimpan per payment id di sessionStorage (per tab, bukan data sensitif: langkah bayar umum
 * dan nama kanal). Semua akses dibungkus try/catch; tanpa storage, UI tetap jalan tanpa instruksi.
 */
export type PaymentExtras = {
  instructions?: Payment["instructions"];
  method_name?: string;
};

const key = (paymentId: string) => `ebh-pay-extras:${paymentId}`;

export function rememberPaymentExtras(paymentId: string, extras: PaymentExtras): void {
  const clean: PaymentExtras = {};
  if (Array.isArray(extras.instructions) && extras.instructions.length > 0) {
    clean.instructions = extras.instructions;
  }
  if (extras.method_name) clean.method_name = extras.method_name;
  if (!clean.instructions && !clean.method_name) return;
  try {
    const prev = readPaymentExtras(paymentId);
    sessionStorage.setItem(key(paymentId), JSON.stringify({ ...prev, ...clean }));
  } catch {
    // storage diblokir: abaikan
  }
}

export function readPaymentExtras(paymentId: string): PaymentExtras {
  try {
    const raw = sessionStorage.getItem(key(paymentId));
    return raw ? (JSON.parse(raw) as PaymentExtras) : {};
  } catch {
    return {};
  }
}

/** Instruksi dan nama kanal yang ditampilkan: data payment dulu, lalu simpanan respons POST. */
export function paymentDisplay(payment: Payment): {
  instructions: NonNullable<Payment["instructions"]>;
  methodName: string;
} {
  const extras = readPaymentExtras(payment.id);
  const instructions =
    payment.instructions && payment.instructions.length > 0
      ? payment.instructions
      : (extras.instructions ?? []);
  return { instructions, methodName: payment.method_name ?? extras.method_name ?? payment.method };
}

const ENTITIES: Record<string, string> = {
  "&amp;": "&",
  "&lt;": "<",
  "&gt;": ">",
  "&quot;": '"',
  "&#39;": "'",
  "&nbsp;": " ",
};

/**
 * Langkah Tripay sebagai teks polos (PLAN §7, allow_html=0). Bila server masih mengirim HTML
 * (mis. `<b>BRIVA</b>`), tag dibuang dan entitas dasar didekode; tidak pernah dirender sebagai HTML.
 */
export function plainStep(step: string): string {
  return step
    .replace(/<[^>]*>/g, "")
    .replace(/&(amp|lt|gt|quot|#39|nbsp);/g, (m) => ENTITIES[m] ?? m)
    .replace(/\s+/g, " ")
    .trim();
}
