// generate.mjs: tabel yang dibangkitkan dari sumber mesin (<!-- GEN:nama --> di naskah).
import fs from 'node:fs';
import path from 'node:path';
import { DOCS, LAPORAN, UNMEASURED, formatValue, loadOpenApiOps, readYaml } from './common.mjs';

const esc = (s) => String(s).replace(/\|/g, '\\|');

export function mdTable(header, rows) {
  const line = (cells) => `| ${cells.map(esc).join(' | ')} |`;
  return [line(header), line(header.map(() => '---')), ...rows.map(line)].join('\n');
}

const AUTHZ_LABEL = {
  public: 'publik',
  participant: 'peserta (JWT)',
  'org-member': 'panitia (JWT + anggota org)',
  admin: 'admin (JWT)',
  'hmac-tripay': 'HMAC Tripay',
  'hmac-absensi': 'Standard Webhooks',
  'core-api-key': 'API key inti',
  'device-key': 'kunci perangkat',
};

export function endpointTable(ops = loadOpenApiOps()) {
  const rows = ops
    .filter((o) => o.report)
    .map((o) => [o.sistem, `\`${o.method} ${o.path.replace(/^(\/absensi)?\/api\/v1/, '')}\``, AUTHZ_LABEL[o.authz] || o.authz, o.summary]);
  return mdTable(['Sistem', 'Operasi', 'Autentikasi', 'Fungsi'], rows);
}

function ratio(m, passed, total) {
  const p = m[passed];
  const t = m[total];
  if (p === null || p === undefined || t === null || t === undefined) return UNMEASURED;
  return `${formatValue(p)} dari ${formatValue(t)}`;
}

function pct(m, key) {
  const v = m[key];
  return v === null || v === undefined ? UNMEASURED : `${formatValue(v)}%`;
}

export function testTable(m) {
  const rows = [
    ['Unit Go (inti dan absensi)', '`go test`', ratio(m, 'go_tests_passed', 'go_tests_total'), `cakupan pernyataan ${pct(m, 'go_coverage_pct')}`],
    [
      'Integrasi Go (PostgreSQL, RabbitMQ)',
      '`go test -tags integration`',
      ratio(m, 'go_integration_tests_passed', 'go_integration_tests_total'),
      `cakupan gabungan ${pct(m, 'go_coverage_pct_with_integration')}${m.go_integration_flaky ? `; ${formatValue(m.go_integration_flaky)} uji lulus setelah diulang (*flaky*)` : ''}`,
    ],
    ['Komponen web', 'Vitest', ratio(m, 'web_tests_passed', 'web_tests_total'), 'halaman, komponen, format'],
    ['*End-to-end* API alur penuh', '`vertical-slice.sh`', ratio(m, 'e2e_passed', 'e2e_total'), 'bayar sampai sertifikat dan audit'],
    ['*End-to-end* peramban', 'Playwright', ratio(m, 'playwright_passed', 'playwright_total'), `alur peserta dan panitia, aksesibilitas (axe)${m.playwright_skipped ? `; ${formatValue(m.playwright_skipped)} dilewati (khusus HP)` : ''}`],
    ['Keamanan (`TestSecurity_*`)', '`go test`', ratio(m, 'security_tests_passed', 'security_tests_total'), 'OWASP API1, API3, API5; *replay* *callback*'],
  ];
  return mdTable(['Jenis uji', 'Alat', 'Lulus', 'Keterangan'], rows);
}

export const STATUS_LABEL = {
  implemented: 'Terimplementasi',
  partial: 'Sebagian',
  simulated: 'Disimulasikan',
  pending_manual: 'Menunggu langkah manual',
  not_implemented: 'Belum diimplementasikan',
};

export function loadClaims(p = path.join(LAPORAN, 'klaim.yaml')) {
  return readYaml(p).klaim || [];
}

