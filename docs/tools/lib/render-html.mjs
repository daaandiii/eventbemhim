// render-html.mjs: model blok -> HTML cetak A4 (margin kiri 4 cm, kanan/atas/bawah 3 cm, TNR 12, spasi 1,5).
// Spasi 1,5 meniru Word: 1,5 x tinggi baris tunggal TNR (1,15 em) = 20,7 pt, agar jumlah halaman PDF
// mendekati hasil Word.
import fs from 'node:fs';
import path from 'node:path';
import { groupLabel } from './common.mjs';
import { isLabeledItem, runsText } from './markdown.mjs';
import { columnWidths } from './render-docx.mjs';

export const LAYOUT = {
  bodyPt: 12,
  tablePt: 10,
  lineBody: '20.7pt',
  lineTable: '1.15',
  figureWidthCm: 14,
  gridWidthCm: 4.5,
  gridCols: 3,
};

const escHtml = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

export function runsToHtml(runs) {
  return runs
    .map((r) => {
      let h = escHtml(r.text).replace(/\n/g, '<br>');
      if (r.code) h = `<code>${h}</code>`;
      if (r.italic) h = `<em>${h}</em>`;
      if (r.bold) h = `<strong>${h}</strong>`;
      return h;
    })
    .join('');
}

const CSS = `
@page { size: A4; margin: 3cm 3cm 3cm 4cm;
  @bottom-center { content: counter(page); font-family: "Times New Roman", Times, serif; font-size: 12pt; } }
@page :first { @bottom-center { content: none; } }
html { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
body { margin: 0; font-family: "Times New Roman", Times, serif; font-size: ${LAYOUT.bodyPt}pt; line-height: ${LAYOUT.lineBody}; color: #000; }
p { margin: 0; text-align: justify; text-indent: 1.25cm; orphans: 2; widows: 2; hyphens: manual; }
h1, h2, h3, h4 { font-size: 12pt; font-weight: bold; color: #000; break-after: avoid; break-inside: avoid; margin: 0; }
h1 { text-align: center; break-before: page; margin-bottom: 20.7pt; }
h2 { margin-top: 10pt; }
h3 { margin-top: 6pt; }
code { font-family: "Courier New", Courier, monospace; font-size: 0.9em; }
em code { font-style: normal; }
.cover { text-align: center; break-after: page; line-height: 1.5; }
.cover p { text-align: center; text-indent: 0; }
.cover .t1 { font-weight: bold; font-size: 14pt; margin-top: 0; }
.cover .judul { font-weight: bold; font-size: 14pt; margin: 18pt 0 6pt; }
.cover img.logo { width: 4.5cm; margin: 18pt 0; }
.cover table.anggota { margin: 6pt auto 12pt; border-collapse: collapse; font-size: 12pt; line-height: 1.5; }
.cover table.anggota td { padding: 0 10pt; text-align: left; border: none; }
.cover .inst { font-weight: bold; margin-top: 18pt; }
.toc { break-after: page; }
.toc h1.toc-title { break-before: auto; }
.toc ol { list-style: none; margin: 0; padding: 0; }
.toc li { display: flex; align-items: baseline; }
.toc li.l2 { padding-left: 1cm; }
.toc li .t { flex: 0 1 auto; }
.toc li .dots { flex: 1 1 auto; border-bottom: 1.2px dotted #000; margin: 0 4pt; transform: translateY(-4pt); min-width: 1cm; }
.toc li .n { flex: 0 0 auto; min-width: 0.8cm; text-align: right; }
.cap { text-align: center; text-indent: 0; margin: 0; line-height: 1.25; }
.tbl { margin: 6pt 0 8pt; }
.tbl .cap { margin-bottom: 4pt; break-after: avoid; }
table.data { width: 100%; table-layout: fixed; border-collapse: collapse; font-size: ${LAYOUT.tablePt}pt; line-height: ${LAYOUT.lineTable}; }
table.data th, table.data td { border: 0.75pt solid #000; padding: 2pt 4pt; vertical-align: top; text-align: left; }
table.data th { font-weight: bold; background: #e8eef0; }
table.data thead { display: table-header-group; }
table.data tr { break-inside: avoid; }
table.data td code, table.data th code { font-size: 0.85em; word-break: break-word; }
figure { margin: 4pt 0 6pt; text-align: center; break-inside: avoid; }
figure img.diagram { width: ${LAYOUT.figureWidthCm}cm; display: block; margin: 0 auto 2pt; }
figure .grid { display: grid; grid-template-columns: repeat(${LAYOUT.gridCols}, ${LAYOUT.gridWidthCm}cm); gap: 4pt 0.25cm; justify-content: center; margin-bottom: 4pt; }
figure .grid .cell { text-align: center; font-size: 10pt; line-height: 1.2; }
figure .grid img { width: ${LAYOUT.gridWidthCm}cm; display: block; border: 0.5pt solid #999; }
.placeholder { border: 1pt dashed #777; color: #444; display: flex; align-items: center; justify-content: center; font-size: 10pt; line-height: 1.2; padding: 6pt; box-sizing: border-box; }
ul.list { margin: 0; padding-left: 1.25cm; text-align: justify; }
ul.list li { margin: 0; }
ul.list.labeled { list-style: none; padding-left: 0; }
ul.list.labeled li { padding-left: 1.25cm; text-indent: -1.25cm; }
p.bib { text-indent: -1cm; padding-left: 1cm; text-align: left; line-height: 1.15; margin-bottom: 4pt; word-break: break-word; }
`;

