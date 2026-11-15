// Rakit video demo final: segmen motion graphic + rekaman layar nyata + caption lower-third + musik.
//
//   node docs/demo/video/assemble.mjs [--run artifacts/video/rec/run] [--draft] [--sheet-only] [--pc]
//
// --pc: segmen papercut (docs/demo/papercut, render ke artifacts/video/pc/<seg>.mp4) menggantikan segmen
// motion, ditambah narasi dari artifacts/video/pc/vo/place.json (tools/plan_vo.py); musik diredam di bawah
// suara (sidechain). Keluaran: Demo_Kelompok3_EventBEMHIM_v2.mp4.
//
// Masukan:
//   artifacts/video/{pembuka,arsitektur,bab1..bab5,penutup}.mp4   (render.mjs)
//   <run>/timeline.json + <run>/frames/<rekaman>/*.jpg + <run>/assets (record-demo.mjs)
// Keluaran:
//   artifacts/video/Demo_Kelompok3_EventBEMHIM.mp4  H.264 High yuv420p 1920x1080 30fps, ~8 Mbps 2-pass,
//   AAC 192k, +faststart, loudnorm -14 LUFS (dua tahap, TP -1 dB)
//   <run>/build/  (klip antara, PNG caption, audio per bagian), artifacts/video/sheet/final_*.png
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const REPO = path.resolve(HERE, '../../..');
const require = createRequire(path.join(REPO, 'web/package.json'));
const { chromium } = require('playwright');

const args = process.argv.slice(2);
const opt = (k, d) => { const i = args.indexOf(k); return i >= 0 ? args[i + 1] : d; };
const RUN = path.resolve(opt('--run', path.join(REPO, 'artifacts/video/rec/run')));
const VID = path.join(REPO, 'artifacts/video');
const BUILD = path.join(RUN, 'build');
const DRAFT = args.includes('--draft');
const SHEET_ONLY = args.includes('--sheet-only');
const PC = args.includes('--pc');
const FINAL = path.join(VID, PC ? 'Demo_Kelompok3_EventBEMHIM_v2.mp4' : 'Demo_Kelompok3_EventBEMHIM.mp4');
fs.mkdirSync(BUILD, { recursive: true });
fs.mkdirSync(path.join(VID, 'sheet'), { recursive: true });

const FPS = 30;
const W = 1920, H = 1080;
const INK = '0x0F2A22';
const TL = JSON.parse(fs.readFileSync(path.join(RUN, 'timeline.json'), 'utf8'));
const SECTION_META = {
  s1: { no: '01', title: 'Daftar dan bayar' },
  s2: { no: '02', title: 'Tiket terbit' },
  s3: { no: '03', title: 'Scan QR di gerbang' },
  s4: { no: '04', title: 'Hadir dan sertifikat' },
  s5: { no: '05', title: 'View 360 dan audit trail' },
};

function run(cmd, a, { quiet = true } = {}) {
  const r = spawnSync(cmd, a, { encoding: 'utf8', maxBuffer: 1 << 28 });
  if (r.status !== 0) { console.error((r.stderr || '').slice(-3000)); throw new Error(`${cmd} gagal`); }
  if (!quiet) process.stdout.write(r.stdout);
  return r;
}
const ff = (a) => run('ffmpeg', ['-hide_banner', '-y', '-v', 'error', ...a]);
const probeDur = (f) => parseFloat(run('ffprobe', ['-v', 'error', '-show_entries', 'format=duration', '-of', 'csv=p=0', f]).stdout);
const r3 = (x) => Math.round(x * 1000) / 1000;
const snap = (x) => Math.round(x * FPS) / FPS; // ke batas frame

// ---------------------------------------------------------------- tata letak layar terbelah (bagian 03)
const GATE = {
  phone: { x: 266, y: 104, w: 370, h: 760 }, // 800x1640 -> 370x760
  panel: { x: 706, y: 104, w: 948, h: 760 }, // 1347x1080 -> 948x760 (lebar genap untuk yuv420p)
};