/** Satu baris per kebutuhan: gabungan status klaim + bukti uji utama. */
export function claimsTable(claims = loadClaims()) {
  const ids = [];
  for (let i = 1; i <= 7; i++) ids.push(`FR-0${i}`);
  for (let i = 1; i <= 7; i++) ids.push(`NFR-0${i}`);
  const rows = [];
  for (const id of ids) {
    const cs = claims.filter((c) => (c.kebutuhan || []).includes(id));
    if (!cs.length) {
      rows.push([id, 'Belum dipetakan', '-']);
      continue;
    }
    const statuses = [...new Set(cs.map((c) => STATUS_LABEL[c.status] || c.status))];
    const labels = [...new Set(cs.map((c) => c.label).filter(Boolean))];
    const status = statuses.join('; ') + (labels.length ? ` (${labels.join('; ')})` : '');
    const tests = cs.flatMap((c) => (c.bukti || []).filter((b) => b.jenis === 'go-test').map((b) => b.nama));
    const bukti = [...new Set(tests)].slice(0, 2).map((t) => `\`${t}\``).join(', ') || '-';
    rows.push([id, status, bukti]);
  }
  return mdTable(['Kebutuhan', 'Status', 'Bukti uji utama'], rows);
}

/** Rentang ID berurutan: FR-01, FR-02, FR-03 -> "FR-01 sampai FR-03". */
export function compressIds(ids) {
  const out = [];
  let i = 0;
  while (i < ids.length) {
    let j = i;
    const [p, n] = ids[i].split('-');
    while (j + 1 < ids.length && ids[j + 1].split('-')[0] === p && Number(ids[j + 1].split('-')[1]) === Number(n) + (j + 1 - i)) j++;
    out.push(j - i >= 2 ? `${ids[i]} sampai ${ids[j]}` : ids.slice(i, j + 1).join(', '));
    i = j + 1;
  }
  return out.join(', ');
}

/** Ringkasan status per kebutuhan dalam kalimat (hemat ruang dibanding tabel). */
export function claimsSummary(claims = loadClaims()) {
  const ids = [];
  for (let i = 1; i <= 7; i++) ids.push(`FR-0${i}`);
  for (let i = 1; i <= 7; i++) ids.push(`NFR-0${i}`);
  const rank = ['not_implemented', 'pending_manual', 'simulated', 'partial', 'implemented'];
  const groups = new Map();
  const notes = new Map(); // id klaim -> { ids, teks }
  for (const id of ids) {
    const cs = claims.filter((c) => (c.kebutuhan || []).includes(id));
    if (!cs.length) {
      if (!groups.has('unmapped')) groups.set('unmapped', []);
      groups.get('unmapped').push(id);
      continue;
    }
    // status kebutuhan = klaim utama (terbaik); klaim pelengkap berstatus lain menjadi catatan
    const best = cs.reduce((a, c) => (rank.indexOf(c.status) > rank.indexOf(a.status) ? c : a));
    if (!groups.has(best.status)) groups.set(best.status, []);
    groups.get(best.status).push(id);
    for (const c of cs) {
      if (c.status === best.status) continue;
      if (!notes.has(c.id)) notes.set(c.id, { ids: [], teks: `${c.ringkas || c.klaim} ${STATUS_LABEL[c.status].toLowerCase()}`, label: c.label });
      notes.get(c.id).ids.push(id);
    }
  }
  const parts = [];
  for (const st of [...rank].reverse()) if (groups.has(st)) parts.push(`${STATUS_LABEL[st]}: ${compressIds(groups.get(st))}`);
  if (groups.has('unmapped')) parts.push(`Belum dipetakan: ${compressIds(groups.get('unmapped'))}`);
  const n = [...notes.values()].map((x) => `${x.teks} (${x.ids.join(', ')}${x.label ? `; ${x.label}` : ''})`);
  return `${parts.join('. ')}.${n.length ? ` Pengecualian: ${n.join('; ')}.` : ''}`;
}

