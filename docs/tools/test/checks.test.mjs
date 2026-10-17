import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { parseGoTestJson, parseCoverProfile, parseE2eLog, parseVitest, parsePlaywright, collectMetrics } from '../metrics.mjs';
import { findStrayNumbers, checkClaims, checkRisks, checkConstants, REQUIRED_LABELS } from '../check-claims.mjs';
import { analyzePages, EXPECTED_HEADINGS, captionNumbering } from '../check-report.mjs';
import { checkDocxXml, checkPdfFonts } from '../check-format.mjs';
import { overlapNgrams, stripQuoted, classify, normalizeText } from '../check-refs.mjs';
import { countWords, validateOutline } from '../build-slides.mjs';
import { findHeadingPages } from '../build-laporan.mjs';
import { SLIDES, readJson } from '../lib/common.mjs';
import { testTable } from '../lib/generate.mjs';

const ev = (o) => JSON.stringify(o);

test('parseGoTestJson menghitung uji tingkat atas, subtes, dan TestSecurity_*', () => {
  const lines = [
    ev({ Action: 'run', Package: 'p', Test: 'TestA' }),
    ev({ Action: 'pass', Package: 'p', Test: 'TestA' }),
    ev({ Action: 'pass', Package: 'p', Test: 'TestA/sub' }),
    ev({ Action: 'fail', Package: 'p', Test: 'TestSecurity_BOLA' }),
    ev({ Action: 'skip', Package: 'p', Test: 'TestC' }),
    ev({ Action: 'pass', Package: 'p' }),
    'bukan json',
  ].join('\n');
  const r = parseGoTestJson(lines);
  assert.equal(r.total, 3);
  assert.equal(r.passed, 1);
  assert.equal(r.failed, 1);
  assert.equal(r.skipped, 1);
  assert.equal(r.subPassed, 1);
  assert.deepEqual(r.security, { total: 1, passed: 0 });
});

test('parseCoverProfile menggabungkan blok ganda', () => {
  const prof = ['mode: set', 'a.go:1.1,2.2 3 0', 'a.go:1.1,2.2 3 1', 'a.go:3.1,4.2 1 0'].join('\n');
  const r = parseCoverProfile(prof);
  assert.equal(r.total, 4);
  assert.equal(r.covered, 3);
  assert.equal(r.pct, 75);
});

test('parser vitest, Playwright, dan log e2e', () => {
  assert.deepEqual(parseVitest({ numTotalTests: 5, numPassedTests: 5, numFailedTests: 0 }), { total: 5, passed: 5, failed: 0 });
  assert.deepEqual(parsePlaywright({ stats: { expected: 3, unexpected: 1, flaky: 1, skipped: 0 } }), { total: 5, passed: 4, failed: 1, skipped: 0 });
  assert.deepEqual(parseE2eLog('x\nRingkasan: 20 PASS, 0 FAIL\n'), { passed: 20, failed: 0, total: 20 });
  assert.equal(parseE2eLog('tanpa ringkasan'), null);
});

test('collectMetrics: uji integrasi tidak menghitung ulang uji unit', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'art-'));
  fs.writeFileSync(path.join(dir, 'go-test-backend.json'), [ev({ Action: 'pass', Package: 'p', Test: 'TestU' }), ev({ Action: 'pass', Package: 'p' })].join('\n'));
  fs.writeFileSync(path.join(dir, 'go-test-integration-backend.json'), [ev({ Action: 'pass', Package: 'p', Test: 'TestU' }), ev({ Action: 'pass', Package: 'p', Test: 'TestI' })].join('\n'));
  const { m, testNames } = collectMetrics(dir);
  assert.equal(m.go_tests_total, 1);
  assert.equal(m.go_integration_tests_total, 1);
  assert.equal(m.tests_total_all, 2);
  assert.equal(m.playwright_total, null);
  assert.equal(testNames.TestI, 'pass');
});

test('collectMetrics: uji integrasi di dua berkas dihitung sekali, gagal menang', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'art-'));
  fs.writeFileSync(path.join(dir, 'go-test-backend.json'), ev({ Action: 'pass', Package: 'p', Test: 'TestU' }));
  fs.writeFileSync(
    path.join(dir, 'go-test-integration-backend.json'),
    [ev({ Action: 'pass', Package: 's', Test: 'TestSecurity_BOLA' }), ev({ Action: 'pass', Package: 'p', Test: 'TestI' }), ev({ Action: 'fail', Package: 'p', Test: 'TestF' })].join('\n'),
  );
  fs.writeFileSync(
    path.join(dir, 'go-test-integration-security-backend.json'),
    [ev({ Action: 'pass', Package: 's', Test: 'TestSecurity_BOLA' }), ev({ Action: 'pass', Package: 'p', Test: 'TestF' })].join('\n'),
  );
  const { m } = collectMetrics(dir);
  assert.equal(m.go_integration_tests_total, 3);
  assert.equal(m.go_integration_tests_passed, 2);
  assert.equal(m.security_tests_total, 1);
  assert.equal(m.security_tests_passed, 1);
});

