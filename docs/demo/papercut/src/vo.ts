// Waktu narasi per bagian dari vo.json (ditulis tools/plan_vo.py dari take terpilih + ASR).
// Semua cue adegan diturunkan dari sini, jadi ganti take = adegan ikut bergeser.
import VO from './vo.json';

export const FPS = 30;
type Word = {w: string; s: number; e: number};
type Line = {id: string; at: number; dur: number; text: string; words: Word[]};
type Part = {dur: number; lines: Line[]};
const PARTS = (VO as {parts: Record<string, Part>}).parts;

export const partFrames = (part: string) => Math.round(PARTS[part].dur * FPS);
const line = (part: string, id: string) => {
  const l = PARTS[part].lines.find((x) => x.id === id);
  if (!l) throw new Error(`vo: baris ${id} tidak ada di ${part}`);
  return l;
};
const norm = (s: string) => s.toLowerCase().replace(/[^a-z0-9]/g, '');

// Frame saat kata `word` (teks lisan, awalan cukup) pada baris `id` mulai diucapkan.
// Tidak ketemu: perkiraan proporsional dari posisi kata di teks layar, agar render tidak gagal.
export const cue = (part: string, id: string, word?: string, n = 0) => {
  const l = line(part, id);
  if (!word) return Math.round(l.at * FPS);
  // `word` boleh berisi alternatif "gateway|getwei" (ASR bisa menulis ejaan lisan atau istilah asli)
  const alts = word.split('|').map(norm);
  const hit = (s: string) => alts.some((a) => norm(s).startsWith(a));
  const hits = l.words.filter((x) => hit(x.w));
  if (hits[n]) return Math.round((l.at + hits[n].s) * FPS);
  const words = l.text.split(/\s+/);
  const i = words.findIndex(hit);
  if (i < 0) throw new Error(`vo: kata "${word}" tidak ada di ${id} (ASR maupun teks)`);
  return Math.round((l.at + (l.dur * i) / words.length) * FPS);
};
export const lineEnd = (part: string, id: string) => {
  const l = line(part, id);
  return Math.round((l.at + l.dur) * FPS);
};