// ---------------------------------------------------------------- PNG grafis (caption, chip, overlay, latar)
function fontFace() {
  const f = (pkg, file) => fs.readFileSync(path.join(REPO, 'web/node_modules/@fontsource', pkg, 'files', file)).toString('base64');
  const face = (fam, w, b64) => `@font-face{font-family:'${fam}';font-weight:${w};src:url(data:font/woff2;base64,${b64}) format('woff2');}`;
  return [
    face('Jakarta', 500, f('plus-jakarta-sans', 'plus-jakarta-sans-latin-500-normal.woff2')),
    face('Jakarta', 700, f('plus-jakarta-sans', 'plus-jakarta-sans-latin-700-normal.woff2')),
    face('Jakarta', 800, f('plus-jakarta-sans', 'plus-jakarta-sans-latin-800-normal.woff2')),
    face('Bricolage', 800, f('bricolage-grotesque', 'bricolage-grotesque-latin-800-normal.woff2')),
    face('Mono', 600, f('jetbrains-mono', 'jetbrains-mono-latin-600-normal.woff2')),
  ].join('\n');
}
const CSS = `${fontFace()}
:root{--ink:#0F2A22;--ink2:#163A2F;--teal:#0A6370;--teal3:#0D7888;--lime:#D4F06A;--bg:#F2F6F5;--mist:#DCE7E4;--amber:#F5C451}
*{box-sizing:border-box;margin:0;padding:0}
html,body{width:1920px;height:1080px;background:transparent;overflow:hidden;font-family:'Jakarta',sans-serif;-webkit-font-smoothing:antialiased}
.lt{position:absolute;left:72px;bottom:60px;max-width:1240px;display:flex;align-items:stretch;filter:drop-shadow(0 18px 30px rgba(4,16,12,.35))}
.lt .bar{width:12px;border-radius:12px 0 0 12px;background:var(--lime)}
.lt .box{background:rgba(15,42,34,.95);border-radius:0 20px 20px 0;padding:20px 34px 24px 26px;box-shadow:9px 9px 0 var(--teal)}
.lt .k{font-weight:800;font-size:19px;letter-spacing:.2em;text-transform:uppercase;color:var(--lime);display:flex;gap:14px;align-items:center;margin-bottom:9px}
.lt .k b{font-family:'Bricolage';font-size:22px;letter-spacing:0;color:var(--ink);background:var(--lime);border-radius:8px;padding:1px 9px 3px}
.lt .t{font-weight:700;font-size:35px;line-height:1.22;color:var(--bg);letter-spacing:-.005em}
.lt.honest .bar{background:var(--amber)}
.lt.honest .box{box-shadow:9px 9px 0 #8A5A0B}
.lt.honest .k{color:var(--amber)}
.lt.honest .k b{background:var(--amber)}
.chip{position:absolute;right:22px;top:5px;display:flex;align-items:center;gap:9px;background:rgba(15,42,34,.95);color:var(--bg);font-weight:700;font-size:14px;letter-spacing:.08em;text-transform:uppercase;padding:5px 13px 5px 10px;border-radius:999px;border:1.5px solid rgba(212,240,106,.6)}
.chip i{width:10px;height:10px;border-radius:50%;background:#FF5A4F;box-shadow:0 0 0 4px rgba(255,90,79,.25)}
.chip span{color:var(--lime);font-weight:800}
.term{position:absolute;right:90px;top:250px;width:900px;border-radius:18px;overflow:hidden;background:#0B1F19;box-shadow:12px 12px 0 var(--teal),0 30px 60px rgba(0,0,0,.45);border:2px solid #1E4A3D}
.term .hd{display:flex;align-items:center;gap:10px;padding:14px 18px;background:#163A2F;color:#B9CCC6;font-size:17px;font-weight:700}
.term .hd i{width:13px;height:13px;border-radius:50%;display:inline-block}
.term .bd{padding:22px 26px 26px;font-family:'Mono';font-size:23px;line-height:1.6;color:#DCE7E4;white-space:pre-wrap}
.term .p{color:var(--lime)} .term .ok{color:#7FE3A0} .term .c{color:#7C9A92}
.pdf{position:absolute;right:120px;top:120px;display:flex;flex-direction:column;align-items:flex-end;gap:14px}
.pdf .lbl{background:var(--ink);color:var(--bg);font-weight:700;font-size:20px;padding:10px 18px;border-radius:12px;border:2px solid var(--lime)}
.pdf img{height:640px;border-radius:10px;box-shadow:14px 14px 0 var(--teal),0 30px 60px rgba(0,0,0,.4);background:#fff}
.gate{position:absolute;inset:0;background:radial-gradient(ellipse 80% 70% at 50% 45%,#163A2F 0%,#0F2A22 60%,#0B1F19 100%)}
.gate .lab{position:absolute;font-weight:800;font-size:19px;letter-spacing:.2em;text-transform:uppercase;color:var(--lime);display:flex;gap:12px;align-items:center}
.gate .lab::before{content:'';width:40px;height:4px;border-radius:2px;background:currentColor}
.gate .sub{position:absolute;font-weight:500;font-size:19px;color:#B9CCC6}
.gate .bezel{position:absolute;border-radius:44px;background:#05110D;border:3px solid #2C5A4C;box-shadow:12px 12px 0 var(--teal)}
.gate .frame{position:absolute;border-radius:14px;background:#05110D;border:3px solid #2C5A4C;box-shadow:12px 12px 0 var(--teal)}
`;
const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

