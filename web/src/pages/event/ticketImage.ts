/**
 * Gambar tiket PNG (BL-54) dibuat sepenuhnya di perangkat lewat canvas: judul event, tanggal dan
 * jam WIB, lokasi, nama peserta, QR dari kode yang sama dengan layar, dan kode pendek. Tidak ada
 * permintaan jaringan; kode tiket tidak pernah masuk URL atau log (unduhan memakai blob: URL yang
 * langsung dicabut). Dimuat lazy saat tombol "Simpan tiket" ditekan.
 */

export type TicketImageInput = {
  eventTitle: string;
  dateText: string;
  timeText: string;
  venue?: string | null;
  holderName: string;
  orgName?: string | null;
  shortCodeGrouped?: string | null;
  /** Canvas QR (QRCodeCanvas) yang sudah digambar dari kode tiket. */
  qr: HTMLCanvasElement;
  labels: {
    brand: string;
    date: string;
    venue: string;
    holder: string;
    code: string;
    footer: string;
  };
};

const W = 1080;
const PAD = 72;
const INK = "#0F2A22";
const TEAL = "#0A6370";
const MUTED = "#4D625C";
const LINE = "#D5E3E0";
const LIME = "#D4F06A";
const SANS = '"Plus Jakarta Sans", ui-sans-serif, system-ui, sans-serif';
const DISPLAY = '"Bricolage Grotesque", "Plus Jakarta Sans", ui-sans-serif, system-ui, sans-serif';
const MONO = '"JetBrains Mono", ui-monospace, Menlo, Consolas, monospace';

/** Pecah teks menjadi baris selebar maxWidth; baris terakhir diberi elipsis bila melebihi maxLines. */
export function wrapText(
  measure: (s: string) => number,
  text: string,
  maxWidth: number,
  maxLines: number,
): string[] {
  const words = text.trim().split(/\s+/).filter(Boolean);
  const lines: string[] = [];
  let current = "";
  for (const word of words) {
    const next = current ? `${current} ${word}` : word;
    if (measure(next) <= maxWidth || !current) {
      current = next;
    } else {
      lines.push(current);
      current = word;
    }
  }
  if (current) lines.push(current);
  if (lines.length <= maxLines) return lines;
  const kept = lines.slice(0, maxLines);
  let last = `${kept[maxLines - 1]}…`;
  while (last.length > 1 && measure(last) > maxWidth) last = `${last.slice(0, -2)}…`;
  kept[maxLines - 1] = last;
  return kept;
}

function roundRect(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r: number,
) {
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + w, y, x + w, y + h, r);
  ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r);
  ctx.arcTo(x, y, x + w, y, r);
  ctx.closePath();
}

