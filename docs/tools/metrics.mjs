#!/usr/bin/env node
// metrics.mjs: baca artefak mesin (go test -json, coverprofile, vitest json, Playwright json, log e2e)
// lalu tulis docs/laporan/metrics.json. Angka laporan {{m.*}} hanya boleh berasal dari berkas ini.
//
//   node metrics.mjs [--artifacts <dir>] [--out <file>]
//
// Direktori artefak bawaan: <repo>/artifacts (bisa diganti ARTIFACTS_DIR). Nama berkas yang dikenali:
//   go-test-*.json        aliran `go test -json` (nama memuat "integration" = uji integrasi)
//   go-test-*rerun*.json  ulangan uji yang gagal di run utama; lulus = flaky (dihitung lulus, dicatat di
//                         m.go_flaky_tests dan flaky_lulus_saat_diulang)
//   cover-*.out           `-coverprofile` (cover-backend.out, cover-absensi.out)
//   vitest*.json          `vitest run --reporter=json`
//   playwright*.json      reporter JSON Playwright
//   e2e-*.log             keluaran scripts/e2e/vertical-slice.sh ("Ringkasan: N PASS, M FAIL")
// Metrik yang artefaknya tidak ada ditulis null (laporan menampilkan "belum diukur").
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { REPO, LAPORAN, loadOpenApiOps } from './lib/common.mjs';

export function parseGoTestJson(text) {
  const last = new Map(); // key pkg\0test -> action
  const pkgs = new Map();
  for (const line of text.split('\n')) {
    const s = line.trim();
    if (!s.startsWith('{')) continue;
    let ev;
    try {
      ev = JSON.parse(s);
    } catch {
      continue;
    }
    if (!['pass', 'fail', 'skip'].includes(ev.Action)) continue;
    if (ev.Test) last.set(`${ev.Package}\0${ev.Test}`, ev.Action);
    else if (ev.Package) pkgs.set(ev.Package, ev.Action);
  }
  const r = { total: 0, passed: 0, failed: 0, skipped: 0, subPassed: 0, subTotal: 0, security: { total: 0, passed: 0 }, packages: pkgs.size, packagesFailed: 0, names: {} };
  for (const a of pkgs.values()) if (a === 'fail') r.packagesFailed++;
  for (const [key, action] of last) {
    const test = key.split('\0')[1];
    r.names[test] = action;
    if (test.includes('/')) {
      r.subTotal++;
      if (action === 'pass') r.subPassed++;
      continue;
    }
    r.total++;
    if (action === 'pass') r.passed++;
    else if (action === 'fail') r.failed++;
    else r.skipped++;
    if (/^TestSecurity_/.test(test)) {
      r.security.total++;
      if (action === 'pass') r.security.passed++;
    }
  }
  return r;
}

/** Aksi terakhir per uji tingkat atas (paket + nama uji, tanpa subtes). */
export function goTopLevelActions(text) {
  const out = new Map();
  for (const line of text.split('\n')) {
    if (!line.startsWith('{')) continue;
    let ev;
    try {
      ev = JSON.parse(line);
    } catch {
      continue;
    }
    if (!ev.Test || ev.Test.includes('/') || !['pass', 'fail', 'skip'].includes(ev.Action)) continue;
    out.set(`${ev.Package}\0${ev.Test}`, ev.Action);
  }
  return out;
}

/** Cakupan pernyataan dari coverprofile (blok duplikat digabung, ambil hitungan terbesar). */
export function parseCoverProfile(text) {
  const blocks = new Map();
  for (const line of text.split('\n')) {
    const m = line.match(/^(.+:\d+\.\d+,\d+\.\d+) (\d+) (\d+)$/);
    if (!m) continue;
    const prev = blocks.get(m[1]);
    const stmts = Number(m[2]);
    const count = Number(m[3]);
    if (!prev || count > prev.count) blocks.set(m[1], { stmts, count });
  }
  let total = 0;
  let covered = 0;
  for (const b of blocks.values()) {
    total += b.stmts;
    if (b.count > 0) covered += b.stmts;
  }
  return { total, covered, pct: total ? Math.round((covered / total) * 1000) / 10 : null };
}

export function parseVitest(json) {
  return { total: json.numTotalTests ?? null, passed: json.numPassedTests ?? null, failed: json.numFailedTests ?? null };
}

export function parsePlaywright(json) {
  const s = json.stats || {};
  const passed = (s.expected ?? 0) + (s.flaky ?? 0);
  return { total: passed + (s.unexpected ?? 0) + (s.skipped ?? 0), passed, failed: s.unexpected ?? 0, skipped: s.skipped ?? 0 };
}

