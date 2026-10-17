// render-docx.mjs: model blok -> DOCX (docx 9.11.0) dengan format PLAN.md §10.8:
// A4 11906x16838 twip; margin kiri 2268, kanan/atas/bawah 1701; TNR size 24 line 360; heading TNR 12 bold hitam
// keepNext/keepLines; H1 rata tengah + pageBreakBefore; judul gambar di bawah, judul tabel di atas; baris tabel
// cantSplit; isi sel spasi 1,0; isi justify dengan indentasi baris pertama 1,25 cm.
import fs from 'node:fs';
import path from 'node:path';
import {
  AlignmentType, BorderStyle, Document, Footer, HeightRule, ImageRun, LevelFormat, LineRuleType, PageNumber, Paragraph,
  ShadingType, Table, TableCell, TableOfContents, TableRow, TextRun, WidthType,
} from 'docx';
import { groupLabel } from './common.mjs';
import { isLabeledItem } from './markdown.mjs';
import { imageSize } from './images.mjs';

export const PAGE = { width: 11906, height: 16838, left: 2268, right: 1701, top: 1701, bottom: 1701 };
export const TEXT_WIDTH_TWIP = PAGE.width - PAGE.left - PAGE.right; // 7937 twip = 14 cm
const FONT = 'Times New Roman';
const CM_TO_PX = 96 / 2.54;

function runsToDocx(runs, base = {}) {
  return runs.map((r) =>
    new TextRun({
      text: r.text,
      italics: !!r.italic || undefined,
      bold: !!r.bold || base.bold || undefined,
      font: r.code ? 'Courier New' : FONT,
      size: r.code ? (base.size ? base.size - 2 : 22) : base.size,
    }),
  );
}

function bodyParagraph(runs) {
  return new Paragraph({ children: runsToDocx(runs), alignment: AlignmentType.JUSTIFIED, indent: { firstLine: 709 } });
}

function caption(runs, { keepNext = false } = {}) {
  return new Paragraph({
    children: runsToDocx(runs),
    alignment: AlignmentType.CENTER,
    keepNext,
    keepLines: true,
    spacing: { line: 260, before: keepNext ? 80 : 40, after: keepNext ? 60 : 120 },
  });
}

function imageParagraph(file, widthCm, { keepNext = true } = {}) {
  const { width, height } = imageSize(file);
  const w = Math.round(widthCm * CM_TO_PX);
  const h = Math.round((w * height) / width);
  return new Paragraph({
    alignment: AlignmentType.CENTER,
    keepNext,
    spacing: { line: 240, before: 60 },
    children: [new ImageRun({ type: /\.jpe?g$/i.test(file) ? 'jpg' : 'png', data: fs.readFileSync(file), transformation: { width: w, height: h } })],
  });
}

function placeholder(text, widthCm, heightCm) {
  return new Table({
    width: { size: Math.round((widthCm / 2.54) * 1440), type: WidthType.DXA },
    alignment: AlignmentType.CENTER,
    rows: [
      new TableRow({
        height: { value: Math.round((heightCm / 2.54) * 1440), rule: HeightRule.EXACT },
        children: [
          new TableCell({
            children: [new Paragraph({ alignment: AlignmentType.CENTER, spacing: { line: 240 }, children: [new TextRun({ text, size: 20, font: FONT })] })],
          }),
        ],
      }),
    ],
  });
}

const cellBorders = {
  top: { style: BorderStyle.SINGLE, size: 4, color: '000000' },
  bottom: { style: BorderStyle.SINGLE, size: 4, color: '000000' },
  left: { style: BorderStyle.SINGLE, size: 4, color: '000000' },
  right: { style: BorderStyle.SINGLE, size: 4, color: '000000' },
};

/**
 * Lebar kolom (twip): setiap kolom minimal selebar token terpanjangnya (agar ID seperti NFR-07 tidak terpotong),
 * sisa lebar dibagi sebanding rata-rata panjang teks sel. Total = lebar teks (14 cm). Dipakai DOCX dan HTML.
 */
export function columnWidths(header, rows, total = TEXT_WIDTH_TWIP, tablePt = 10) {
  const n = header.length;
  const text = (runs) => runs.map((r) => r.text).join('');
  const charTwip = tablePt * 20 * 0.5; // lebar rata-rata satu karakter TNR ~0,5 em
  const pad = 200; // padding sel kiri+kanan dan garis
  const minW = Array.from({ length: n }, (_, i) => {
    const cells = [header[i], ...rows.map((r) => r[i] || [])];
    const longest = Math.max(...cells.flatMap((c) => text(c).split(/\s+/).map((t) => Math.min(t.length, 18))));
    return Math.round(longest * charTwip * 1.05 + pad);
  });
  const avg = Array.from({ length: n }, (_, i) => {
    const vals = [text(header[i]).length, ...rows.map((r) => text(r[i] || []).length)];
    return Math.max(vals.reduce((a, b) => a + b, 0) / vals.length, 1);
  });
  let base = minW.reduce((a, b) => a + b, 0);
  if (base > total) {
    const k = total / base;
    return minW.map((w) => Math.floor(w * k));
  }
  const rest = total - base;
  const sumAvg = avg.reduce((a, b) => a + b, 0);
  const out = minW.map((w, i) => Math.floor(w + (avg[i] / sumAvg) * rest));
  out[n - 1] += total - out.reduce((a, b) => a + b, 0);
  return out;
}