/** Gambar tiket ke canvas baru dan kembalikan PNG. Melempar galat bila canvas tidak tersedia. */
export async function renderTicketPng(input: TicketImageInput): Promise<Blob> {
  // Font halaman (fontsource) dipakai bila sudah termuat; selain itu jatuh ke font sistem.
  try {
    await document.fonts?.ready;
  } catch {
    // abaikan: font sistem tetap terbaca
  }
  const canvas = document.createElement("canvas");
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("canvas-unavailable");
  const inner = W - PAD * 2;

  // Ukur dulu agar tinggi kanvas pas dengan isi.
  ctx.font = `800 60px ${DISPLAY}`;
  const titleLines = wrapText((s) => ctx.measureText(s).width, input.eventTitle, inner, 3);
  ctx.font = `700 36px ${SANS}`;
  const venueLines = input.venue
    ? wrapText((s) => ctx.measureText(s).width, input.venue, inner, 2)
    : [];
  const holderLines = wrapText((s) => ctx.measureText(s).width, input.holderName, inner, 2);

  const headerH = 150 + titleLines.length * 70 + 40;
  const rowH = (lines: number) => 40 + lines * 46 + 28;
  const detailsH =
    rowH(1) + (venueLines.length ? rowH(venueLines.length) : 0) + rowH(holderLines.length);
  const qrSize = 620;
  const codeH = input.shortCodeGrouped ? 130 : 0;
  const height = headerH + 48 + detailsH + 40 + qrSize + 40 + codeH + 120;

  canvas.width = W;
  canvas.height = height;

  ctx.fillStyle = "#FFFFFF";
  ctx.fillRect(0, 0, W, height);

  // Kepala teal: merek (lime di atas teal, bukan di latar terang), penyelenggara, judul.
  ctx.fillStyle = TEAL;
  ctx.fillRect(0, 0, W, headerH);
  ctx.textBaseline = "alphabetic";
  ctx.fillStyle = LIME;
  ctx.font = `800 34px ${DISPLAY}`;
  ctx.fillText(input.labels.brand, PAD, 96);
  if (input.orgName) {
    ctx.fillStyle = "#FFFFFF";
    ctx.font = `600 28px ${SANS}`;
    ctx.textAlign = "right";
    ctx.fillText(input.orgName, W - PAD, 96, inner / 2);
    ctx.textAlign = "left";
  }
  ctx.fillStyle = "#FFFFFF";
  ctx.font = `800 60px ${DISPLAY}`;
  titleLines.forEach((line, i) => {
    ctx.fillText(line, PAD, 190 + i * 70);
  });

  // Rincian.
  let y = headerH + 48;
  const row = (label: string, lines: string[]) => {
    ctx.fillStyle = MUTED;
    ctx.font = `600 28px ${SANS}`;
    ctx.fillText(label, PAD, y + 30);
    ctx.fillStyle = INK;
    ctx.font = `700 36px ${SANS}`;
    lines.forEach((line, i) => {
      ctx.fillText(line, PAD, y + 40 + 40 + i * 46);
    });
    y += rowH(lines.length);
  };
  row(input.labels.date, [`${input.dateText}, ${input.timeText}`]);
  if (venueLines.length) row(input.labels.venue, venueLines);
  row(input.labels.holder, holderLines);

  // Garis perforasi.
  ctx.strokeStyle = LINE;
  ctx.lineWidth = 4;
  ctx.setLineDash([18, 14]);
  ctx.beginPath();
  ctx.moveTo(PAD, y + 12);
  ctx.lineTo(W - PAD, y + 12);
  ctx.stroke();
  ctx.setLineDash([]);
  y += 40;

  // QR: piksel tajam (tanpa smoothing), bingkai sudut teal di luar zona tenang.
  const qx = (W - qrSize) / 2;
  ctx.fillStyle = "#FFFFFF";
  ctx.fillRect(qx, y, qrSize, qrSize);
  ctx.imageSmoothingEnabled = false;
  ctx.drawImage(input.qr, qx, y, qrSize, qrSize);
  ctx.imageSmoothingEnabled = true;
  ctx.strokeStyle = TEAL;
  ctx.lineWidth = 8;
  const c = 64;
  const o = 14;
  const corners: [number, number, number, number][] = [
    [qx - o, y - o, 1, 1],
    [qx + qrSize + o, y - o, -1, 1],
    [qx - o, y + qrSize + o, 1, -1],
    [qx + qrSize + o, y + qrSize + o, -1, -1],
  ];
  for (const [cx, cy, dx, dy] of corners) {
    ctx.beginPath();
    ctx.moveTo(cx, cy + dy * c);
    ctx.lineTo(cx, cy);
    ctx.lineTo(cx + dx * c, cy);
    ctx.stroke();
  }
  y += qrSize + 40;

  ctx.textAlign = "center";
  if (input.shortCodeGrouped) {
    ctx.fillStyle = MUTED;
    ctx.font = `600 28px ${SANS}`;
    ctx.fillText(input.labels.code, W / 2, y + 30);
    ctx.fillStyle = INK;
    ctx.font = `700 60px ${MONO}`;
    ctx.fillText(input.shortCodeGrouped, W / 2, y + 100);
    y += codeH;
  }
  ctx.fillStyle = MUTED;
  ctx.font = `500 28px ${SANS}`;
  ctx.fillText(input.labels.footer, W / 2, y + 50, inner);
  ctx.textAlign = "left";

  // Bingkai tipis agar tepi tiket terlihat di galeri berlatar putih.
  ctx.strokeStyle = LINE;
  ctx.lineWidth = 6;
  roundRect(ctx, 3, 3, W - 6, height - 6, 36);
  ctx.stroke();

  return new Promise<Blob>((resolve, reject) => {
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error("png-failed"))), "image/png");
  });
}

/** Unduh blob sebagai berkas lewat <a download>; blob: URL dicabut setelah klik. */
export function downloadBlob(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.rel = "noopener";
  a.style.display = "none";
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

/** Nama berkas aman: tiket-<slug>.png (slug dibersihkan dari karakter selain a-z0-9-). */
export function ticketFilename(slug: string): string {
  const clean = slug
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return `tiket-${clean || "event"}.png`;
}
