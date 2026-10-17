import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  substitutePlaceholders, collectCitationOrder, replaceCitations, ieeeEntry, groupFileName, formatValue, UNMEASURED,
} from '../lib/common.mjs';
import { riskLevel, compressIds, testTable, claimsSummary, endpointTable, mdTable } from '../lib/generate.mjs';
import { toBlocks, runsText, isLabeledItem } from '../lib/markdown.mjs';
import { columnWidths } from '../lib/render-docx.mjs';

test('substitutePlaceholders: c wajib dikenal, m null menjadi "belum diukur"', () => {
  const w = [];
  const out = substitutePlaceholders('port {{c.port}}, uji {{m.lulus}} dari {{m.total}}', { constants: { port: '3017' }, metrics: { lulus: 1234, total: null } }, w);
  assert.equal(out, `port 3017, uji 1.234 dari ${UNMEASURED}`);
  assert.deepEqual(w, ['m.total belum diukur']);
  assert.throws(() => substitutePlaceholders('{{c.salah}}', { constants: {} }), /c\.salah/);
});

test('formatValue memakai format Indonesia', () => {
  assert.equal(formatValue(27.4), '27,4');
  assert.equal(formatValue(51), '51');
  assert.equal(formatValue('1.27.2'), '1.27.2');
});

test('sitasi IEEE diberi nomor sesuai kemunculan pertama dan digabung', () => {
  const texts = ['A [@b] lalu [@a] [@b].', 'B [@c]'];
  const order = collectCitationOrder(texts);
  assert.deepEqual(order, ['b', 'a', 'c']);
  assert.equal(replaceCitations(texts[0], order), 'A [1] lalu [2], [1].');
  assert.throws(() => replaceCitations('[@x]', order), /x/);
});

test('ieeeEntry: standar memuat DOI dan tanggal akses, materi kuliah tanpa URL', () => {
  const s = ieeeEntry({ jenis: 'standar', penulis: 'NIST', judul: 'CSF 2.0', nomor: 'CSWP 29', penerbit: 'NIST', tahun: 2024, doi: '10.6028/x', url: 'https://x', diakses: '2026-10-17' });
  assert.match(s, /doi: 10\.6028\/x\./);
  assert.match(s, /Diakses: 17 Okt\. 2026\./);
  const p = ieeeEntry({ jenis: 'materi_kuliah', penulis: 'N. Supiana', judul: 'P1', penerbit: 'Bahan ajar', tahun: 2026 });
  assert.equal(p, 'N. Supiana, "P1," Bahan ajar, 2026.');
});

test('groupFileName membersihkan placeholder dan spasi', () => {
  assert.equal(groupFileName({ kelompok: { nomor: 3, nama: 'Gate3 Integrators' } }), 'Tugas_Kelompok3_Gate3Integrators');
  assert.equal(groupFileName({ kelompok: { nomor: 3, nama: '[[ISI]]' } }), 'Tugas_Kelompok3_NamaKelompok');
  assert.equal(groupFileName({ kelompok: { nomor: 3, nama: '' } }), 'Tugas_Kelompok3');
});

test('riskLevel mengikuti matriks Tabel I-2 NIST SP 800-30 Rev. 1', () => {
  assert.equal(riskLevel('sedang', 'tinggi'), 'sedang');
  assert.equal(riskLevel('sedang', 'sangat_tinggi'), 'tinggi');
  assert.equal(riskLevel('tinggi', 'sedang'), 'sedang');
  assert.equal(riskLevel('rendah', 'tinggi'), 'rendah');
  assert.equal(riskLevel('rendah', 'sangat_tinggi'), 'sedang');
  assert.equal(riskLevel('sangat_rendah', 'tinggi'), 'rendah');
  assert.equal(riskLevel('sangat_tinggi', 'sangat_tinggi'), 'sangat_tinggi');
  assert.throws(() => riskLevel('x', 'tinggi'));
});

test('compressIds meringkas rentang berurutan', () => {
  assert.equal(compressIds(['FR-01', 'FR-02', 'FR-03', 'NFR-01', 'NFR-02']), 'FR-01 sampai FR-03, NFR-01, NFR-02');
  assert.equal(compressIds(['FR-01', 'FR-03']), 'FR-01, FR-03');
});

test('testTable menulis "belum diukur" untuk metrik null', () => {
  const t = testTable({ go_tests_passed: 2, go_tests_total: 2, go_coverage_pct: 27.4 });
  assert.match(t, /2 dari 2/);
  assert.match(t, /27,4%/);
  assert.match(t, /belum diukur/);
});