test('findStrayNumbers menolak angka mentah dan mengizinkan pola sah', () => {
  const ok = [
    'Uji {{m.go_tests_passed}} lulus [@p1], FR-01, NFR-07, T1, K5, R8, G3.4, L1 sampai L4, API1.',
    'Tabel 2.1 dan Gambar 3.1 pada subbab 4.2; UU 27/2022; Nomor 27 Tahun 2022; CSF 2.0; 10th Edition.',
    'Lihat `PUT /api/v1/passes` dan https://github.com/x/y2 serta [[ISI: 3 orang]].',
    '## 3.1 High-Level Diagram',
    '| Pasal | Isi |\n|---|---|\n| 20, 21 | persetujuan |',
  ];
  for (const s of ok) assert.deepEqual(findStrayNumbers(s), [], s);
  assert.equal(findStrayNumbers('Sebanyak 120 peserta hadir.').length, 1);
  assert.equal(findStrayNumbers('| ID | Isi |\n|---|---|\n| X | 95 lunas |').length, 1);
});

test('checkClaims: label wajib, FR/NFR lengkap, bukti uji lulus', () => {
  const base = [];
  for (let i = 1; i <= 7; i++) base.push({ id: `K${i}`, klaim: 'a', kebutuhan: [`FR-0${i}`, `NFR-0${i}`], status: 'implemented', bukti: [{ jenis: 'go-test', nama: 'TestOK' }] });
  assert.deepEqual(checkClaims(base, { tests: { TestOK: 'pass' } }).errors, []);
  const bad = [...base, { id: 'G', klaim: 'login Google', kebutuhan: [], status: 'pending_manual', label: 'salah', bukti: [] }];
  assert.ok(checkClaims(bad, { tests: { TestOK: 'pass' } }).errors.some((e) => e.includes(REQUIRED_LABELS.google)));
  assert.ok(checkClaims(base, { tests: { TestOK: 'fail' } }).errors.some((e) => e.includes('berstatus fail')));
  assert.ok(checkClaims(base.slice(1), { tests: { TestOK: 'pass' } }).errors.includes('FR-01 tidak punya klaim'));
});

test('checkRisks dan checkConstants', () => {
  const claims = [{ id: 'K-FR01', status: 'implemented' }, { id: 'K-X1', status: 'not_implemented' }];
  assert.deepEqual(checkRisks([{ id: 'R1', mitigasi: [{ label: 'Terimplementasi', teks: 'a (K-FR01)' }, { label: 'Rencana', teks: 'b' }] }], claims), []);
  assert.equal(checkRisks([{ id: 'R2', mitigasi: [{ label: 'Terimplementasi', teks: 'tanpa rujukan' }] }], claims).length, 1);
  assert.equal(checkRisks([{ id: 'R3', mitigasi: [{ label: 'Terimplementasi', teks: 'x (K-X1)' }] }], claims).length, 1);
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'const-'));
  fs.writeFileSync(path.join(dir, 'a.go'), 'const ShortCodeLen = 8\n');
  assert.deepEqual(checkConstants({ k: { nilai: 8, cek: { berkas: 'a.go', pola: 'ShortCodeLen = (\\d+)' } } }, dir), []);
  assert.equal(checkConstants({ k: { nilai: 9, cek: { berkas: 'a.go', pola: 'ShortCodeLen = (\\d+)' } } }, dir).length, 1);
});

function syntheticPages() {
  const id = { anggota: [{ nama: 'Andi', npm: '123' }] };
  const pages = ['TUGAS\nStudi Kasus: X\nKelompok 3: Gate\nNama NPM\nAndi 123\nTanggal: 1 Jan', 'DAFTAR ISI\n BAB I PENDAHULUAN ..... 3'];
  for (const h of EXPECTED_HEADINGS.slice(1)) {
    if (/^\d/.test(h)) pages[pages.length - 1] += `\n${h}\nisi`;
    else pages.push(`${h}\nisi`);
  }
  pages[pages.length - 1] += '\nRepositori: https://github.com/daaandiii/eventbemhim';
  return { pages, id };
}

