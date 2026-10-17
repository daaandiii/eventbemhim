// Uji integrasi ringan atas naskah nyata: perakitan laporan dan DOCX yang dihasilkan lolos check-format.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { Packer } from 'docx';
import { assembleReport, tocEntries } from '../lib/report.mjs';
import { buildDocument } from '../lib/render-docx.mjs';
import { reportHtml } from '../lib/render-html.mjs';
import { checkDocxXml } from '../check-format.mjs';
import { captionNumbering, EXPECTED_HEADINGS } from '../check-report.mjs';
import { findStrayNumbers } from '../check-claims.mjs';
import { LAPORAN, CHAPTER_FILES, APPENDIX_FILE } from '../lib/common.mjs';

const report = assembleReport();

test('naskah nyata: judul level 1-2 lengkap dan berurutan sesuai format dosen', () => {
  const toc = tocEntries(report.sections).map((e) => e.text);
  const expected = EXPECTED_HEADINGS.slice(1);
  const filtered = toc.filter((t) => expected.includes(t));
  assert.deepEqual(filtered, expected);
  assert.ok(toc.includes('5.1 Kesimpulan') && toc.includes('5.2 Rekomendasi'));
});

test('naskah nyata: <= 12 entri pustaka, P1-P5 disitasi, nomor tabel/gambar urut', () => {
  assert.ok(report.citationOrder.length <= 12, `pustaka ${report.citationOrder.length}`);
  for (const p of ['p1', 'p2', 'p3', 'p4', 'p5']) assert.ok(report.citationOrder.includes(p), p);
  assert.deepEqual(captionNumbering(report.sections), []);
});

test('naskah nyata: tanpa angka mentah, tanpa tanda pisah panjang atau titik tengah', () => {
  for (const f of [...CHAPTER_FILES, APPENDIX_FILE]) {
    const md = fs.readFileSync(path.join(LAPORAN, f), 'utf8');
    assert.deepEqual(findStrayNumbers(md), [], f);
    assert.doesNotMatch(md.replace(/<!--[\s\S]*?-->/g, ''), /[—·]/, f);
    assert.doesNotMatch(md, /\b(saya|kami|kita)\b/i, f);
  }
});

test('DOCX hasil render memenuhi format §10.8', async () => {
  const doc = buildDocument({ identity: report.identity, sections: report.sections, resolve: () => null, tablePt: 10 });
  const buf = await Packer.toBuffer(doc);
  const tmp = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'docx-')), 'a.docx');
  fs.writeFileSync(tmp, buf);
  const xml = (e) => execFileSync('unzip', ['-p', tmp, e], { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 });
  const errs = checkDocxXml(xml('word/document.xml'), xml('word/styles.xml')).filter((e) => !e.includes('nomor halaman'));
  assert.deepEqual(errs, []);
});

test('HTML cetak memuat @page A4 dengan margin 3/3/3/4 cm dan TNR 12', () => {
  const html = reportHtml({ identity: report.identity, sections: report.sections, toc: tocEntries(report.sections), pages: {} });
  assert.match(html, /@page \{ size: A4; margin: 3cm 3cm 3cm 4cm;/);
  assert.match(html, /font-family: "Times New Roman"/);
  assert.match(html, /font-size: 12pt/);
  assert.match(html, /DAFTAR ISI/);
  assert.match(html, /https:\/\/github\.com\/daaandiii\/eventbemhim/);
});
