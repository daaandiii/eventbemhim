/**
 * Salinan tambahan komponen bersama arah B yang belum ada di src/copy/id.ts. Sapaan "Anda",
 * tanpa em-dash dan tanpa pemisah titik tengah. Variabel {nama} diisi lewat ct().
 */
export const componentCopy = {
  "card.live": "Sedang berlangsung",
  "card.ended": "Selesai",
  "card.price": "Harga tiket",
  "card.register": "Daftar",
  "card.registerLabel": "Daftar {judul}",
  "card.view": "Lihat detail",
  "card.viewLabel": "Lihat detail {judul}",
  "ticket.date": "Tanggal",
} as const;

export type ComponentCopyKey = keyof typeof componentCopy;

export function ct(key: ComponentCopyKey, vars?: Record<string, string | number>): string {
  const template: string = componentCopy[key];
  if (!vars) return template;
  return template.replace(/\{([A-Za-z_]+)\}/g, (whole, name: string) =>
    name in vars ? String(vars[name]) : whole,
  );
}