test('analyzePages lulus untuk struktur lengkap dan gagal untuk bagian terlarang/halaman berlebih', () => {
  const { pages, id } = syntheticPages();
  const ok = analyzePages(pages, { identity: id, maxPages: 19 });
  assert.deepEqual(ok.errors, []);
  const bad = analyzePages([...pages.slice(0, 2), 'KATA PENGANTAR\nx', ...pages.slice(2)], { identity: id, maxPages: 5 });
  assert.ok(bad.errors.some((e) => e.includes('KATA PENGANTAR')));
  assert.ok(bad.errors.some((e) => e.includes('jumlah halaman')));
  const noRepo = analyzePages(pages.map((p) => p.replace('https://github.com/daaandiii/eventbemhim', '')), { identity: id });
  assert.ok(noRepo.errors.some((e) => e.includes('URL repo')));
});

test('captionNumbering mendeteksi nomor tidak urut', () => {
  const sec = [{ blocks: [{ type: 'table', caption: [{ text: 'Tabel 2.1 A' }] }, { type: 'table', caption: [{ text: 'Tabel 2.3 B' }] }] }];
  assert.equal(captionNumbering(sec).length, 1);
});

test('findHeadingPages mencari halaman setelah Daftar Isi', () => {
  const pages = ['cover', 'DAFTAR ISI\nBAB I PENDAHULUAN 3', 'BAB I PENDAHULUAN\n1.1 Latar Belakang', 'BAB II ANALISIS MASALAH'];
  const r = findHeadingPages(pages, [{ text: 'BAB I PENDAHULUAN' }, { text: '1.1 Latar Belakang' }, { text: 'BAB II ANALISIS MASALAH' }]);
  assert.deepEqual(r, { 'BAB I PENDAHULUAN': 3, '1.1 Latar Belakang': 3, 'BAB II ANALISIS MASALAH': 4 });
});

test('checkDocxXml dan checkPdfFonts', () => {
  const doc = '<w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1701" w:right="1701" w:bottom="1701" w:left="2268"/><w:tr><w:trPr><w:cantSplit/></w:trPr></w:tr><w:instrText>TOC \\h \\o &quot;1-2&quot;</w:instrText><w:instrText>PAGEREF _Toc1 \\h</w:instrText><w:t>3</w:t><w:ind w:firstLine="709"/>';
  const head = (lv) => `<w:style w:type="paragraph" w:styleId="Heading${lv}"><w:pPr><w:keepNext/><w:keepLines/>${lv === 1 ? '<w:pageBreakBefore/><w:jc w:val="center"/>' : ''}</w:pPr><w:rPr><w:rFonts w:ascii="Times New Roman"/><w:b/><w:color w:val="000000"/><w:sz w:val="24"/></w:rPr></w:style>`;
  const styles = `<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Times New Roman"/><w:sz w:val="24"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:line="360"/></w:pPr></w:pPrDefault></w:docDefaults>${head(1)}${head(2)}${head(3)}`;
  assert.deepEqual(checkDocxXml(doc, styles), []);
  assert.ok(checkDocxXml(doc.replace('2268', '1701'), styles).some((e) => e.includes('margin')));
  assert.deepEqual(checkPdfFonts('name type\n---- ----\nAAAAAA+TimesNewRomanPSMT CID\nBBBBBB+CourierNewPSMT CID'), []);
  assert.equal(checkPdfFonts('name\n----\nAAAAAA+Arial CID').length, 2);
});

test('check-refs: tumpang-tindih 10 kata, kutipan, klasifikasi status', () => {
  const src = 'satu dua tiga empat lima enam tujuh delapan sembilan sepuluh sebelas';
  assert.ok(overlapNgrams(`awal ${src} akhir`, src));
  assert.equal(overlapNgrams('satu dua tiga empat lima', src), null);
  assert.equal(overlapNgrams(`awal ${src}`, src, 10, [src]), null);
  assert.equal(stripQuoted('a "kutipan panjang" b').replace(/\s+/g, ' '), 'a b');
  assert.equal(classify(200), 'ok');
  assert.equal(classify(404), 'error');
  assert.equal(classify(0), 'error');
  assert.equal(classify(403), 'warning');
  assert.equal(normalizeText('<p>A&nbsp;B</p>'), 'a b');
  assert.equal(normalizeText('x < y > z', { html: false }), 'x < y > z');
});