let browser;
async function png(html, file) {
  if (!browser) browser = await chromium.launch({ channel: 'chrome' });
  const page = await browser.newPage({ viewport: { width: W, height: H }, deviceScaleFactor: 1 });
  await page.setContent(`<!doctype html><html><head><meta charset="utf-8"><style>${CSS}</style></head><body>${html}</body></html>`);
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path: file, omitBackground: true });
  await page.close();
  return file;
}
const capHtml = (sec, c) => {
  const m = SECTION_META[sec];
  const kick = c.tone === 'honest' ? `<b>${m.no}</b>Catatan jujur` : `<b>${m.no}</b>${esc(m.title)}`;
  return `<div class="lt ${c.tone === 'honest' ? 'honest' : ''}"><div class="bar"></div><div class="box"><div class="k">${kick}</div><div class="t">${esc(c.text)}</div></div></div>`;
};
const chipHtml = () => `<div class="chip"><i></i><span>Rekaman nyata</span>stack lokal, Tripay sandbox</div>`;
const termHtml = (o) => `<div class="term"><div class="hd"><i style="background:#FF5F57"></i><i style="background:#FEBC2E"></i><i style="background:#28C840"></i>&nbsp;Terminal: tripaysim (keluaran asli, referensi disamarkan)</div><div class="bd"><span class="p">$</span> ${esc(o.cmd)}
<span class="c"># ambil detail transaksi dari Tripay sandbox, lalu kirim callback
# PAID bertanda tangan X-Callback-Signature (HMAC-SHA256)</span>
<span class="ok">${esc(o.out)}</span></div></div>`;
const pdfHtml = (o) => `<div class="pdf"><div class="lbl">${esc(o.label)}</div><img src="data:image/png;base64,${fs.readFileSync(path.join(RUN, o.file)).toString('base64')}"></div>`;
const gateHtml = () => {
  const { phone: p, panel: q } = GATE;
  return `<div class="gate">
  <div class="lab" style="left:${p.x - 12}px;top:${p.y - 70}px">HP petugas</div>
  <div class="sub" style="left:${p.x - 12}px;top:${p.y - 40}px">Pemindai sistem absensi mitra</div>
  <div class="lab" style="left:${q.x}px;top:${q.y - 70}px">Panel panitia</div>
  <div class="sub" style="left:${q.x}px;top:${q.y - 40}px">Layanan inti EventBEMHIM, kartu "Hadir sekarang" langsung</div>
  <div class="bezel" style="left:${p.x - 16}px;top:${p.y - 16}px;width:${p.w + 32}px;height:${p.h + 32}px"></div>
  <div class="frame" style="left:${q.x - 8}px;top:${q.y - 8}px;width:${q.w + 16}px;height:${q.h + 16}px"></div>
</div>`;
};

