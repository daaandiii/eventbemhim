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
 * Placeholder `{{pay_code}}` (bentuk endpoint payment/instruction Tripay) diisi kode bayar bila ada.
 */
export function plainStep(step: string, payCode?: string | null): string {
  const text = step
    .replace(/<[^>]*>/g, "")
    .replace(/&(amp|lt|gt|quot|#39|nbsp);/g, (m) => ENTITIES[m] ?? m)
    .replace(/\s+/g, " ")
    .trim();
  return payCode ? text.replace(/\{\{\s*pay_code\s*\}\}/g, payCode) : text;
}

export type InstructionView = {
  key: string;
  title: string;
  steps: { key: string; text: string }[];
};

/**
 * Instruksi siap tampil untuk semua kanal (VA, gerai ritel, dan lainnya): teks polos, kode bayar
 * terisi, dan kunci React unik walau judul atau langkah berulang (mis. "Klik Lanjut" muncul
 * beberapa kali di langkah BRImo), agar tidak ada langkah yang hilang atau tertukar saat render.
 */
export function instructionView(
  instructions: NonNullable<Payment["instructions"]>,
  payCode?: string | null,
): InstructionView[] {
  const titleKeys = uniqueKeys(instructions.map((ins) => ins.title));
  return instructions.map((ins, i) => {
    const steps = Array.isArray(ins.steps) ? ins.steps : [];
    const stepKeys = uniqueKeys(steps);
    return {
      key: titleKeys[i],
      title: plainStep(ins.title, payCode),
      steps: steps.map((step, j) => ({ key: stepKeys[j], text: plainStep(step, payCode) })),
    };
  });
}

/** Teks apa adanya sebagai kunci; kemunculan ke-n berikutnya diberi akhiran #n. */
function uniqueKeys(texts: readonly string[]): string[] {
  const seen = new Map<string, number>();
  return texts.map((text) => {
    const n = (seen.get(text) ?? 0) + 1;
    seen.set(text, n);
    return n === 1 ? text : `${text}#${n}`;
  });
}