// NIST SP 800-30 Rev. 1, Tabel I-2: tingkat risiko dari kemungkinan (baris) x dampak (kolom).
export const SCALE = ['sangat_rendah', 'rendah', 'sedang', 'tinggi', 'sangat_tinggi'];
export const SCALE_LABEL = { sangat_rendah: 'Sangat rendah', rendah: 'Rendah', sedang: 'Sedang', tinggi: 'Tinggi', sangat_tinggi: 'Sangat tinggi' };
const RISK_MATRIX = {
  sangat_tinggi: ['sangat_rendah', 'rendah', 'sedang', 'tinggi', 'sangat_tinggi'],
  tinggi: ['sangat_rendah', 'rendah', 'sedang', 'tinggi', 'sangat_tinggi'],
  sedang: ['sangat_rendah', 'rendah', 'sedang', 'sedang', 'tinggi'],
  rendah: ['sangat_rendah', 'rendah', 'rendah', 'rendah', 'sedang'],
  sangat_rendah: ['sangat_rendah', 'sangat_rendah', 'sangat_rendah', 'rendah', 'rendah'],
};

export function riskLevel(kemungkinan, dampak) {
  const row = RISK_MATRIX[kemungkinan];
  const col = SCALE.indexOf(dampak);
  if (!row || col < 0) throw new Error(`Skala risiko tidak dikenal: ${kemungkinan} x ${dampak}`);
  return row[col];
}

export function loadRisks(p = path.join(LAPORAN, 'risiko.yaml')) {
  return readYaml(p).risiko || [];
}

export function riskTable(risks = loadRisks()) {
  const rows = risks.map((r) => [
    r.id,
    r.ancaman,
    SCALE_LABEL[r.kemungkinan],
    SCALE_LABEL[r.dampak],
    SCALE_LABEL[riskLevel(r.kemungkinan, r.dampak)],
    r.mitigasi.map((x) => `${x.label}: ${x.teks}.`).join(' '),
  ]);
  return mdTable(['ID', 'Ancaman', 'K', 'D', 'Risiko', 'Mitigasi'], rows);
}

export function drawioTable() {
  const readme = path.join(DOCS, 'diagrams', 'README.md');
  const rows = [];
  if (fs.existsSync(readme)) {
    for (const line of fs.readFileSync(readme, 'utf8').split('\n')) {
      const m = line.match(/^\| (G\d\.\d|L\.\d) \| `([^`]+)` \| ([^|]+) \| ([^|]+) \| (.+) \|$/);
      if (m) rows.push([m[1], `\`${m[2]}\``, m[5].trim()]);
    }
  }
  return mdTable(['Kode', 'Berkas', 'Isi'], rows);
}

const DRAWIO_SHORT = {
  'G2.1': 'BPMN *as-is*',
  'G3.1': '*blueprint* dan level integrasi',
  'G3.2': '*context map* dan ACL',
  'G3.3': '*sequence* alur utama',
  'G3.4': 'topologi *deployment* dan segmentasi jaringan',
  'G4.1': '*roadmap*',
  'L.1': 'ERD ringkas',
};

/** Daftar berkas .drawio sebagai satu kalimat (hemat ruang Lampiran). */
export function drawioList(dir = path.join(DOCS, 'diagrams')) {
  const files = fs.existsSync(dir) ? fs.readdirSync(dir).filter((f) => f.endsWith('.drawio')).sort() : [];
  // Ringkas: kode saja; G3.4 diberi keterangan karena tidak disisipkan di naskah.
  const items = files.map((f) => {
    const code = f.replace(/\.drawio$/, '');
    return code === 'G3.4' ? `\`${f}\` (${DRAWIO_SHORT[code]})` : `\`${f}\``;
  });
  return items.length > 1 ? `${items.slice(0, -1).join(', ')}, dan ${items[items.length - 1]}.` : `${items.join('')}.`;
}

export function expandGenerated(md, ctx) {
  return md.replace(/<!--\s*GEN:([a-z-]+)\s*-->/g, (all, name) => {
    switch (name) {
      case 'endpoint-table':
        return endpointTable(ctx.ops);
      case 'test-table':
        return testTable(ctx.metrics);
      case 'claims-table':
        return claimsTable(ctx.claims);
      case 'claims-summary':
        return claimsSummary(ctx.claims);
      case 'risk-table':
        return riskTable(ctx.risks);
      case 'drawio-table':
        return drawioTable();
      case 'drawio-list':
        return drawioList();
      default:
        throw new Error(`GEN tidak dikenal: ${name}`);
    }
  });
}