// ---------------------------------------------------------------- klip dari bingkai screencast
// Satu daftar ffconcat per bagian (semua interval disambung di tingkat bingkai, tanpa concat -c copy
// yang membuat cap waktu bergeser). Interval "hold" = bingkai beku (jeda tayang) selama hold detik.
const ivLen = (iv) => (iv.hold ?? (iv.b - iv.a));
function entries(rec, iv) {
  const frames = TL.recs[rec];
  if (!frames || !frames.length) throw new Error(`tidak ada bingkai untuk ${rec}`);
  const dir = path.join(RUN, 'frames', rec);
  let i = 0;
  while (i + 1 < frames.length && frames[i + 1][0] <= iv.a) i++;
  if (iv.hold) return [[path.join(dir, frames[i][1]), iv.hold]];
  const out = [];
  for (; i < frames.length; i++) {
    if (frames[i][0] >= iv.b) break;
    const t0 = Math.max(frames[i][0], iv.a);
    const t1 = Math.min(i + 1 < frames.length ? frames[i + 1][0] : iv.b, iv.b);
    if (t1 > t0) out.push([path.join(dir, frames[i][1]), t1 - t0]);
  }
  return out;
}
function encodeList(list, listFile, out, w, h, total) {
  const lines = ['ffconcat version 1.0'];
  for (const [f, d] of list) lines.push(`file '${f}'`, `duration ${d.toFixed(4)}`);
  lines.push(`file '${list.at(-1)[0]}'`);
  fs.writeFileSync(listFile, lines.join('\n') + '\n');
  ff(['-f', 'concat', '-safe', '0', '-i', listFile, '-vf',
    `fps=${FPS},scale=${w}:${h}:force_original_aspect_ratio=decrease:flags=lanczos:out_range=tv,pad='max(iw,${w})':'max(ih,${h})':(ow-iw)/2:(oh-ih)/2:color=${INK},crop=${w}:${h},setsar=1,format=yuv420p`,
    '-t', String(r3(total)), '-an', '-fps_mode', 'cfr', '-r', String(FPS), '-c:v', 'libx264', '-preset', DRAFT ? 'ultrafast' : 'veryfast', '-crf', '12', out]);
}
async function sectionClip(id, ivs, total, out) {
  if (ivs.every((iv) => iv.src !== 'gate')) {
    encodeList(ivs.flatMap((iv) => entries(iv.src, iv)), path.join(BUILD, `${id}_frames.txt`), out, W, H, total);
    return;
  }
  // layar terbelah: HP pemindai + panel panitia pada jam dinding yang sama
  const bg = await png(gateHtml(), path.join(BUILD, 'gate_bg.png'));
  const ph = path.join(BUILD, `${id}_phone.mp4`);
  const pn = path.join(BUILD, `${id}_panel.mp4`);
  encodeList(ivs.flatMap((iv) => entries('scanner', iv)), path.join(BUILD, `${id}_phone.txt`), ph, GATE.phone.w, GATE.phone.h, total);
  encodeList(ivs.flatMap((iv) => entries('panitia', iv)), path.join(BUILD, `${id}_panel.txt`), pn, GATE.panel.w, GATE.panel.h, total);
  ff(['-loop', '1', '-framerate', String(FPS), '-i', bg, '-i', ph, '-i', pn, '-filter_complex',
    `[0]format=yuv420p[bg];[bg][1]overlay=${GATE.phone.x}:${GATE.phone.y}[t];[t][2]overlay=${GATE.panel.x}:${GATE.panel.y},scale=out_range=tv,format=yuv420p`,
    '-t', String(r3(total)), '-an', '-fps_mode', 'cfr', '-r', String(FPS), '-c:v', 'libx264', '-preset', DRAFT ? 'ultrafast' : 'veryfast', '-crf', '12', out]);
}

