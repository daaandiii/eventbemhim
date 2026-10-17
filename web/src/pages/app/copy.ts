/**
 * Salinan tambahan area peserta arah B yang belum ada di src/copy/id.ts. Sapaan "Anda",
 * tanpa em-dash dan tanpa pemisah titik tengah. Variabel {nama} diisi lewat at().
 */
export const appCopy = {
  "journey.heading": "Perjalanan Anda",
  "journey.next": "Berikutnya: {langkah}",
  "journey.done": "Semua langkah selesai",
  // Tautan kembali ke semua tiket (sebelumnya memakai "Lihat semua event" yang salah tujuan).
  "ticket.seeAll": "Lihat semua tiket",
} as const;

export type AppCopyKey = keyof typeof appCopy;

export function at(key: AppCopyKey, vars?: Record<string, string | number>): string {
  const template: string = appCopy[key];
  if (!vars) return template;
  return template.replace(/\{([A-Za-z_]+)\}/g, (whole, name: string) =>
    name in vars ? String(vars[name]) : whole,
  );
}