export function parseE2eLog(text) {
  const m = [...text.matchAll(/Ringkasan:\s*(\d+)\s*PASS,\s*(\d+)\s*FAIL/g)].pop();
  if (!m) return null;
  return { passed: Number(m[1]), failed: Number(m[2]), total: Number(m[1]) + Number(m[2]) };
}

function gitCommit() {
  try {
    return execFileSync('git', ['-C', REPO, 'rev-parse', 'HEAD'], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).trim();
  } catch {
    return null;
  }
}

export function collectMetrics(artifactsDir) {
  const files = fs.existsSync(artifactsDir) ? fs.readdirSync(artifactsDir).sort() : [];
  const used = [];
  const m = {
    go_tests_total: null, go_tests_passed: null, go_tests_failed: null, go_subtests_passed: null, go_packages: null,
    go_integration_tests_total: null, go_integration_tests_passed: null,
    go_coverage_pct: null, go_coverage_pct_backend: null, go_coverage_pct_absensi: null, go_coverage_pct_with_integration: null,
    web_tests_total: null, web_tests_passed: null,
    playwright_total: null, playwright_passed: null, playwright_skipped: null,
    e2e_total: null, e2e_passed: null,
    security_tests_total: null, security_tests_passed: null,
    go_flaky_tests: null, go_integration_flaky: null,
    tests_total_all: null, tests_passed_all: null,
    openapi_ops_core: null, openapi_ops_absensi: null, openapi_ops_total: null, openapi_report_ops: null,
  };
  const testNames = {};
  const cov = { total: 0, covered: 0 };
  const covInt = { total: 0, covered: 0 };
  const add = (k, v) => { m[k] = (m[k] ?? 0) + v; };
  const unitActions = new Map(); // paket\0uji -> aksi pada run unit
  const integrationRuns = [];
  const reruns = []; // go-test-*rerun*.json: ulangan uji yang gagal (dicatat sebagai flaky bila lulus)
  const flaky = [];
  const security = new Map(); // nama uji -> aksi terakhir (unit dan integrasi digabung)
  for (const f of files) {
    const p = path.join(artifactsDir, f);
    if (/^go-test-.*rerun.*\.json$/.test(f)) {
      reruns.push({ text: fs.readFileSync(p, 'utf8'), integration: f.includes('integration') });
      used.push(f);
    } else if (/^go-test-.*\.json$/.test(f)) {
      const text = fs.readFileSync(p, 'utf8');
      const r = parseGoTestJson(text);
      for (const [name, action] of Object.entries(r.names)) testNames[name] = testNames[name] === 'fail' ? 'fail' : action;
      for (const [name, action] of Object.entries(r.names)) {
        if (/^TestSecurity_[^/]*$/.test(name)) security.set(name, security.get(name) === 'fail' ? 'fail' : action);
      }
      if (f.includes('integration')) {
        integrationRuns.push(text);
      } else {
        for (const [k, a] of goTopLevelActions(text)) unitActions.set(k, a);
        add('go_tests_total', r.total);
        add('go_tests_passed', r.passed);
        add('go_tests_failed', r.failed);
        add('go_subtests_passed', r.subPassed);
        add('go_packages', r.packages);
      }
      used.push(f);
    } else if (/^cover-.*\.out$/.test(f)) {
      const r = parseCoverProfile(fs.readFileSync(p, 'utf8'));
      const which = f.replace(/^cover-|\.out$/g, '');
      if (which.includes('integration')) {
        covInt.total += r.total;
        covInt.covered += r.covered;
      } else {
        cov.total += r.total;
        cov.covered += r.covered;
        if (which === 'backend' || which === 'absensi') m[`go_coverage_pct_${which}`] = r.pct;
      }
      used.push(f);
    } else if (/^vitest.*\.json$/.test(f)) {
      const r = parseVitest(JSON.parse(fs.readFileSync(p, 'utf8')));
      add('web_tests_total', r.total ?? 0);
      add('web_tests_passed', r.passed ?? 0);
      used.push(f);
    } else if (/^playwright.*\.json$/.test(f)) {
      const r = parsePlaywright(JSON.parse(fs.readFileSync(p, 'utf8')));
      add('playwright_total', r.total);
      add('playwright_passed', r.passed);
      add('playwright_skipped', r.skipped);
      used.push(f);
    } else if (/^e2e-.*\.log$/.test(f)) {
      const r = parseE2eLog(fs.readFileSync(p, 'utf8'));
      if (r) {
        add('e2e_total', r.total);
        add('e2e_passed', r.passed);
        used.push(f);
      }
    }
  }
  if (cov.total) m.go_coverage_pct = Math.round((cov.covered / cov.total) * 1000) / 10;
  if (covInt.total) m.go_coverage_pct_with_integration = Math.round((covInt.covered / covInt.total) * 1000) / 10;
  // Uji integrasi dijalankan dengan -tags integration sehingga uji unit ikut jalan: hitung hanya yang baru.
  // Uji yang sama di beberapa berkas integrasi (mis. suite penuh + go-test-integration-security-*.json)
  // dihitung sekali; bila salah satu run gagal, uji dihitung gagal.
  const integration = new Map(); // paket\0uji -> aksi
  for (const text of integrationRuns) {
    for (const [k, action] of goTopLevelActions(text)) {
      if (unitActions.has(k)) continue;
      integration.set(k, integration.get(k) === 'fail' ? 'fail' : action);
    }
  }
  // Ulangan (rerun): uji yang gagal di run utama lalu lulus saat diulang dihitung lulus dan dicatat flaky
  // (setara status "flaky" Playwright). Uji yang tidak gagal di run utama tidak diubah.
  let flakyIntegration = 0;
  for (const { text, integration: isInt } of reruns) {
    for (const [k, action] of goTopLevelActions(text)) {
      if (action !== 'pass') continue;
      const name = k.split('\0')[1];
      if (isInt && integration.get(k) === 'fail') {
        integration.set(k, 'pass');
        flakyIntegration++;
      } else if (!isInt && unitActions.get(k) === 'fail') {
        unitActions.set(k, 'pass');
        add('go_tests_passed', 1);
        add('go_tests_failed', -1);
      } else continue;
      flaky.push(name);
      if (testNames[name] === 'fail') testNames[name] = 'pass';
      if (security.get(name) === 'fail') security.set(name, 'pass');
    }
  }
  if (unitActions.size || integration.size) {
    m.go_flaky_tests = flaky.length;
    m.go_integration_flaky = flakyIntegration;
  }
  if (integration.size) {
    m.go_integration_tests_total = integration.size;
    m.go_integration_tests_passed = [...integration.values()].filter((a) => a === 'pass').length;
  }
  if (security.size) {
    m.security_tests_total = security.size;
    m.security_tests_passed = [...security.values()].filter((a) => a === 'pass').length;
  }
  const parts = [
    [m.go_tests_total, m.go_tests_passed],
    [m.go_integration_tests_total, m.go_integration_tests_passed],
    [m.web_tests_total, m.web_tests_passed],
    [m.playwright_total, m.playwright_passed],
  ].filter(([t]) => t !== null);
  if (parts.length) {
    m.tests_total_all = parts.reduce((a, [t]) => a + t, 0);
    m.tests_passed_all = parts.reduce((a, [, p]) => a + p, 0);
    // Uji yang sengaja dilewati (mis. uji khusus viewport HP pada project desktop) tetap masuk total;
    // dilaporkan terpisah agar selisih total dan lulus tidak terbaca sebagai kegagalan.
    m.tests_skipped_all = (m.playwright_skipped ?? 0);
    m.tests_failed_all = m.tests_total_all - m.tests_passed_all - m.tests_skipped_all;
  }
  const ops = loadOpenApiOps();
  if (ops.length) {
    m.openapi_ops_core = ops.filter((o) => o.sistem === 'Inti').length;
    m.openapi_ops_absensi = ops.filter((o) => o.sistem === 'Absensi').length;
    m.openapi_ops_total = ops.length;
    m.openapi_report_ops = ops.filter((o) => o.report).length;
  }
  return { m, used, testNames, flaky };
}