// ---------------------------------------------------------------- audio
function normalize(inp, out, I, TP = -1) {
  const r = spawnSync('ffmpeg', ['-hide_banner', '-i', inp, '-af', `loudnorm=I=${I}:TP=${TP}:LRA=11:print_format=json`, '-f', 'null', '-'], { encoding: 'utf8' });
  const m = JSON.parse(r.stderr.slice(r.stderr.lastIndexOf('{'), r.stderr.lastIndexOf('}') + 1));
  ff(['-i', inp, '-af', `loudnorm=I=${I}:TP=${TP}:LRA=11:measured_I=${m.input_i}:measured_TP=${m.input_tp}:measured_LRA=${m.input_lra}:measured_thresh=${m.input_thresh}:offset=${m.target_offset}:linear=true,aresample=48000`,
    '-ar', '48000', '-ac', '2', '-c:a', 'pcm_s16le', out]);
  return m;
}
function sectionAudio(id, dur, cues) {
  const base = path.join(BUILD, `${id}_audio`);
  const info = { seg: id, dur, fps: FPS, cues, music: { bpm: 112, sections: [[0, dur, 1]], fadeOut: [dur - 1.4, dur] } };
  fs.writeFileSync(base + '.cues.json', JSON.stringify(info));
  run('python3', [path.join(HERE, 'audio.py'), base + '.cues.json', base]);
  // musik lembut di bawah rekaman + SFX klik halus; dinormalkan ke -18 LUFS (motion -14) agar terasa sebagai latar
  ff(['-i', base + '.music.wav', '-i', base + '.sfx.wav', '-filter_complex',
    '[0]lowpass=f=5200,volume=1.0[m];[1]volume=0.32[s];[m][s]amix=inputs=2:normalize=0:duration=first', '-c:a', 'pcm_s16le', base + '.raw.wav']);
  normalize(base + '.raw.wav', base + '.wav', -18);
  return base + '.wav';
}

