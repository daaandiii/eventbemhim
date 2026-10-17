// Render motion segments to MP4 (and contact sheets) with Playwright + ffmpeg.
//
//   node docs/demo/video/render.mjs                       # all segments, full render
//   node docs/demo/video/render.mjs pembuka bab1          # selected segments
//   node docs/demo/video/render.mjs --sheet arsitektur    # contact sheet PNG only
//   flags: --no-music (SFX only)  --silent (no audio)  --out <dir>
//
// Output (default artifacts/video/):
//   master/<seg>_master.mov  H.264 High 4:4:4 CRF 12 + PCM 24-bit (for editing)
//   <seg>.mp4                H.264 yuv420p CRF 18 + AAC 192k, +faststart (delivery)
//   audio/<seg>.{music,sfx,mix}.wav, sheet/<seg>.png
import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import { spawn, spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const REPO = path.resolve(HERE, '../../..');
const require = createRequire(path.join(REPO, 'web/package.json'));
const { chromium } = require('playwright');

const ALL = ['pembuka', 'arsitektur', 'bab1', 'bab2', 'bab3', 'bab4', 'bab5', 'penutup'];
const args = process.argv.slice(2);
const flag = (f) => args.includes(f);
const outIdx = args.indexOf('--out');
const OUT = outIdx >= 0 ? path.resolve(args[outIdx + 1]) : path.join(REPO, 'artifacts/video');
const segs = args.filter((a, i) => !a.startsWith('--') && args[i - 1] !== '--out');
const SEGS = segs.length ? segs : ALL;
const SHEET = flag('--sheet');
const FFMPEG = process.env.FFMPEG || 'ffmpeg';
for (const d of ['', 'master', 'audio', 'sheet', 'tmp']) fs.mkdirSync(path.join(OUT, d), { recursive: true });

const MIME = { '.html': 'text/html', '.js': 'text/javascript', '.mjs': 'text/javascript', '.woff2': 'font/woff2', '.png': 'image/png', '.css': 'text/css' };
const server = http.createServer((req, res) => {
  const p = path.normalize(decodeURIComponent(new URL(req.url, 'http://x').pathname));
  const f = path.join(REPO, p);
  const allowed = [path.join(REPO, 'docs/demo/video'), path.join(REPO, 'web/node_modules/@fontsource'), path.join(REPO, 'docs/laporan/img')];
  if (!allowed.some(a => f.startsWith(a)) || !fs.existsSync(f)) { res.writeHead(404); res.end(); return; }
  res.writeHead(200, { 'content-type': MIME[path.extname(f)] || 'application/octet-stream' });
  fs.createReadStream(f).pipe(res);
});
await new Promise(r => server.listen(0, '127.0.0.1', r));
const PORT = server.address().port;

async function launch() {
  try { return await chromium.launch({ channel: 'chrome' }); } catch (e) { /* fall through */ }
  const base = path.join(process.env.HOME, 'Library/Caches/ms-playwright');
  const dir = fs.readdirSync(base).filter(d => /^chromium-\d+$/.test(d)).sort().pop();
  const exe = path.join(base, dir, 'chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing');
  return chromium.launch({ executablePath: exe });
}
const browser = await launch();
const page = await browser.newPage({ viewport: { width: 1920, height: 1080 }, deviceScaleFactor: 1 });
page.on('pageerror', e => console.error('[page]', e.message));

function run(cmd, a, opts = {}) {
  const r = spawnSync(cmd, a, { encoding: 'utf8', maxBuffer: 1 << 26, ...opts });
  if (r.status !== 0) { console.error(r.stderr?.slice(-3000)); throw new Error(`${cmd} failed`); }
  return r;
}

async function open(seg) {
  await page.goto(`http://127.0.0.1:${PORT}/docs/demo/video/index.html?seg=${seg}`);
  await page.waitForFunction(() => window.__ready === true, null, { timeout: 30000 });
  return page.evaluate(() => window.SEGINFO);
}
async function frame(t) {
  await page.evaluate((t) => window.seek(t), t);
  return page.screenshot({ type: 'png', animations: 'disabled' });
}

async function sheet(seg) {
  const info = await open(seg);
  // render out of order on purpose (seek-safety check)
  const times = [...info.sheet].reverse();
  const tmp = path.join(OUT, 'tmp', seg); fs.rmSync(tmp, { recursive: true, force: true }); fs.mkdirSync(tmp, { recursive: true });
  const files = [];
  for (const t of times) {
    const buf = await frame(t);
    const idx = info.sheet.indexOf(t);
    const f = path.join(tmp, `f${String(idx).padStart(3, '0')}.png`);
    fs.writeFileSync(f, buf); files.push(f);
  }
  const cols = 4, rowsN = Math.ceil(info.sheet.length / cols);
  const labels = info.sheet.map((t, i) => `[${i}:v]scale=640:360[v${i}]`).join(';');
  const inputs = info.sheet.flatMap((_, i) => ['-i', path.join(tmp, `f${String(i).padStart(3, '0')}.png`)]);
  const pad = rowsN * cols - info.sheet.length;
  let graph = labels + ';';
  const vs = info.sheet.map((_, i) => `[v${i}]`);
  for (let i = 0; i < pad; i++) { graph += `color=black:s=640x360:d=1[p${i}];`; vs.push(`[p${i}]`); }
  graph += `${vs.join('')}xstack=inputs=${vs.length}:layout=${Array.from({ length: vs.length }, (_, i) => `${(i % cols) * 640}_${Math.floor(i / cols) * 360}`).join('|')}[out]`;
  const out = path.join(OUT, 'sheet', `${seg}.png`);
  run(FFMPEG, ['-y', '-loglevel', 'error', ...inputs, '-filter_complex', graph, '-map', '[out]', '-frames:v', '1', out]);
  console.log('sheet', out);
}

function loudnorm(inWav, outWav) {
  const r = spawnSync(FFMPEG, ['-hide_banner', '-i', inWav, '-af', 'loudnorm=I=-14:TP=-1:LRA=11:print_format=json', '-f', 'null', '-'], { encoding: 'utf8' });
  const m = r.stderr.match(/\{[\s\S]*\}/);
  const j = JSON.parse(m[0]);
  const af = `loudnorm=I=-14:TP=-1:LRA=11:measured_I=${j.input_i}:measured_TP=${j.input_tp}:measured_LRA=${j.input_lra}:measured_thresh=${j.input_thresh}:offset=${j.target_offset}:linear=true,aresample=48000`;
  run(FFMPEG, ['-y', '-loglevel', 'error', '-i', inWav, '-af', af, '-c:a', 'pcm_s24le', outWav]);
}

async function render(seg) {
  const info = await open(seg);
  const n = Math.round(info.dur * info.fps);
  const vtmp = path.join(OUT, 'tmp', `${seg}_video.mov`);
  const ff = spawn(FFMPEG, ['-y', '-loglevel', 'error', '-f', 'image2pipe', '-framerate', String(info.fps), '-c:v', 'png', '-i', '-',
    '-c:v', 'libx264', '-preset', 'slow', '-crf', '12', '-pix_fmt', 'yuv444p', '-profile:v', 'high444', '-r', String(info.fps), vtmp], { stdio: ['pipe', 'inherit', 'inherit'] });
  const done = new Promise((res, rej) => ff.on('close', c => c === 0 ? res() : rej(new Error('ffmpeg ' + c))));
  const t0 = Date.now();
  for (let i = 0; i < n; i++) {
    const buf = await frame(i / info.fps);
    if (!ff.stdin.write(buf)) await new Promise(r => ff.stdin.once('drain', r));
    if (i % 60 === 0) process.stdout.write(`\r${seg} ${i}/${n} ${((Date.now() - t0) / 1000).toFixed(0)}s`);
  }
  ff.stdin.end(); await done;
  process.stdout.write(`\r${seg} ${n}/${n} frames done\n`);

  const master = path.join(OUT, 'master', `${seg}_master.mov`);
  const deliver = path.join(OUT, `${seg}.mp4`);
  if (flag('--silent')) {
    run(FFMPEG, ['-y', '-loglevel', 'error', '-i', vtmp, '-c', 'copy', master]);
    run(FFMPEG, ['-y', '-loglevel', 'error', '-i', vtmp, '-c:v', 'libx264', '-preset', 'slow', '-crf', '18', '-pix_fmt', 'yuv420p', '-profile:v', 'high', '-movflags', '+faststart', deliver]);
  } else {
    const cueFile = path.join(OUT, 'audio', `${seg}.cues.json`);
    fs.writeFileSync(cueFile, JSON.stringify(info));
    const base = path.join(OUT, 'audio', seg);
    run('python3', [path.join(HERE, 'audio.py'), cueFile, base].concat(flag('--no-music') ? ['--no-music'] : []));
    const mix = `${base}.mix.wav`, norm = `${base}.norm.wav`;
    loudnorm(mix, norm);
    run(FFMPEG, ['-y', '-loglevel', 'error', '-i', vtmp, '-i', norm, '-map', '0:v', '-map', '1:a', '-c:v', 'copy', '-c:a', 'pcm_s24le', '-shortest', master]);
    run(FFMPEG, ['-y', '-loglevel', 'error', '-i', vtmp, '-i', norm, '-map', '0:v', '-map', '1:a', '-c:v', 'libx264', '-preset', 'slow', '-crf', '18', '-pix_fmt', 'yuv420p', '-profile:v', 'high', '-c:a', 'aac', '-b:a', '192k', '-movflags', '+faststart', '-shortest', deliver]);
  }
  fs.rmSync(vtmp, { force: true });
  console.log('wrote', deliver);
}

try {
  for (const s of SEGS) { if (SHEET) await sheet(s); else await render(s); }
} finally {
  await browser.close(); server.close();
}