function main() {
  const args = process.argv.slice(2);
  const get = (flag) => {
    const i = args.indexOf(flag);
    return i >= 0 ? args[i + 1] : undefined;
  };
  const artifactsDir = path.resolve(get('--artifacts') || process.env.ARTIFACTS_DIR || path.join(REPO, 'artifacts'));
  const out = path.resolve(get('--out') || path.join(LAPORAN, 'metrics.json'));
  const { m, used, testNames, flaky } = collectMetrics(artifactsDir);
  const rel = path.relative(REPO, artifactsDir);
  const doc = {
    _meta: {
      deskripsi: 'Dibangkitkan docs/tools/metrics.mjs dari artefak mesin. Jangan disunting manual.',
      null_berarti: 'artefak belum ada; laporan menulis "belum diukur"',
    },
    measured_at: new Date().toISOString(),
    source_commit: gitCommit(),
    artifacts_dir: rel.startsWith('..') ? artifactsDir : rel,
    sumber: used,
    m,
    flaky_lulus_saat_diulang: flaky,
    tests: testNames,
  };
  fs.writeFileSync(out, JSON.stringify(doc, null, 2) + '\n');
  const unmeasured = Object.entries(m).filter(([, v]) => v === null).map(([k]) => k);
  console.log(`metrics: ${used.length} artefak dari ${doc.artifacts_dir} -> ${path.relative(REPO, out)}`);
  if (unmeasured.length) console.log(`metrics: belum diukur: ${unmeasured.join(', ')}`);
}

if (import.meta.url === `file://${process.argv[1]}`) main();