// ---------------------------------------------------------------- satu bagian rekaman
async function buildSection(sec) {
  const id = sec.id;
  // peta jam dinding -> waktu keluaran
  const ivs = sec.iv;
  const offs = []; let acc = 0;
  for (const iv of ivs) { offs.push(acc); acc += ivLen(iv); }
  const total = snap(acc);
  const map = (t) => {
    for (let i = 0; i < ivs.length; i++) {
      if (t < ivs[i].a) return offs[i];
      if (t <= ivs[i].b) return offs[i] + (ivs[i].hold ? 0 : t - ivs[i].a);
    }
    return acc;
  };
  const joined = path.join(BUILD, `${id}_joined.mp4`);
  await sectionClip(id, ivs, total, joined);

  // caption: urut, tidak bertumpuk
  const caps = sec.caps.map((c) => ({ ...c, s: map(c.t) })).sort((x, y) => x.s - y.s);
  for (let i = 0; i < caps.length; i++) {
    const nxt = caps[i + 1];
    caps[i].s = Math.max(0.35, caps[i].s);
    caps[i].e = Math.min(caps[i].s + caps[i].dur, total - 0.45, nxt ? map(nxt.t) - 0.12 : Infinity);
    if (caps[i].e - caps[i].s < 2.6) console.warn(`  ! ${id} caption pendek (${(caps[i].e - caps[i].s).toFixed(1)} dtk): ${caps[i].text}`);
  }
  for (let i = caps.length - 1; i >= 0; i--) if (caps[i].e - caps[i].s < 0.8) caps.splice(i, 1);
  const ovs = sec.overlays.map((o) => ({ ...o, s: map(o.t) })).map((o) => ({ ...o, e: Math.min(o.s + o.dur, total - 0.4) }));

  // grafis
  const inputs = ['-i', joined];
  const fc = [];
  let last = '[0:v]';
  let n = 1;
  const addPng = (file, s, e, slide = true) => {
    const d = r3(e - s);
    inputs.push('-loop', '1', '-framerate', String(FPS), '-t', String(d), '-i', file);
    const lbl = `o${n}`;
    fc.push(`[${n}:v]format=rgba,fade=t=in:st=0:d=0.3:alpha=1,fade=t=out:st=${r3(Math.max(0, d - 0.3))}:d=0.3:alpha=1,setpts=PTS-STARTPTS+${r3(s)}/TB[${lbl}]`);
    const y = slide ? `'if(lt(t-${r3(s)},0.4),pow(1-(t-${r3(s)})/0.4,2)*28,0)'` : '0';
    fc.push(`${last}[${lbl}]overlay=x=0:y=${y}:eof_action=pass:enable='between(t,${r3(s)},${r3(e)})'[v${n}]`);
    last = `[v${n}]`;
    n++;
  };
  const chip = await png(chipHtml(), path.join(BUILD, 'chip.png'));
  addPng(chip, 0, total, false);
  for (const [i, o] of ovs.entries()) {
    const f = path.join(BUILD, `${id}_ov${i}.png`);
    await png(o.kind === 'terminal' ? termHtml(o) : pdfHtml(o), f);
    addPng(f, o.s, o.e);
  }
  for (const [i, c] of caps.entries()) {
    const f = path.join(BUILD, `${id}_cap${i}.png`);
    await png(capHtml(id, c), f);
    addPng(f, c.s, c.e);
  }
  fc.push(`${last}fade=t=in:st=0:d=0.4:color=${INK},fade=t=out:st=${r3(total - 0.4)}:d=0.4:color=${INK},scale=out_range=tv,format=yuv420p[vout]`);

  // audio
  const cues = [
    ...(sec.clicks ?? []).map((t) => ({ t: r3(map(t) + 0.03), s: 'tick', v: 0.35 })),
    ...(sec.sfx ?? []).map((x) => ({ t: r3(map(x.t)), s: x.s, v: x.v })),
    ...caps.map((c) => ({ t: r3(c.s), s: 'pop', v: 0.12 })),
    ...ovs.map((o) => ({ t: r3(o.s), s: 'whoosh', v: 0.25, d: 0.4 })),
  ].filter((c) => c.t < total - 0.2);
  const wav = sectionAudio(id, total, cues);
  inputs.push('-i', wav);
  const out = path.join(BUILD, `${id}.mp4`);
  ff([...inputs, '-filter_complex', fc.join(';'), '-map', '[vout]', '-map', `${n}:a`, '-t', String(total),
    '-fps_mode', 'cfr', '-c:v', 'libx264', '-preset', DRAFT ? 'ultrafast' : 'medium', '-crf', '14', '-pix_fmt', 'yuv420p', '-r', String(FPS),
    '-c:a', 'pcm_s16le', '-ar', '48000', out]);
  console.log(`  ${id}: ${total.toFixed(2)} dtk, ${caps.length} caption, ${ovs.length} overlay`);
  return { file: out, dur: total, caps };
}