test('claimsSummary memisahkan status utama dan pengecualian berlabel', () => {
  const claims = [];
  for (let i = 1; i <= 7; i++) claims.push({ id: `A${i}`, klaim: 'x', kebutuhan: [`FR-0${i}`, `NFR-0${i}`], status: 'implemented', bukti: [] });
  claims.push({ id: 'G', klaim: 'login Google', ringkas: 'login Google', kebutuhan: ['NFR-01'], status: 'pending_manual', label: 'L' });
  const s = claimsSummary(claims);
  assert.match(s, /^Terimplementasi: FR-01 sampai FR-07, NFR-01 sampai NFR-07\./);
  assert.match(s, /login Google menunggu langkah manual \(NFR-01; L\)/);
});

test('endpointTable hanya memuat x-report dan membuang awalan versi', () => {
  const t = endpointTable([
    { sistem: 'Inti', method: 'GET', path: '/api/v1/verify/{code}', authz: 'public', summary: 'Verifikasi', report: true },
    { sistem: 'Absensi', method: 'POST', path: '/absensi/api/v1/scans', authz: 'device-key', summary: 'Pindai', report: true },
    { sistem: 'Inti', method: 'GET', path: '/api/v1/healthz', authz: 'public', summary: 'Sehat', report: false },
  ]);
  assert.match(t, /`GET \/verify\/\{code\}`/);
  assert.match(t, /`POST \/scans`/);
  assert.doesNotMatch(t, /healthz/);
});

test('toBlocks: judul tabel, gambar, kisi, dan run miring/kode', () => {
  const md = [
    '# BAB I X', '', 'Teks *miring* dan `kode`.', '',
    'Tabel 1.1 Contoh', '', mdTable(['A', 'B'], [['1', '2']]), '',
    '<!-- GAMBAR G1.1: docs/diagrams/png/G2.1.png -->', 'Gambar 1.1 Diagram', '',
    '<!-- GAMBAR GRID: img/a.png | img/b.png -->', 'Gambar 1.2 Kisi', '',
    '- T1. Tujuan satu', '- T2. Tujuan dua',
  ].join('\n');
  const b = toBlocks(md);
  assert.deepEqual(b.map((x) => x.type), ['heading', 'paragraph', 'table', 'figure', 'grid', 'list']);
  assert.ok(b[1].runs.some((r) => r.italic && r.text === 'miring'));
  assert.ok(b[1].runs.some((r) => r.code && r.text === 'kode'));
  assert.equal(runsText(b[2].caption), 'Tabel 1.1 Contoh');
  assert.equal(b[3].captionText, 'Gambar 1.1 Diagram');
  assert.equal(b[4].srcs.length, 2);
  assert.ok(b[5].items.every(isLabeledItem));
  assert.throws(() => toBlocks('Tabel 1.1 Tanpa tabel\n\nParagraf.'), /Judul tabel tanpa tabel/);
});

test('columnWidths: total = lebar teks, kolom ID tidak lebih sempit dari tokennya', () => {
  const r = (t) => [{ text: t }];
  const w = columnWidths([r('ID'), r('Kebutuhan panjang')], [[r('NFR-07'), r('teks panjang sekali '.repeat(5))]], 7937, 10);
  assert.equal(w.reduce((a, b) => a + b, 0), 7937);
  assert.ok(w[0] >= 6 * 100 * 1.05 + 200 - 1);
});

test('identitas contoh tersedia untuk build tanpa identitas.local.json', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'idn-'));
  fs.writeFileSync(path.join(tmp, 'identitas.example.json'), JSON.stringify({ kelompok: { nomor: 3, nama: 'X' } }));
  return import('../lib/common.mjs').then(({ loadIdentity }) => {
    const id = loadIdentity(tmp);
    assert.equal(id._placeholder, true);
    assert.equal(id._sumber, 'identitas.example.json');
  });
});

test('IDENTITAS=contoh memaksa identitas contoh dan subfolder identitas-contoh', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'idn-'));
  fs.writeFileSync(path.join(tmp, 'identitas.example.json'), JSON.stringify({ kelompok: { nomor: 3, nama: 'Contoh' } }));
  fs.writeFileSync(path.join(tmp, 'identitas.local.json'), JSON.stringify({ kelompok: { nomor: 3, nama: 'Asli' } }));
  return import('../lib/common.mjs').then(({ loadIdentity, outDir }) => {
    const prev = process.env.IDENTITAS;
    try {
      delete process.env.IDENTITAS;
      assert.equal(loadIdentity(tmp).kelompok.nama, 'Asli');
      assert.equal(outDir('/x/final'), '/x/final');
      process.env.IDENTITAS = 'contoh';
      const id = loadIdentity(tmp);
      assert.equal(id.kelompok.nama, 'Contoh');
      assert.equal(id._placeholder, true);
      assert.equal(outDir('/x/final'), path.join('/x/final', 'identitas-contoh'));
    } finally {
      if (prev === undefined) delete process.env.IDENTITAS;
      else process.env.IDENTITAS = prev;
    }
  });
});