function dataTable(b, tablePt) {
  const widths = columnWidths(b.header, b.rows, TEXT_WIDTH_TWIP, tablePt);
  const size = tablePt * 2;
  const cell = (runs, w, header) =>
    new TableCell({
      width: { size: w, type: WidthType.DXA },
      borders: cellBorders,
      shading: header ? { type: ShadingType.CLEAR, fill: 'E8EEF0', color: 'auto' } : undefined,
      margins: { top: 15, bottom: 15, left: 80, right: 80 },
      children: [new Paragraph({ spacing: { line: 240 }, children: runsToDocx(runs, { size, bold: header }) })],
    });
  const rows = [
    new TableRow({ tableHeader: true, cantSplit: true, children: b.header.map((c, i) => cell(c, widths[i], true)) }),
    ...b.rows.map((r) => new TableRow({ cantSplit: true, children: r.map((c, i) => cell(c, widths[i], false)) })),
  ];
  return new Table({ width: { size: TEXT_WIDTH_TWIP, type: WidthType.DXA }, columnWidths: widths, rows });
}

function gridTable(b, resolve, widthCm, cols = 3) {
  const letters = 'abcdefgh';
  const cells = b.srcs.map((src, i) => {
    const file = resolve(src);
    const content = file && fs.existsSync(file) ? imageParagraph(file, widthCm, { keepNext: false }) : placeholder(`Cuplikan belum tersedia: ${path.basename(src)}`, widthCm, 2.8);
    return new TableCell({
      borders: { top: { style: BorderStyle.NONE, size: 0, color: 'FFFFFF' }, bottom: { style: BorderStyle.NONE, size: 0, color: 'FFFFFF' }, left: { style: BorderStyle.NONE, size: 0, color: 'FFFFFF' }, right: { style: BorderStyle.NONE, size: 0, color: 'FFFFFF' } },
      children: [content, new Paragraph({ alignment: AlignmentType.CENTER, spacing: { line: 240, after: 80 }, children: [new TextRun({ text: `(${letters[i]})`, size: 20, font: FONT })] })],
    });
  });
  const rows = [];
  for (let i = 0; i < cells.length; i += cols) {
    const rowCells = cells.slice(i, i + cols);
    while (rowCells.length < cols) rowCells.push(new TableCell({ children: [new Paragraph('')] }));
    rows.push(new TableRow({ cantSplit: true, children: rowCells }));
  }
  const colW = Math.floor(TEXT_WIDTH_TWIP / cols);
  return new Table({ width: { size: TEXT_WIDTH_TWIP, type: WidthType.DXA }, columnWidths: Array(cols).fill(colW), rows });
}

export function blocksToDocx(blocks, { resolve = (p) => p, tablePt = 10, figureWidthCm = 14, gridWidthCm = 4.5, gridCols = 3 } = {}) {
  const out = [];
  for (const b of blocks) {
    switch (b.type) {
      case 'heading':
        out.push(new Paragraph({ heading: `Heading${b.level}`, children: runsToDocx(b.runs) }));
        break;
      case 'paragraph':
        out.push(bodyParagraph(b.runs));
        break;
      case 'bibentry':
        out.push(new Paragraph({ children: runsToDocx(b.runs), indent: { left: 567, hanging: 567 }, spacing: { line: 240, after: 80 } }));
        break;
      case 'list': {
        const labeled = b.items.every(isLabeledItem);
        for (const it of b.items) {
          out.push(
            labeled
              ? new Paragraph({ children: runsToDocx(it), alignment: AlignmentType.JUSTIFIED, indent: { left: 709, hanging: 709 } })
              : new Paragraph({ children: runsToDocx(it), alignment: AlignmentType.JUSTIFIED, numbering: { reference: 'butir', level: 0 } }),
          );
        }
        break;
      }
      case 'table':
        if (b.caption) out.push(caption(b.caption, { keepNext: true }));
        out.push(dataTable(b, tablePt));
        out.push(new Paragraph({ spacing: { before: 0, after: 0, line: 120, lineRule: LineRuleType.EXACT }, children: [] }));
        break;
      case 'figure': {
        const file = resolve(b.src);
        if (file && fs.existsSync(file)) out.push(imageParagraph(file, figureWidthCm));
        else out.push(placeholder(`Gambar belum tersedia: ${path.basename(b.src)}`, figureWidthCm, 8));
        out.push(caption(b.caption));
        break;
      }
      case 'grid':
        out.push(gridTable(b, resolve, gridWidthCm, gridCols));
        out.push(caption(b.caption));
        break;
      default:
        break;
    }
  }
  return out;
}