function imgSrc(abs, assets) {
  return assets ? assets(abs) : `file://${abs}`;
}

export function blockToHtml(b, opts) {
  switch (b.type) {
    case 'heading': {
      const id = opts.headingId ? ` id="${opts.headingId(b)}"` : '';
      return `<h${b.level}${id}>${runsToHtml(b.runs)}</h${b.level}>`;
    }
    case 'paragraph':
      return `<p>${runsToHtml(b.runs)}</p>`;
    case 'bibentry':
      return `<p class="bib">${runsToHtml(b.runs)}</p>`;
    case 'list': {
      const labeled = b.items.every(isLabeledItem);
      return `<ul class="list${labeled ? ' labeled' : ''}">${b.items.map((it) => `<li>${runsToHtml(it)}</li>`).join('')}</ul>`;
    }
    case 'table': {
      const cap = b.caption ? `<p class="cap">${runsToHtml(b.caption)}</p>` : '';
      const widths = columnWidths(b.header, b.rows, 7937, LAYOUT.tablePt);
      const sum = widths.reduce((a, x) => a + x, 0);
      const cols = `<colgroup>${widths.map((w) => `<col style="width:${((w / sum) * 100).toFixed(2)}%">`).join('')}</colgroup>`;
      const head = `${cols}<thead><tr>${b.header.map((c) => `<th>${runsToHtml(c)}</th>`).join('')}</tr></thead>`;
      const body = `<tbody>${b.rows.map((r) => `<tr>${r.map((c) => `<td>${runsToHtml(c)}</td>`).join('')}</tr>`).join('')}</tbody>`;
      return `<div class="tbl">${cap}<table class="data">${head}${body}</table></div>`;
    }
    case 'figure': {
      const ok = fs.existsSync(b.src);
      const img = ok
        ? `<img class="diagram" src="${imgSrc(b.src, opts.assets)}" alt="${escHtml(b.captionText)}">`
        : `<div class="placeholder" style="width:${LAYOUT.figureWidthCm}cm;height:8cm;margin:0 auto">Gambar belum tersedia: ${escHtml(path.basename(b.src))}</div>`;
      return `<figure>${img}<p class="cap">${runsToHtml(b.caption)}</p></figure>`;
    }
    case 'grid': {
      const letters = 'abcdefgh';
      const cells = b.srcs
        .map((src, i) => {
          const ok = fs.existsSync(src);
          const inner = ok
            ? `<img src="${imgSrc(src, opts.assets)}" alt="(${letters[i]})">`
            : `<div class="placeholder" style="width:${LAYOUT.gridWidthCm}cm;height:2.8cm">Cuplikan belum tersedia: ${escHtml(path.basename(src))}</div>`;
          return `<div class="cell">${inner}(${letters[i]})</div>`;
        })
        .join('');
      return `<figure><div class="grid">${cells}</div><p class="cap">${runsToHtml(b.caption)}</p></figure>`;
    }
    default:
      return '';
  }
}

export function coverHtml(identity, opts = {}) {
  const k = identity.kelompok || {};
  const inst = identity.institusi || {};
  const anggota = (identity.anggota || [])
    .map((a) => `<tr><td>${escHtml(a.nama)}</td><td>${escHtml(a.npm)}</td></tr>`)
    .join('');
  const logo = opts.logo && fs.existsSync(opts.logo) ? `<img class="logo" src="${imgSrc(opts.logo, opts.assets)}" alt="Logo">` : '';
  return `<section class="cover">
<p class="t1">TUGAS KELOMPOK</p>
<p class="t1">${escHtml((identity.mata_kuliah || '').toUpperCase())}</p>
<p class="judul">Studi Kasus: ${escHtml(k.studi_kasus || '')}</p>
${logo}
<p>Disusun oleh:</p>
<p><strong>${escHtml(groupLabel(identity))}</strong></p>
<table class="anggota"><tbody><tr><td><strong>Nama</strong></td><td><strong>NPM</strong></td></tr>${anggota}</tbody></table>
<p>Dosen Pengampu: ${escHtml(identity.dosen || '')}</p>
<p class="inst">PROGRAM STUDI ${escHtml((inst.prodi || '').toUpperCase())}<br>${escHtml((inst.fakultas || '').toUpperCase())}<br>${escHtml(inst.kampus || '')}<br>${escHtml(inst.tahun_akademik || '')}</p>
<p>Tanggal: ${escHtml(identity.tanggal || '')}</p>
</section>`;
}

export function tocHtml(entries, pages = {}) {
  const items = entries
    .map((e) => `<li class="l${e.level}"><span class="t">${escHtml(e.text)}</span><span class="dots"></span><span class="n">${pages[e.text] ?? '0'}</span></li>`)
    .join('');
  return `<section class="toc"><h1 class="toc-title">DAFTAR ISI</h1><ol>${items}</ol></section>`;
}

export function reportHtml({ identity, sections, toc, pages, logo, assets, title }) {
  const body = sections.map((s) => s.blocks.map((b) => blockToHtml(b, { assets })).join('\n')).join('\n');
  return `<!doctype html><html lang="id"><head><meta charset="utf-8"><title>${escHtml(title || 'Laporan')}</title><style>${CSS}</style></head><body>
${coverHtml(identity, { logo, assets })}
${tocHtml(toc, pages)}
${body}
</body></html>`;
}

export { runsText };