// ---------------------------------------------------------------- main
const order = [];
const motion = (seg) => {
  if (!PC) return { file: path.join(VID, `${seg}.mp4`), dur: probeDur(path.join(VID, `${seg}.mp4`)), name: seg };
  // segmen papercut membawa SFX-nya sendiri; musik latar ditambahkan di sini agar sama dengan bagian rekaman
  const file = path.join(VID, 'pc', `${seg}.mp4`);
  const dur = snap(probeDur(file));
  const bed = sectionAudio(`pc_${seg}`, dur, []);
  const audio = path.join(BUILD, `pc_${seg}_mix.wav`);
  ff(['-i', bed, '-i', file, '-filter_complex', `[1:a]aresample=48000,aformat=channel_layouts=stereo,apad[s];[0:a][s]amix=inputs=2:normalize=0:duration=first`,
    '-t', String(dur), '-c:a', 'pcm_s16le', '-ar', '48000', audio]);
  return { file, audio, dur, name: seg };
};
if (!SHEET_ONLY) {
  console.log('membangun bagian rekaman...');
  const built = {};
  for (const sec of TL.sections) built[sec.id] = { ...(await buildSection(sec)), name: sec.id };
  order.push(motion('pembuka'), motion('arsitektur'));
  for (const k of ['1', '2', '3', '4', '5']) { order.push(motion(`bab${k}`)); order.push(built[`s${k}`]); }
  order.push(motion('penutup'));
  if (browser) await browser.close();

  // audio penuh -> loudnorm -14 LUFS dua tahap
  const aIn = []; const aF = [];
  order.forEach((p, i) => { aIn.push('-i', p.audio ?? p.file); aF.push(`[${i}:a]aresample=48000,aformat=channel_layouts=stereo,apad,atrim=0:${r3(p.dur)},asetpts=PTS-STARTPTS[a${i}]`); });
  const fullWav = path.join(BUILD, 'full_audio.wav');
  ff([...aIn, '-filter_complex', `${aF.join(';')};${order.map((_, i) => `[a${i}]`).join('')}concat=n=${order.length}:v=0:a=1[a]`, '-map', '[a]', '-c:a', 'pcm_s16le', fullWav]);
  let mixWav = fullWav;
  if (PC) {
    // narasi: tiap baris di (awal bagian + at); musik/SFX diredam di bawah suara lewat sidechain
    const starts = {}; let acc = 0;
    for (const p of order) { starts[p.name] = acc; acc += p.dur; }
    const place = JSON.parse(fs.readFileSync(path.join(VID, 'pc/vo/place.json'), 'utf8'));
    const vIn = []; const vF = [];
    place.forEach((l, i) => {
      if (!(l.part in starts)) throw new Error(`narasi ${l.id}: bagian ${l.part} tidak ada di urutan`);
      vIn.push('-i', l.file);
      const ms = Math.round((starts[l.part] + l.at) * 1000);
      vF.push(`[${i}:a]aresample=48000,aformat=channel_layouts=stereo,adelay=${ms}|${ms}[v${i}]`);
    });
    const voRaw = path.join(BUILD, 'vo_raw.wav');
    ff([...vIn, '-filter_complex', `${vF.join(';')};${place.map((_, i) => `[v${i}]`).join('')}amix=inputs=${place.length}:normalize=0:duration=longest,apad,atrim=0:${r3(acc)}[a]`,
      '-map', '[a]', '-c:a', 'pcm_s16le', voRaw]);
    const voWav = path.join(BUILD, 'vo.wav');
    normalize(voRaw, voWav, -16);
    mixWav = path.join(BUILD, 'full_audio_vo.wav');
    ff(['-i', fullWav, '-i', voWav, '-filter_complex',
      '[0:a]volume=0.6[bed];[1:a]asplit=2[vk][vm];[bed][vk]sidechaincompress=threshold=0.02:ratio=6:attack=30:release=400:makeup=1[duck];[duck][vm]amix=inputs=2:normalize=0:duration=first[a]',
      '-map', '[a]', '-c:a', 'pcm_s16le', mixWav]);
  }
  // TP -1,5 dB pada PCM agar setelah encode AAC puncak sejati tetap di bawah -1 dBTP
  const meas = normalize(mixWav, path.join(BUILD, 'full_audio_norm.wav'), -14, -1.5);
  console.log(`audio: masukan ${meas.input_i} LUFS -> -14 LUFS`);

  // video penuh (semua 1920x1080 30fps) lalu encode 2-pass ~8 Mbps
  const vIn = []; const vF = [];
  order.forEach((p, i) => { vIn.push('-i', p.file); vF.push(`[${i}:v]fps=${FPS},scale=${W}:${H}:out_range=tv,setsar=1,format=yuv420p,trim=duration=${r3(p.dur)},setpts=PTS-STARTPTS[v${i}]`); });
  const master = path.join(BUILD, 'full_video.mp4');
  ff([...vIn, '-filter_complex', `${vF.join(';')};${order.map((_, i) => `[v${i}]`).join('')}concat=n=${order.length}:v=1:a=0[v]`, '-map', '[v]',
    '-c:v', 'libx264', '-preset', DRAFT ? 'ultrafast' : 'medium', '-crf', '12', '-pix_fmt', 'yuv420p', master]);
  const passlog = path.join(BUILD, 'x264pass');
  const venc = ['-c:v', 'libx264', '-profile:v', 'high', '-pix_fmt', 'yuv420p', '-color_range', 'tv', '-colorspace', 'bt709', '-color_primaries', 'bt709', '-color_trc', 'bt709', '-preset', DRAFT ? 'veryfast' : 'slow', '-b:v', '8000k', '-maxrate', '12000k', '-bufsize', '16000k', '-r', String(FPS), '-g', '60', '-passlogfile', passlog];
  ff(['-i', master, ...venc, '-pass', '1', '-an', '-f', 'mp4', '/dev/null']);
  ff(['-i', master, '-i', path.join(BUILD, 'full_audio_norm.wav'), '-map', '0:v', '-map', '1:a', ...venc, '-pass', '2',
    '-c:a', 'aac', '-b:a', '192k', '-ar', '48000', '-shortest', '-movflags', '+faststart', FINAL]);

  // ringkasan urutan
  let t = 0;
  const rows = order.map((p) => { const r = { name: p.name, start: t, dur: p.dur }; t += p.dur; return r; });
  fs.writeFileSync(path.join(BUILD, 'order.json'), JSON.stringify(rows, null, 1));
  const mmss = (x) => `${Math.floor(x / 60)}:${String(Math.floor(x % 60)).padStart(2, '0')}`;
  for (const r of rows) console.log(`  ${mmss(r.start)}  ${r.name.padEnd(11)} ${r.dur.toFixed(1)} dtk`);
  console.log(`total ${t.toFixed(2)} dtk -> ${FINAL}`);
}