function headingStyle(level) {
  return {
    run: { font: FONT, size: 24, bold: true, color: '000000', italics: false },
    paragraph: {
      alignment: level === 1 ? AlignmentType.CENTER : AlignmentType.LEFT,
      keepNext: true,
      keepLines: true,
      pageBreakBefore: level === 1 ? true : undefined,
      spacing: { line: 360, before: level === 1 ? 0 : 200, after: level === 1 ? 360 : 0 },
    },
  };
}

export function coverParagraphs(identity, { logo } = {}) {
  const k = identity.kelompok || {};
  const inst = identity.institusi || {};
  const c = (text, opts = {}) => new Paragraph({ alignment: AlignmentType.CENTER, spacing: { line: 360, before: opts.before || 0, after: opts.after || 0 }, children: [new TextRun({ text, bold: opts.bold, size: opts.size || 24, font: FONT })] });
  const out = [
    c('TUGAS KELOMPOK', { bold: true, size: 28 }),
    c((identity.mata_kuliah || '').toUpperCase(), { bold: true, size: 28 }),
    c(`Studi Kasus: ${k.studi_kasus || ''}`, { bold: true, size: 28, before: 360, after: 120 }),
  ];
  if (logo && fs.existsSync(logo)) out.push(imageParagraph(logo, 4.5, { keepNext: false }));
  out.push(c('Disusun oleh:', { before: 240 }));
  out.push(c(groupLabel(identity), { bold: true }));
  const rows = [['Nama', 'NPM'], ...(identity.anggota || []).map((a) => [a.nama, a.npm])].map(
    (r, i) =>
      new TableRow({
        children: r.map(
          (t) =>
            new TableCell({
              borders: { top: { style: BorderStyle.NONE, size: 0, color: 'FFFFFF' }, bottom: { style: BorderStyle.NONE, size: 0, color: 'FFFFFF' }, left: { style: BorderStyle.NONE, size: 0, color: 'FFFFFF' }, right: { style: BorderStyle.NONE, size: 0, color: 'FFFFFF' } },
              width: { size: 3000, type: WidthType.DXA },
              children: [new Paragraph({ spacing: { line: 300 }, children: [new TextRun({ text: String(t), bold: i === 0, font: FONT, size: 24 })] })],
            }),
        ),
      }),
  );
  out.push(new Table({ alignment: AlignmentType.CENTER, width: { size: 6000, type: WidthType.DXA }, columnWidths: [3600, 2400], rows }));
  out.push(c(`Dosen Pengampu: ${identity.dosen || ''}`, { before: 240 }));
  out.push(c(`PROGRAM STUDI ${(inst.prodi || '').toUpperCase()}`, { bold: true, before: 360 }));
  out.push(c((inst.fakultas || '').toUpperCase(), { bold: true }));
  out.push(c(inst.kampus || '', { bold: true }));
  out.push(c(inst.tahun_akademik || '', { bold: true }));
  out.push(c(`Tanggal: ${identity.tanggal || ''}`, { before: 240 }));
  return out;
}

export function buildDocument({ identity, sections, logo, resolve, tablePt = 11, pageNumbers, title }) {
  const footer = new Footer({
    children: [new Paragraph({ alignment: AlignmentType.CENTER, children: [new TextRun({ children: [PageNumber.CURRENT], font: FONT, size: 24 })] })],
  });
  const pageProps = {
    page: {
      size: { width: PAGE.width, height: PAGE.height },
      margin: { top: PAGE.top, right: PAGE.right, bottom: PAGE.bottom, left: PAGE.left, header: 709, footer: 709 },
    },
  };
  const body = [];
  for (const s of sections) body.push(...blocksToDocx(s.blocks, { resolve, tablePt }));
  return new Document({
    title: title || 'Laporan',
    creator: `Kelompok ${identity?.kelompok?.nomor ?? ''}`,
    pageNumbers,
    styles: {
      default: {
        document: { run: { font: FONT, size: 24 }, paragraph: { spacing: { line: 360, before: 0, after: 0 } } },
        heading1: headingStyle(1),
        heading2: headingStyle(2),
        heading3: headingStyle(3),
        heading4: headingStyle(4),
        heading5: headingStyle(5),
        heading6: headingStyle(6),
      },
    },
    numbering: {
      config: [
        {
          reference: 'butir',
          levels: [{ level: 0, format: LevelFormat.BULLET, text: '•', alignment: AlignmentType.LEFT, style: { paragraph: { indent: { left: 709, hanging: 357 } } } }],
        },
      ],
    },
    sections: [
      { properties: pageProps, children: coverParagraphs(identity, { logo }) },
      {
        properties: pageProps,
        footers: { default: footer },
        children: [
          new Paragraph({ alignment: AlignmentType.CENTER, spacing: { after: 360 }, children: [new TextRun({ text: 'DAFTAR ISI', bold: true, font: FONT, size: 24 })] }),
          new TableOfContents('Daftar Isi', { hyperlink: true, headingStyleRange: '1-2' }),
          ...body,
        ],
      },
    ],
  });
}