test('outline.json slide memenuhi aturan (15 slide, <= 30 kata, tanpa titik tengah)', () => {
  const outline = readJson(path.join(SLIDES, 'outline.json'));
  const { errors, total } = validateOutline(outline);
  assert.deepEqual(errors, []);
  assert.ok(total <= 840);
  assert.equal(countWords(['Judul satu', 'poin {{m.x}} dua']), 5);
  const bad = structuredClone(outline);
  bad.slides[0].poin = ['a \u00b7 b'];
  assert.ok(validateOutline(bad).errors.some((e) => e.includes('titik tengah')));
});

test('collectMetrics: ulangan (rerun) yang lulus dihitung lulus dan dicatat flaky', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'art-'));
  fs.writeFileSync(path.join(dir, 'go-test-backend.json'), [ev({ Action: 'pass', Package: 'p', Test: 'TestU' }), ev({ Action: 'fail', Package: 'p', Test: 'TestUF' })].join('\n'));
  fs.writeFileSync(path.join(dir, 'go-test-integration-backend.json'), [ev({ Action: 'pass', Package: 'p', Test: 'TestU' }), ev({ Action: 'fail', Package: 'o', Test: 'TestDLQ' }), ev({ Action: 'pass', Package: 'o', Test: 'TestI' })].join('\n'));
  fs.writeFileSync(path.join(dir, 'go-test-integration-rerun-backend.json'), [ev({ Action: 'pass', Package: 'o', Test: 'TestDLQ' }), ev({ Action: 'pass', Package: 'o', Test: 'TestI' })].join('\n'));
  fs.writeFileSync(path.join(dir, 'go-test-rerun-backend.json'), ev({ Action: 'pass', Package: 'p', Test: 'TestUF' }));
  const { m, testNames, flaky } = collectMetrics(dir);
  assert.equal(m.go_integration_tests_total, 2);
  assert.equal(m.go_integration_tests_passed, 2);
  assert.equal(m.go_integration_flaky, 1);
  assert.equal(m.go_tests_passed, 2);
  assert.equal(m.go_tests_failed, 0);
  assert.equal(m.go_flaky_tests, 2);
  assert.deepEqual(flaky.sort(), ['TestDLQ', 'TestUF']);
  assert.equal(testNames.TestDLQ, 'pass');
});

test('testTable menyebut uji flaky pada baris integrasi', () => {
  const t = testTable({ go_integration_tests_passed: 44, go_integration_tests_total: 44, go_coverage_pct_with_integration: 54.8, go_integration_flaky: 1 });
  assert.match(t, /lulus setelah diulang/);
  assert.doesNotMatch(testTable({ go_integration_flaky: 0 }), /diulang/);
});

test('build-paket: parseQA membaca pemilik dan pendukung, mmss dan tabel waktu', async () => {
  const { parseQA, mmss, timingTable } = await import('../build-paket.mjs');
  const qa = parseQA(['## A', '', '**Q1. Mengapa?** (Rayhan, didukung Dandi)', '- jawab satu', '- jawab dua', '', '## B', '**Q2. Apa?** (Tomi)', '- x'].join('\n'));
  assert.equal(qa.length, 2);
  assert.deepEqual([qa[0].pemilik, qa[0].pendukung, qa[0].isi.length], ['Rayhan', ['Dandi'], 2]);
  assert.equal(qa[1].pemilik, 'Tomi');
  assert.equal(mmss(830), '13:50');
  const t = timingTable([{ no: 1, judul: 'A', pembicara: 'Dandi', durasi_detik: 20, bab: 'Cover' }, { no: 2, judul: 'B', pembicara: 'Dandi', durasi_detik: 45, bab: '1.1' }]);
  assert.match(t, /\| 2 \| B \| Dandi \| 45 \| 1:05 \| 1\.1 \|/);
});

test('QA.md nyata: 20-25 pertanyaan, setiap pemilik adalah pembicara di outline.json', async () => {
  const { parseQA } = await import('../build-paket.mjs');
  const qa = parseQA(fs.readFileSync(path.join(SLIDES, 'QA.md'), 'utf8'));
  assert.ok(qa.length >= 20 && qa.length <= 25, `jumlah ${qa.length}`);
  const speakers = new Set(readJson(path.join(SLIDES, 'outline.json')).slides.map((s) => s.pembicara));
  for (const q of qa) for (const n of [q.pemilik, ...q.pendukung]) assert.ok(speakers.has(n), `Q${q.no}: ${n}`);
});
