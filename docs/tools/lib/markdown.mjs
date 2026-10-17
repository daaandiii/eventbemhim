// markdown.mjs: ubah naskah Markdown laporan menjadi model blok netral (dipakai renderer DOCX dan HTML).
// Konvensi naskah:
//   <!-- GAMBAR G3.1: docs/diagrams/png/G3.1.png -->  + paragraf "Gambar 3.1 ..." = gambar dengan judul di bawah
//   <!-- GAMBAR GRID: img/a.png | img/b.png -->        + paragraf "Gambar 4.2 ..." = kisi cuplikan (a), (b), ...
//   paragraf "Tabel X.Y ..." tepat sebelum tabel       = judul tabel di atas tabel
import path from 'node:path';
import { Lexer } from 'marked';
import { REPO, LAPORAN } from './common.mjs';

/** Token inline marked -> run { text, italic, bold, code }. */
export function inlineRuns(tokens, style = {}) {
  const out = [];
  for (const t of tokens || []) {
    switch (t.type) {
      case 'text':
        if (t.tokens && t.tokens.length) out.push(...inlineRuns(t.tokens, style));
        else out.push({ text: decode(t.text), ...style });
        break;
      case 'escape':
        out.push({ text: decode(t.text), ...style });
        break;
      case 'em':
        out.push(...inlineRuns(t.tokens, { ...style, italic: true }));
        break;
      case 'strong':
        out.push(...inlineRuns(t.tokens, { ...style, bold: true }));
        break;
      case 'codespan':
        out.push({ text: decode(t.text), ...style, code: true });
        break;
      case 'link':
        out.push(...inlineRuns(t.tokens, { ...style, link: t.href }));
        break;
      case 'br':
        out.push({ text: '\n', ...style });
        break;
      case 'del':
        out.push(...inlineRuns(t.tokens, style));
        break;
      case 'html':
        break;
      default:
        out.push({ text: decode(t.raw || ''), ...style });
    }
  }
  return mergeRuns(out);
}

function decode(s) {
  return String(s)
    .replace(/&amp;/g, '&')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'");
}

function mergeRuns(runs) {
  const out = [];
  for (const r of runs) {
    const prev = out[out.length - 1];
    if (prev && prev.italic === r.italic && prev.bold === r.bold && prev.code === r.code && prev.link === r.link) prev.text += r.text;
    else out.push({ ...r });
  }
  return out;
}

export function runsText(runs) {
  return runs.map((r) => r.text).join('');
}

function inlineFromText(text) {
  const toks = Lexer.lexInline(text);
  return inlineRuns(toks);
}

function resolveImage(p) {
  if (p.startsWith('docs/')) return path.join(REPO, p);
  return path.join(LAPORAN, p);
}

/** Markdown (sudah disubstitusi) -> daftar blok. */
export function toBlocks(md) {
  const tokens = new Lexer({ gfm: true }).lex(md);
  const blocks = [];
  let pendingFigure = null;
  let pendingTableCaption = null;
  for (const t of tokens) {
    if (t.type === 'space') continue;
    if (t.type === 'html') {
      const fig = t.raw.match(/<!--\s*GAMBAR\s+([^:]+):\s*([\s\S]+?)\s*-->/);
      if (fig) {
        const code = fig[1].trim();
        if (code === 'GRID') pendingFigure = { type: 'grid', srcs: fig[2].split('|').map((s) => resolveImage(s.trim())) };
        else pendingFigure = { type: 'figure', code, src: resolveImage(fig[2].trim()) };
      }
      continue;
    }
    if (t.type === 'heading') {
      blocks.push({ type: 'heading', level: t.depth, runs: inlineRuns(t.tokens), text: runsText(inlineRuns(t.tokens)) });
      continue;
    }
    if (t.type === 'paragraph') {
      const runs = inlineRuns(t.tokens);
      const text = runsText(runs);
      if (pendingFigure && /^Gambar\s+[0-9L]/.test(text)) {
        blocks.push({ ...pendingFigure, caption: runs, captionText: text });
        pendingFigure = null;
        continue;
      }
      if (/^Tabel\s+\d+\.\d+\s/.test(text)) {
        pendingTableCaption = runs;
        continue;
      }
      blocks.push({ type: 'paragraph', runs });
      continue;
    }
    if (t.type === 'table') {
      const header = t.header.map((c) => inlineRuns(c.tokens));
      const rows = t.rows.map((r) => r.map((c) => inlineRuns(c.tokens)));
      blocks.push({ type: 'table', caption: pendingTableCaption, header, rows });
      pendingTableCaption = null;
      continue;
    }
    if (t.type === 'list') {
      const items = t.items.map((it) => {
        const inner = it.tokens.flatMap((x) => (x.type === 'text' || x.type === 'paragraph' ? x.tokens || [] : []));
        return inlineRuns(inner.length ? inner : Lexer.lexInline(it.text));
      });
      blocks.push({ type: 'list', ordered: t.ordered, items });
      continue;
    }
    if (t.type === 'code') {
      blocks.push({ type: 'paragraph', runs: [{ text: t.text, code: true }] });
      continue;
    }
    if (t.type === 'hr') continue;
    // blok lain (blockquote, dll.) diperlakukan sebagai paragraf teks
    blocks.push({ type: 'paragraph', runs: inlineFromText(t.raw.trim()) });
  }
  if (pendingTableCaption) throw new Error(`Judul tabel tanpa tabel: ${runsText(pendingTableCaption)}`);
  if (pendingFigure) throw new Error('Penanda GAMBAR tanpa paragraf judul "Gambar ..."');
  return blocks;
}

/** Label item daftar yang sudah berlabel ID (T1., K1 (T1).) tidak diberi butir. */
export function isLabeledItem(runs) {
  return /^(T\d|K\d)[.\s(]/.test(runsText(runs));
}