// ---------------------------------------------------------------- contact sheet per bagian
const rows = JSON.parse(fs.readFileSync(path.join(BUILD, 'order.json'), 'utf8'));
const sheetDir = path.join(BUILD, 'sheet');
fs.mkdirSync(sheetDir, { recursive: true });
const groups = { motion: rows.filter((r) => !/^s\d$/.test(r.name)) };
for (const r of rows.filter((x) => /^s\d$/.test(x.name))) groups[r.name] = [r];
for (const [g, rs] of Object.entries(groups)) {
  const times = [];
  for (const r of rs) {
    const k = g === 'motion' ? 1 : 8;
    for (let i = 0; i < k; i++) times.push(r.start + (g === 'motion' ? r.dur * 0.6 : r.dur * (i + 0.5) / k));
  }
  const files = times.map((t, i) => {
    const f = path.join(sheetDir, `${g}_${i}.png`);
    ff(['-ss', String(r3(t)), '-i', FINAL, '-frames:v', '1', '-vf', 'scale=960:-2', f]);
    return f;
  });
  const cols = 2;
  const rowsN = Math.ceil(files.length / cols);
  const layout = files.map((_, i) => `${(i % cols) * 960}_${Math.floor(i / cols) * 540}`).join('|');
  const out = path.join(VID, 'sheet', `final_${g}.png`);
  ff([...files.flatMap((f) => ['-i', f]), '-filter_complex', `${files.map((_, i) => `[${i}]`).join('')}xstack=inputs=${files.length}:layout=${layout}:fill=black${files.length < cols * rowsN ? '' : ''}`, out]);
  console.log('sheet', out);
}
if (browser) await browser.close().catch(() => {});
