// EventBEMHIM motion segments. Every frame = pure function of t via window.seek(t).
// Segments: ?seg=pembuka | arsitektur | bab1..bab5 | penutup
import { clamp, lerp, inv, sp, spring, smooth, easeInOut, easeOut, easeIn, hash, shake, punch, extrude, sh, css } from './lib/motion.js';

const W = 1920, H = 1080, FPS = 30;
const K = {
  ink: '#0F2A22', ink2: '#163A2F', ink3: '#1E4A3D', out: '#0B1F19',
  teal: '#0A6370', teal2: '#074D57', teal3: '#0D7888', tealDeep: '#05343B',
  lime: '#D4F06A', lime2: '#A8C445', bg: '#F2F6F5', paper: '#FFFFFF',
  mist: '#DCE7E4', mist2: '#B9CBC6', rust: '#8A2B0B', rust2: '#5C1C07',
};
const SEG = new URLSearchParams(location.search).get('seg') || 'pembuka';
const root = document.getElementById('root');
const cam = document.getElementById('cam');
const transEl = document.getElementById('trans');
const grainEl = document.getElementById('grain');
const flashEl = document.getElementById('flash');
const vigEl = document.getElementById('vig');
const vig = (o) => css(vigEl, { opacity: String(o) });
const UNIPI = '/docs/laporan/img/unipi.png';

function el(html, parent = root) {
  const t = document.createElement('template');
  const isSvg = parent instanceof SVGElement;
  t.innerHTML = isSvg ? `<svg xmlns="http://www.w3.org/2000/svg">${html.trim()}</svg>` : html.trim();
  const n = isSvg ? t.content.firstElementChild.firstElementChild : t.content.firstElementChild;
  parent.appendChild(n);
  return n;
}
const $ = (sel, scope = document) => scope.querySelector(sel);
const $$ = (sel, scope = document) => [...scope.querySelectorAll(sel)];
const maskHTML = (id, inner, style = '') =>
  `<span class="mask" style="${style}"><span class="line" id="${id}">${inner}</span></span>`;

// Mask-rise reveal (opacity 0 before start so nothing leaks through padding).
function rise(e, t, t0, preset = 'text', outAt = null) {
  if (!e) return;
  if (t < t0) { css(e, { opacity: '0', transform: 'translateY(110%)' }); return; }
  let y = (1 - sp(t - t0, preset)) * 110, o = 1;
  if (outAt !== null && t >= outAt) { y = -110 * easeIn((t - outAt) / .32); if (t >= outAt + .32) o = 0; }
  css(e, { opacity: String(o), transform: `translateY(${y.toFixed(2)}%)` });
}
function pop(e, t, t0, preset = 'ui', base = '') {
  const p = t < t0 ? 0 : sp(t - t0, preset);
  css(e, { opacity: p < .02 ? '0' : '1', transform: `${base} scale(${Math.max(0, p).toFixed(4)})` });
}
function fadeIn(e, t, t0, d = .35, outAt = null, outD = .3) {
  let o = smooth((t - t0) / d);
  if (outAt !== null) o *= 1 - smooth((t - outAt) / outD);
  css(e, { opacity: o.toFixed(3) });
  return o;
}
function show(e, on) { css(e, { visibility: on ? 'visible' : 'hidden' }); }

// ---------- global texture: grain + flash ----------
(function makeGrain() {
  const c = document.createElement('canvas'); c.width = c.height = 512;
  const x = c.getContext('2d'); const img = x.createImageData(512, 512);
  for (let i = 0; i < 512 * 512; i++) {
    const v = Math.floor(hash(i * .731 + 17) * 255);
    img.data[i * 4] = img.data[i * 4 + 1] = img.data[i * 4 + 2] = v; img.data[i * 4 + 3] = 255;
  }
  x.putImageData(img, 0, 0);
  grainEl.style.backgroundImage = `url(${c.toDataURL()})`;
})();
function grain(t, op = .14, scale = 1) {
  const f = Math.floor(t * 15);
  css(grainEl, {
    opacity: String(op),
    backgroundPosition: `${Math.floor(hash(f + 1) * 512)}px ${Math.floor(hash(f + 77) * 512)}px`,
    backgroundSize: `${512 * scale}px ${512 * scale}px`,
  });
}
function flash(t, t0, color = '#fff', d = .28, peak = 1) {
  if (t < t0 || t > t0 + d) return 0;
  return peak * (1 - (t - t0) / d);
}

// ---------- transitions ----------
function buildSlash(colors) {
  return colors.map(c => el(`<div style="position:absolute;top:0;left:0;width:2600px;height:1080px;background:${c};transform:translateX(2200px);will-change:transform"></div>`, transEl));
}
function slashX(p) {
  if (p <= 0) return 2150;
  if (p >= 2) return -2800;
  return p < 1 ? lerp(2150, -340, easeInOut(p)) : lerp(-340, -2800, easeInOut(p - 1));
}
// cover panel fully covers the frame at t = tc
function slash(t, tc, panels, half = .34, lead = .07) {
  const [a, b] = panels;
  const pc = t < tc ? 1 - (tc - t) / half : 1 + (t - tc) / half;
  const pa = t < tc ? 1 - (tc - t - lead) / half : 1 + (t - lead - tc) / half;
  css(a, { transform: `translateX(${slashX(pa).toFixed(1)}px) skewX(-14deg)` });
  css(b, { transform: `translateX(${slashX(pc).toFixed(1)}px) skewX(-14deg)` });
}
function buildShutter(colors, n = 6) {
  const w = W / n;
  return Array.from({ length: n }, (_, i) =>
    el(`<div class="bar" style="left:${i * w - 1}px;width:${w + 2}px;background:${colors[i % colors.length]};transform:translateY(-101%)"></div>`, transEl));
}
function shutter(t, tc, bars, dur = .3, stag = .035) {
  const n = bars.length;
  bars.forEach((b, i) => {
    const s0 = tc - dur - (n - 1) * stag + i * stag;
    const s1 = tc + .06 + i * stag;
    let y;
    if (t < tc) y = -101 + 101 * easeInOut((t - s0) / dur);
    else y = 101 * easeInOut((t - s1) / dur);
    css(b, { transform: `translateY(${y.toFixed(2)}%)` });
  });
}

// ---------- shared decor ----------
function sunburst(id, cx, cy, n, color, op) {
  let s = '';
  const R = 2000;
  for (let i = 0; i < n; i += 2) {
    const a0 = i / n * Math.PI * 2, a1 = (i + 1) / n * Math.PI * 2;
    s += `<path d="M0 0 L${(R * Math.cos(a0)).toFixed(1)} ${(R * Math.sin(a0)).toFixed(1)} L${(R * Math.cos(a1)).toFixed(1)} ${(R * Math.sin(a1)).toFixed(1)} Z"/>`;
  }
  return `<svg class="abs" style="left:0;top:0;width:${W}px;height:${H}px;opacity:${op}" viewBox="0 0 ${W} ${H}"><g transform="translate(${cx} ${cy})"><g id="${id}" fill="${color}">${s}</g></g></svg>`;
}
function rings(id, cx, cy, r1, r2, color, op) {
  return `<svg class="abs" style="left:0;top:0;width:${W}px;height:${H}px;opacity:${op}" viewBox="0 0 ${W} ${H}"><g transform="translate(${cx} ${cy})"><g id="${id}">` +
    `<circle r="${r1}" fill="none" stroke="${color}" stroke-width="5" stroke-dasharray="1 22" stroke-linecap="round"/>` +
    `<circle r="${r2}" fill="none" stroke="${color}" stroke-width="2.5"/>` +
    `<circle r="${r2 - 46}" fill="none" stroke="${color}" stroke-width="1.5" stroke-dasharray="6 14"/></g></g></svg>`;
}
function light(x, y, r, color, op, blend = 'screen') {
  return `<div class="abs lightpool" style="left:${x - r}px;top:${y - r}px;width:${2 * r}px;height:${2 * r}px;border-radius:50%;background:radial-gradient(circle, ${color} 0%, rgba(0,0,0,0) 68%);opacity:${op};mix-blend-mode:${blend}"></div>`;
}
function logoDisc(size) {
  return `<div style="width:${size}px;height:${size}px;border-radius:50%;background:${K.bg};box-shadow:0 0 0 4px ${K.lime}, 8px 10px 0 4px ${K.tealDeep};display:flex;align-items:center;justify-content:center"><img src="${UNIPI}" style="width:${size * .86}px;height:${size * .86}px;display:block"></div>`;
}
function wordmark(id, size, ext) {
  const letters = 'EventBEMHIM'.split('');
  return `<div id="${id}" class="disp" style="font-size:${size}px;letter-spacing:-0.035em;white-space:nowrap">` +
    letters.map((c, i) => `<span class="wl" style="display:inline-block;color:${i < 5 ? K.bg : K.lime};text-shadow:${ext}">${c}</span>`).join('') + `</div>`;
}

// ================================================================
// ICONS for problem cards (viewBox 336x250, core-shadow shading)
// ================================================================
const S = (shape, f, s, ox = -8, oy = -7, sw = 4) => sh(shape, f, s, ox, oy, sw, K.out);
function iconForm() {
  let s = '';
  s += `<g transform="rotate(-14 90 160)">${S('<rect x="22" y="78" width="118" height="148" rx="10"/>', K.paper, K.mist2)}<rect x="40" y="104" width="70" height="8" rx="4" fill="${K.mist2}"/><rect x="40" y="124" width="82" height="8" rx="4" fill="${K.mist2}"/></g>`;
  s += `<g transform="rotate(11 262 160)">${S('<rect x="200" y="84" width="116" height="138" rx="10"/>', K.paper, K.mist2)}<rect x="218" y="108" width="64" height="8" rx="4" fill="${K.mist2}"/><rect x="218" y="128" width="78" height="8" rx="4" fill="${K.mist2}"/></g>`;
  s += S('<rect x="88" y="16" width="160" height="218" rx="12"/>', K.paper, K.mist2);
  s += `<path d="M90 30 Q90 18 102 18 L234 18 Q246 18 246 30 L246 58 L90 58 Z" fill="${K.teal}"/>`;
  s += `<rect x="104" y="30" width="78" height="10" rx="5" fill="${K.bg}" opacity=".9"/>`;
  for (let i = 0; i < 3; i++) {
    const y = 74 + i * 50;
    s += `<rect x="104" y="${y}" width="${56 + i * 12}" height="8" rx="4" fill="${K.mist2}"/>`;
    s += `<rect x="104" y="${y + 15}" width="128" height="22" rx="6" fill="none" stroke="${K.out}" stroke-width="3"/>`;
  }
  s += `<rect x="88" y="16" width="160" height="218" rx="12" fill="none" stroke="${K.out}" stroke-width="4"/>`;
  return s;
}
function iconTransfer() {
  let s = '';
  s += S('<rect x="42" y="14" width="132" height="224" rx="24"/>', K.ink3, K.out, -7, -6);
  s += `<rect x="54" y="38" width="108" height="178" rx="10" fill="${K.bg}"/>`;
  s += `<rect x="92" y="22" width="32" height="8" rx="4" fill="${K.out}"/>`;
  s += `<text x="108" y="72" text-anchor="middle" font-family="Jakarta" font-weight="700" font-size="15" fill="${K.ink}" opacity=".7">Transfer</text>`;
  s += `<text x="108" y="108" text-anchor="middle" font-family="Bricolage" font-weight="800" font-size="19" fill="${K.ink}">Rp50.000</text>`;
  s += `<rect x="68" y="128" width="80" height="8" rx="4" fill="${K.mist2}"/><rect x="68" y="146" width="62" height="8" rx="4" fill="${K.mist2}"/>`;
  s += `<rect x="68" y="172" width="80" height="28" rx="8" fill="${K.teal}"/><text x="108" y="191" text-anchor="middle" font-family="Jakarta" font-weight="800" font-size="13" fill="${K.bg}">KIRIM</text>`;
  const rec = '<path d="M196 52 L310 52 L310 214 L298 204 L286 214 L274 204 L262 214 L250 204 L238 214 L226 204 L214 214 L202 204 L196 210 Z"/>';
  s += `<g transform="rotate(6 252 130)">${S(rec, K.paper, K.mist2)}`;
  s += `<text x="212" y="96" font-family="Jakarta" font-weight="800" font-size="15" fill="${K.ink}" opacity=".7">BUKTI</text>`;
  s += `<text x="212" y="130" font-family="Bricolage" font-weight="800" font-size="30" fill="${K.ink}">Rp</text>`;
  s += `<rect x="212" y="146" width="80" height="7" rx="3.5" fill="${K.mist2}"/><rect x="212" y="162" width="60" height="7" rx="3.5" fill="${K.mist2}"/></g>`;
  s += S('<circle cx="298" cy="54" r="26"/>', K.rust, K.rust2, -5, -5);
  s += `<text x="298" y="65" text-anchor="middle" font-family="Bricolage" font-weight="800" font-size="32" fill="${K.bg}">?</text>`;
  return s;
}
function iconChat() {
  let s = '';
  s += S('<rect x="26" y="14" width="284" height="224" rx="20"/>', K.ink2, K.out, -6, -6);
  const msgs = [['Hadir', 0], ['Hadir kak', 1], ['Titip absen ya', 0], ['Hadir', 1], ['Saya juga titip', 0]];
  msgs.forEach(([m, r], i) => {
    const y = 30 + i * 41, w = 22 + m.length * 10.4;
    const x = r ? 292 - w : 44;
    s += `<rect x="${x}" y="${y}" width="${w}" height="32" rx="12" fill="${r ? K.teal : K.bg}" stroke="${K.out}" stroke-width="3"/>`;
    s += `<text x="${x + 12}" y="${y + 22}" font-family="Jakarta" font-weight="700" font-size="16" fill="${r ? K.bg : K.ink}">${m}</text>`;
  });
  s += S('<rect x="250" y="-4" width="74" height="40" rx="20"/>', K.rust, K.rust2, -5, -4);
  s += `<text x="287" y="23" text-anchor="middle" font-family="Jakarta" font-weight="800" font-size="19" fill="${K.bg}">312</text>`;
  return s;
}
function iconCert() {
  let s = '';
  for (let i = 3; i >= 1; i--) {
    s += S(`<rect x="${48 + i * 16}" y="${34 - i * 10}" width="210" height="150" rx="8"/>`, K.paper, K.mist2, -6, -5, 3.5);
  }
  s += S('<rect x="48" y="34" width="210" height="150" rx="8"/>', K.paper, K.mist2);
  s += `<rect x="60" y="46" width="186" height="126" rx="4" fill="none" stroke="${K.teal}" stroke-width="3"/>`;
  s += `<rect x="96" y="66" width="114" height="10" rx="5" fill="${K.teal}"/>`;
  s += `<rect x="80" y="92" width="146" height="14" rx="7" fill="${K.ink}" opacity=".8"/>`;
  s += `<rect x="98" y="116" width="110" height="7" rx="3.5" fill="${K.mist2}"/>`;
  s += `<path d="M200 150 L192 196 L206 186 L216 200 L222 152 Z" fill="${K.rust}" stroke="${K.out}" stroke-width="3" stroke-linejoin="round"/>`;
  s += S('<circle cx="212" cy="146" r="22"/>', K.rust, K.rust2, -4, -4, 3.5);
  s += `<text x="168" y="232" text-anchor="middle" font-family="Jakarta" font-weight="800" font-size="20" fill="${K.ink}">1 dari 250</text>`;
  return s;
}

// ================================================================
// SEGMENT: PEMBUKA (18 s)
// ================================================================
function segPembuka() {
  const DUR = 18;
  const P_END = 7.75, R_T = 10.5, OUT = DUR - 1 / FPS;
  const ARR = [0.5, 2.0, 3.5, 5.0];
  const ROT = [-2.4, 1.6, -1.3, 2.1];
  const cards = [
    { k: 'Masalah 01', title: 'Pendaftaran di<br>Google Form', tag: 'Data tercecer', icon: iconForm },
    { k: 'Masalah 02', title: 'Bayar transfer<br>manual', tag: 'Cek mutasi satu per satu', icon: iconTransfer },
    { k: 'Masalah 03', title: 'Absen di grup<br>WhatsApp', tag: 'Mudah dititipkan', icon: iconChat },
    { k: 'Masalah 04', title: 'Sertifikat dibuat<br>satu per satu', tag: 'Berjam-jam lembur', icon: iconCert },
  ];

  // --- scene A: problems (ink)
  const A = el(`<div class="scene" id="sA" style="background:${K.ink}"></div>`);
  el(light(300, 120, 900, 'rgba(13,120,136,.55)', .7), A);
  el(light(1700, 1000, 700, 'rgba(138,43,11,.45)', .5), A);
  const mq = el(`<div class="abs" style="left:0;top:0;width:${W}px;height:${H}px;opacity:.07"></div>`, A);
  const rowTxt = 'FORMULIR  TRANSFER  REKAP  ABSEN  SERTIFIKAT  '.repeat(4);
  const mq1 = el(`<div class="abs outline-num" style="top:300px;left:0;font-size:220px;color:${K.bg};white-space:nowrap;-webkit-text-stroke:2px ${K.bg}">${rowTxt}</div>`, mq);
  const mq2 = el(`<div class="abs outline-num" style="top:640px;left:0;font-size:220px;color:${K.bg};white-space:nowrap;-webkit-text-stroke:2px ${K.bg}">${rowTxt}</div>`, mq);
  const head = el(`<div class="abs" style="left:100px;top:70px;width:1720px">
      <div class="mask" style="display:inline-block"><div class="line kicker" id="pk" style="color:${K.lime}">Sebelum ada sistem</div></div>
      <div class="disp" style="font-size:80px;color:${K.bg};margin-top:14px">
        ${maskHTML('ph1', 'Event kampus masih dikelola')}
        ${maskHTML('ph2', `<span style="position:relative;display:inline-block"><span id="tape" class="abs" style="left:-14px;right:-18px;top:6px;bottom:-4px;background:${K.rust};clip-path:polygon(0 8%,3% 0,6% 9%,9% 1%,12% 8%,15% 0,100% 4%,97% 50%,100% 96%,85% 100%,82% 92%,79% 100%,76% 93%,0 100%,3% 50%);transform-origin:0 50%;transform:rotate(-1.6deg) scaleX(0)"></span><span style="position:relative">serba manual.</span></span>`)}
      </div></div>`, A);
  const cardEls = cards.map((c, i) => el(`<div class="abs pcard" style="left:${100 + i * 440}px;top:368px;width:400px;height:572px;background:${K.bg};border-radius:28px;box-shadow:12px 14px 0 ${K.rust2}, 0 40px 70px rgba(0,0,0,.45);padding:30px 32px;color:${K.ink};opacity:0">
      <div class="kicker" style="color:${K.rust};font-size:18px">${c.k}</div>
      <div style="margin-top:20px;height:250px;border-radius:18px;background:${K.mist};overflow:hidden"><svg viewBox="0 0 336 250" width="336" height="250">${c.icon()}</svg></div>
      <div class="disp" style="font-size:40px;font-weight:700;margin-top:24px;line-height:1.04;letter-spacing:-0.015em">${c.title}</div>
      <div class="abs ptag" style="left:32px;bottom:28px;background:${K.rust};color:${K.bg};font-weight:800;font-size:20px;padding:9px 16px;border-radius:999px;transform-origin:20% 50%">${c.tag}</div>
    </div>`, A));
  const foot = el(`<div class="abs" style="left:0;width:${W}px;top:972px;text-align:center"><div class="mask" style="display:inline-block"><div class="line" id="pfoot" style="font-weight:700;font-size:34px;color:${K.mist}">Lambat, rawan salah, dan sulit diaudit.</div></div></div>`, A);

  // --- scene B: calm (light)
  const B = el(`<div class="scene" id="sB" style="background:${K.bg};visibility:hidden"></div>`);
  el(`<div class="abs" style="left:0;top:250px;width:${W}px;text-align:center">
      <div class="mask" style="display:inline-block"><div class="line kicker" id="bk" style="color:${K.teal};justify-content:center">Bagaimana jika</div></div>
      <div class="disp" style="font-size:108px;color:${K.ink};margin-top:26px">
        ${maskHTML('b1', 'semua langkah itu')}
        ${maskHTML('b2', `<span style="position:relative;display:inline-block;color:${K.teal}">terhubung<span id="bul" class="abs" style="left:4px;right:4px;bottom:-6px;height:12px;border-radius:6px;background:${K.teal};transform-origin:0 50%;transform:scaleX(0)"></span></span> dalam satu alur?`)}
      </div></div>`, B);
  const dots = ['Daftar', 'Bayar', 'Absen', 'Sertifikat'];
  el(`<svg class="abs" style="left:0;top:0" width="${W}" height="${H}"><path id="bline" d="M 660 820 L 1260 820" stroke="${K.teal}" stroke-width="6" stroke-linecap="round" fill="none"/></svg>`, B);
  const dotEls = dots.map((d, i) => el(`<div class="abs" style="left:${660 + i * 200 - 60}px;top:796px;width:120px;text-align:center">
      <div class="bdot" style="width:48px;height:48px;margin:0 auto;border-radius:50%;background:${K.bg};border:6px solid ${K.ink};position:relative"><div class="bfill abs" style="inset:6px;border-radius:50%;background:${K.teal};transform:scale(0)"></div></div>
      <div style="margin-top:14px;font-weight:700;font-size:24px;color:${K.ink}">${d}</div></div>`, B));

  // --- scene C: reveal (teal)
  const C = el(`<div class="scene" id="sC" style="background:${K.teal};visibility:hidden"></div>`);
  el(sunburst('sun', 960, 470, 36, K.teal2, .55), C);
  el(rings('ring', 960, 470, 520, 420, K.bg, .14), C);
  el(light(960, 470, 760, 'rgba(212,240,106,.55)', .22), C);
  el(light(260, 90, 700, 'rgba(242,246,245,.6)', .18), C);
  const logo = el(`<div class="abs" style="left:${960 - 66}px;top:150px;width:132px;height:132px">${logoDisc(132)}</div>`, C);
  const wm = el(`<div class="abs" style="left:0;top:345px;width:${W}px;text-align:center">${wordmark('wm', 214, extrude(14, K.tealDeep, 'rgba(2,20,24,.45)'))}</div>`, C);
  const wls = $$('.wl', wm);
  el(`<div class="abs" style="left:0;top:628px;width:${W}px;text-align:center"><div class="mask" style="display:inline-block"><div class="line" id="csub" style="font-family:Jakarta;font-weight:700;font-size:54px;color:${K.bg};letter-spacing:-0.01em">Pendaftaran, Tiket, dan Absensi QR</div></div></div>`, C);
  el(`<div class="abs" style="left:0;top:742px;width:${W}px;display:flex;justify-content:center"><div class="mask"><div class="line kicker" id="ckick" style="color:${K.lime};font-size:26px">Kelompok 3 · Arsitektur dan Integrasi Sistem</div></div></div>`, C);
  const ckbar = el(`<div class="abs" style="left:${960 - 260}px;top:812px;width:520px;height:4px;border-radius:2px;background:${K.lime};opacity:.5;transform:scaleX(0)"></div>`, C);

  const shut = buildShutter([K.bg, K.teal, K.lime, K.bg, K.teal, K.lime]);
  const sl = buildSlash([K.lime, K.ink]);

  const cues = [
    { t: 0.15, s: 'whoosh', v: .5 }, { t: 1.0, s: 'tick', v: .4 },
    ...ARR.flatMap(a => [{ t: a - .12, s: 'whoosh', v: .45, d: .35 }, { t: a + .1, s: 'thud', v: .8 }, { t: a + .55, s: 'stamp', v: .55 }]),
    { t: 6.3, s: 'sting', v: .5 },
    { t: P_END - .35, s: 'shutter', v: .55 }, { t: 8.05, s: 'tick', v: .3 }, { t: 8.35, s: 'tick', v: .3 },
    { t: 9.2, s: 'shimmer', v: .4, d: .8 },
    { t: R_T - 1.3, s: 'riser', v: .6, d: 1.3 }, { t: R_T, s: 'boom', v: 1 },
    { t: 11.0, s: 'pop', v: .45 }, { t: 11.6, s: 'whoosh', v: .35 }, { t: 12.2, s: 'chime', v: .45 },
    { t: OUT - .45, s: 'whoosh', v: .6 },
  ];
  const music = { bpm: 112, sections: [[0, P_END, 2], [P_END, R_T, 1], [R_T, DUR, 3]], fadeOut: [DUR - .8, DUR] };
  const sheet = [0.05, 0.6, 1.2, 2.4, 3.9, 5.4, 6.8, 7.6, 8.4, 9.6, 10.45, 10.7, 11.3, 12.6, 15, 17.8];

  function seek(Treal) {
    // posterize the "manual" section to 12 fps for a deliberately rough feel
    const P = Treal < P_END - .02;
    const t = P ? Math.floor(Treal * 12 + 1e-6) / 12 : Treal;
    const sceneA = Treal < P_END, sceneB = Treal >= P_END && Treal < R_T, sceneC = Treal >= R_T;
    show(A, sceneA); show(B, sceneB); show(C, sceneC);
    const pf = Math.floor(Treal * 12);
    if (sceneA) {
      css(mq1, { transform: `translateX(${(-t * 60) % 1600}px)` });
      css(mq2, { transform: `translateX(${-1600 + (t * 60) % 1600}px)` });
      rise($('#pk'), t, .1); rise($('#ph1'), t, .2); rise($('#ph2'), t, .35);
      css($('#tape'), { transform: `rotate(-1.6deg) scaleX(${sp(t - 1.0, 'text').toFixed(3)})` });
      cardEls.forEach((c, i) => {
        const a = ARR[i];
        if (t < a) { css(c, { opacity: '0' }); return; }
        const p = sp(t - a, 'card');
        const y = (1 - p) * -900, r = lerp(-18 + i * 9, ROT[i], p);
        css(c, { opacity: '1', transform: `translateY(${y.toFixed(1)}px) rotate(${r.toFixed(2)}deg)` });
        const tg = $('.ptag', c);
        const q = t < a + .5 ? 0 : spring(t - a - .5, 420, 18);
        css(tg, { opacity: q < .02 ? '0' : '1', transform: `rotate(-3deg) scale(${(lerp(2.2, 1, q)).toFixed(3)})` });
        if (q < .02) css(tg, { transform: 'scale(2.2)' });
      });
      rise($('#pfoot'), t, 6.3);
      // camera: push + punch on each card landing + line boil
      let s = 1 + t * .004, sx = 0, sy = 0;
      ARR.forEach(a => { s += .012 * punch(t, a + .12, .05, .4); sy += shake(t, a + .12, 6, 22, 9); });
      sx += (hash(pf * 3.1) - .5) * 5; sy += (hash(pf * 7.7) - .5) * 5;
      const rot = (hash(pf * 1.3) - .5) * .3;
      css(cam, { transform: `translate(${sx.toFixed(2)}px, ${sy.toFixed(2)}px) scale(${s.toFixed(4)}) rotate(${rot.toFixed(3)}deg)`, filter: 'contrast(1.08) saturate(1.06)' });
      grain(Treal, .32, 1.5); vig(1);
    }
    if (sceneB) {
      const u = Treal;
      rise($('#bk'), u, 7.95); rise($('#b1'), u, 8.05); rise($('#b2'), u, 8.3);
      css($('#bul'), { transform: `scaleX(${sp(u - 8.9, 'text').toFixed(3)})` });
      const line = $('#bline'); const L = 600;
      const lp = easeInOut((u - 9.2) / .8);
      css(line, { strokeDasharray: `${L}`, strokeDashoffset: `${(L * (1 - lp)).toFixed(1)}` });
      dotEls.forEach((d, i) => {
        pop(d, u, 8.7 + i * .08, 'ui');
        const f = $('.bfill', d);
        const reach = 9.2 + .8 * (i / 3);
        css(f, { transform: `scale(${(u < reach ? 0 : spring(u - reach, 420, 18)).toFixed(3)})` });
      });
      css(cam, { transform: `scale(${(1 + (u - P_END) * .006).toFixed(4)})`, filter: 'none' });
      grain(Treal, .12); vig(.35);
    }
    if (sceneC) {
      const u = Treal - R_T;
      $('#sun').setAttribute('transform', `rotate(${(u * 3.2).toFixed(2)})`);
      $('#ring').setAttribute('transform', `rotate(${(-u * 5).toFixed(2)})`);
      pop(logo, u, .45, 'ui');
      wls.forEach((w, i) => {
        const a = .12 + i * .045;
        if (u < a) { css(w, { opacity: '0', transform: 'translateY(120px) scale(.85)' }); return; }
        const p = sp(u - a, 'heavy');
        css(w, { opacity: smooth((u - a) / .12).toFixed(3), transform: `translateY(${((1 - p) * 120).toFixed(1)}px) scale(${lerp(.85, 1, p).toFixed(3)})` });
      });
      rise($('#csub'), u, 1.1); rise($('#ckick'), u, 1.7);
      css(ckbar, { transform: `scaleX(${sp(u - 1.9, 'text').toFixed(3)})` });
      const s = 1.06 - .06 * sp(u, 'soft') + u * .005 + .02 * punch(u, 0, .04, .5);
      css(cam, { transform: `scale(${s.toFixed(4)})`, filter: 'none' });
      grain(Treal, .14); vig(1);
    }
    shutter(Treal, P_END, shut);
    slash(Treal, OUT, sl);
    css(flashEl, { background: '#fff', opacity: flash(Treal, R_T, '#fff', .3, .9).toFixed(3) });
  }
  return { dur: DUR, seek, cues, music, sheet };
}

// ================================================================
// SEGMENT: ARSITEKTUR (22 s)
// ================================================================
function segArsitektur() {
  const DUR = 22, OUT = DUR - 1 / FPS;
  const S0 = 3.0, SD = 1.0;
  const ROWS = [['API dan web', 'REST'], ['Outbox', 'transaksi DB'], ['Worker', 'konsumen'], ['Tiket QR', 'QR + kode'], ['Kehadiran', 'webhook'], ['Sertifikat', 'PDF'], ['Audit trail', 'HMAC']];
  const rowY = (i) => 346 + i * 74;
  const PATHS = {
    daftar: 'M -60 377 L 120 377',
    create: 'M 656 362 C 880 362, 1080 290, 1300 290',
    callback: 'M 1300 380 C 1080 380, 880 404, 656 404',
    publish: 'M 656 451 C 745 451, 750 600, 833 600',
    consume: 'M 833 680 C 750 680, 745 599, 656 599',
    put: 'M 1123 640 C 1200 640, 1220 700, 1300 700',
    webhook: 'M 1300 830 C 1060 830, 860 690, 656 690',
    verify: 'M 656 760 C 730 760, 740 960, 830 960',
  };
  const LABELS = {
    create: ['create transaksi', 980, 262], callback: ['callback HMAC', 980, 432], publish: ['publish', 760, 500],
    consume: ['consume', 760, 712], put: ['PUT pass', 1212, 600], webhook: ['Standard Webhooks', 1000, 808],
  };
  const STEPS = [
    { n: '01', label: 'Daftar', desc: 'Peserta mendaftar lewat web', path: 'daftar', rows: [0] },
    { n: '02', label: 'Tripay create', desc: 'Transaksi dibuat di Tripay sandbox', path: 'create', tri: 0 },
    { n: '03', label: 'Callback HMAC', desc: 'Tanda tangan dicek sebelum lunas', path: 'callback', rows: [0], tri: 1 },
    { n: '04', label: 'Outbox', desc: 'Ditulis dalam transaksi yang sama', rows: [1] },
    { n: '05', label: 'RabbitMQ', desc: 'Event diterbitkan ke antrean', path: 'publish' },
    { n: '06', label: 'Tiket terbit', desc: 'Worker menerbitkan tiket QR', path: 'consume', rows: [2, 3] },
    { n: '07', label: 'PUT pass', desc: 'Pass dikirim ke sistem absensi', path: 'put', abs: 0 },
    { n: '08', label: 'Scan QR', desc: 'Petugas memindai di gerbang', abs: 1 },
    { n: '09', label: 'Webhook', desc: 'Standard Webhooks bertanda tangan', path: 'webhook', abs: 2 },
    { n: '10', label: 'Hadir', desc: 'Tercatat di layanan inti', rows: [4] },
    { n: '11', label: 'Sertifikat', desc: 'PDF terbit untuk peserta hadir', rows: [5] },
    { n: '12', label: '/verify', desc: 'Sertifikat dicek secara publik', path: 'verify' },
  ];
  const st = (i) => S0 + i * SD;
  const arrive = (i) => st(i) + (STEPS[i].path ? .72 : .12);
  const P_T = [15.8, 17.4, 19.0];

  const A = el(`<div class="scene" style="background:${K.ink}"></div>`);
  el(light(980, 600, 900, 'rgba(13,120,136,.5)', .55), A);
  el(light(200, 80, 700, 'rgba(212,240,106,.35)', .18), A);
  el(rings('ring', 978, 640, 360, 290, K.bg, .06), A);
  // title
  el(`<div class="abs" style="left:96px;top:58px">
      <div class="mask" style="display:inline-block"><div class="line kicker" id="ak" style="color:${K.lime}">Arsitektur integrasi</div></div>
      <div class="disp" style="font-size:74px;color:${K.bg};margin-top:10px">${maskHTML('ah', 'Tiga sistem, satu alur')}</div></div>`, A);

  // SVG layer: paths, packets
  const svg = el(`<svg class="abs" style="left:0;top:0" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}"></svg>`, A);
  const base = {}, act = {}, flow = {};
  for (const k in PATHS) {
    base[k] = el(`<path d="${PATHS[k]}" fill="none" stroke="${K.mist}" stroke-opacity=".28" stroke-width="3" stroke-dasharray="2 11" stroke-linecap="round"/>`, svg);
  }
  for (const k in PATHS) act[k] = el(`<path d="${PATHS[k]}" fill="none" stroke="${K.lime}" stroke-width="4.5" stroke-linecap="round"/>`, svg);
  for (const k in PATHS) flow[k] = el(`<path d="${PATHS[k]}" fill="none" stroke="${K.lime}" stroke-width="5" stroke-dasharray="16 22" stroke-linecap="round" opacity="0"/>`, svg);
  const LEN = {}; for (const k in PATHS) LEN[k] = act[k].getTotalLength();

  // cards (HTML)
  const card = (x, y, w, h, title, sub, body, id) => el(`<div class="abs" id="${id}" style="left:${x}px;top:${y}px;width:${w}px;height:${h}px;background:${K.bg};border-radius:28px;box-shadow:10px 12px 0 ${K.tealDeep}, 0 36px 70px rgba(0,0,0,.45);overflow:hidden;color:${K.ink};transform-origin:50% 60%">
      <div style="height:96px;background:${K.teal};padding:18px 28px;color:${K.bg}"><div class="disp" style="font-size:38px;white-space:nowrap">${title}</div><div style="font-weight:600;font-size:20px;opacity:.85;margin-top:6px;white-space:nowrap">${sub}</div></div>
      ${body}</div>`, A);
  let rowsHTML = '';
  ROWS.forEach(([l, tg], i) => {
    rowsHTML += `<div class="arow abs" style="left:24px;top:${rowY(i) - 230}px;width:512px;height:62px;border-radius:14px;background:${K.paper};box-shadow:0 2px 0 ${K.mist2}">
      <div class="hl abs" style="inset:0;border-radius:14px;background:${K.lime};opacity:0"></div>
      <div class="dt abs" style="left:18px;top:20px;width:22px;height:22px;border-radius:50%;border:3px solid ${K.mist2};background:${K.paper}"></div>
      <div class="ck abs" style="left:18px;top:20px;width:22px;height:22px;border-radius:50%;background:${K.teal};transform:scale(0)"><svg width="22" height="22" viewBox="0 0 22 22"><path d="M6 11.5 L9.5 15 L16 8" fill="none" stroke="${K.bg}" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"/></svg></div>
      <div class="abs" style="left:56px;top:15px;font-weight:700;font-size:26px">${l}</div>
      <div class="tg abs" style="right:18px;top:20px;font-family:Mono;font-weight:600;font-size:18px;color:${K.teal}">${tg}</div>
      ${i === 6 ? `<div class="chain abs" style="right:14px;top:17px;display:flex;align-items:center;gap:0">${[0, 1, 2, 3, 4].map(j => `${j ? `<div class="cl" style="width:12px;height:4px;background:${K.ink}"></div>` : ''}<div class="cb" style="width:26px;height:28px;border-radius:6px;background:${K.teal};border:3px solid ${K.ink};"></div>`).join('')}</div>` : ''}
    </div>`;
  });
  const core = card(96, 230, 560, 650, 'Layanan inti', 'EventBEMHIM: API, worker, PostgreSQL', rowsHTML, 'core');
  const coreRing = el(`<div class="abs" style="left:84px;top:218px;width:584px;height:674px;border-radius:36px;border:6px solid ${K.lime};opacity:0"></div>`, A);
  const badge360 = el(`<div class="abs disp" style="left:560px;top:206px;background:${K.lime};color:${K.ink};font-size:34px;padding:10px 18px;border-radius:999px;box-shadow:5px 6px 0 ${K.out};opacity:0">360°</div>`, A);
  const triRow = (txt, mono, i) => `<div class="trow abs" style="left:24px;top:${112 + i * 54}px;width:476px;height:46px;border-radius:12px;background:${K.paper}"><div class="hl abs" style="inset:0;border-radius:12px;background:${K.lime};opacity:0"></div><div class="abs" style="left:18px;top:9px;font-weight:700;font-size:22px">${txt}</div><div class="abs" style="right:16px;top:12px;font-family:Mono;font-weight:600;font-size:17px;color:${K.teal}">${mono}</div></div>`;
  const tri = card(1300, 210, 524, 230, 'Tripay', 'payment gateway, mode sandbox',
    triRow('Buat transaksi', 'POST', 0) + triRow('Callback bertanda tangan', 'HMAC', 1), 'tri');
  // QR
  let qr = '';
  const N = 21, cs = 7;
  const finder = (x, y) => (x < 7 && y < 7) || (x >= N - 7 && y < 7) || (x < 7 && y >= N - 7);
  for (let y = 0; y < N; y++) for (let x = 0; x < N; x++) {
    let on;
    if (finder(x, y)) {
      const fx = x < 7 ? x : x - (N - 7), fy = y < 7 ? y : y - (N - 7);
      on = fx === 0 || fx === 6 || fy === 0 || fy === 6 || (fx >= 2 && fx <= 4 && fy >= 2 && fy <= 4);
    } else on = hash(x * 31 + y * 7 + 5) > .52;
    if (on) qr += `<rect x="${x * cs}" y="${y * cs}" width="${cs}" height="${cs}"/>`;
  }
  const absRow = (txt, i) => `<div class="brow abs" style="left:232px;top:${118 + i * 62}px;width:268px;height:50px;border-radius:12px;background:${K.paper}"><div class="hl abs" style="inset:0;border-radius:12px;background:${K.lime};opacity:0"></div><div class="abs" style="left:16px;top:12px;font-weight:700;font-size:21px;white-space:nowrap">${txt}</div></div>`;
  const absen = card(1300, 560, 524, 330, 'Sistem Absensi QR', 'mitra, basis data sendiri',
    `<div class="abs" style="left:28px;top:116px;width:180px;height:180px;background:${K.paper};border-radius:14px;padding:16px;box-shadow:0 2px 0 ${K.mist2}"><svg width="147" height="147" viewBox="0 0 147 147"><g fill="${K.ink}">${qr}</g></svg>
      <div id="scanline" class="abs" style="left:8px;right:8px;top:20px;height:5px;border-radius:3px;background:${K.rust};box-shadow:0 0 14px ${K.rust};opacity:0"></div></div>` +
    absRow('Pass diterima', 0) + absRow('Pindai di gerbang', 1) + absRow('Webhook terkirim', 2) +
    `<div id="valid" class="abs disp" style="left:62px;top:186px;background:${K.lime};color:${K.ink};font-size:30px;padding:8px 14px;border-radius:12px;border:3px solid ${K.ink};opacity:0;transform:rotate(-8deg)">VALID</div>`, 'absen');
  // RabbitMQ node
  const rmq = el(`<div class="abs" style="left:833px;top:555px;width:290px;height:170px;border-radius:26px;background:${K.ink3};border:3px solid ${K.lime};box-shadow:8px 10px 0 ${K.out}, 0 30px 60px rgba(0,0,0,.45);color:${K.bg};padding:18px 22px">
      <div class="disp" style="font-size:40px;color:${K.lime}">RabbitMQ</div><div style="font-weight:600;font-size:19px;opacity:.85;margin-top:4px">antrean pesan</div>
      <div class="abs" style="left:22px;top:112px;display:flex;gap:8px">${[0, 1, 2, 3, 4, 5].map(() => `<div style="width:33px;height:28px;border-radius:7px;border:2px solid rgba(242,246,245,.35)"></div>`).join('')}</div>
      <div id="msg1" class="abs" style="left:22px;top:112px;width:33px;height:28px;border-radius:7px;background:${K.lime};opacity:0"></div>
      <div id="msg2" class="abs" style="left:22px;top:112px;width:33px;height:28px;border-radius:7px;background:${K.lime};opacity:0"></div></div>`, A);
  // verify pill
  const ver = el(`<div class="abs" style="left:830px;top:928px;width:270px;height:64px;border-radius:999px;background:${K.ink3};border:3px solid ${K.mist2};display:flex;align-items:center;gap:14px;padding:0 22px;color:${K.bg}">
      <div class="vfill abs" style="inset:-3px;border-radius:999px;background:${K.lime};opacity:0"></div>
      <div style="position:relative;font-family:Mono;font-weight:600;font-size:26px" class="vt">/verify</div>
      <div style="position:relative;font-weight:700;font-size:19px;opacity:.8" class="vs">publik</div></div>`, A);
  // path labels
  const lab = {};
  for (const k in LABELS) {
    const [txt, x, y] = LABELS[k];
    lab[k] = el(`<div class="abs" style="left:${x}px;top:${y}px;transform:translate(-50%,-50%);font-family:Mono;font-weight:600;font-size:18px;color:${K.lime};background:${K.ink3};padding:5px 11px;border-radius:8px;border:1.5px solid rgba(212,240,106,.4);white-space:nowrap;opacity:0">${txt}</div>`, A);
  }
  // packets
  const pk = el(`<g></g>`, svg);
  const ghosts = [5, 4, 3, 2, 1].map(j => el(`<circle r="${13 - j * 1.4}" fill="${K.lime}" opacity="${(.5 - j * .08).toFixed(2)}"/>`, pk));
  const head = el(`<circle r="14" fill="${K.lime}" stroke="${K.out}" stroke-width="3.5"/>`, pk);
  // step caption (top right)
  const cap = el(`<div class="abs" style="left:1300px;top:60px;width:524px;height:120px"></div>`, A);
  const capEls = STEPS.map((s, i) => el(`<div class="abs" style="left:0;top:0;width:524px;height:120px;display:flex;align-items:center;gap:22px;overflow:hidden">
      <div class="mask"><div class="line outline-num cn" style="font-size:96px;color:${K.lime};-webkit-text-stroke:2.5px ${K.lime}">${s.n}</div></div>
      <div style="min-width:0"><div class="mask"><div class="line disp cl1" style="font-size:44px;color:${K.bg}">${s.label}</div></div>
      <div class="mask"><div class="line cd" style="font-weight:600;font-size:21px;color:${K.mist};margin-top:6px">${s.desc}</div></div></div></div>`, cap));
  // pattern chips
  const PAT = ['Event/webhook chain', '360-degree view peserta', 'Audit trail berantai HMAC'];
  const chips = PAT.map((p, i) => el(`<div class="abs" style="left:1300px;top:${72 + i * 44}px;height:40px;display:flex;align-items:center;gap:14px;opacity:0">
      <div style="font-family:Mono;font-weight:600;font-size:18px;color:${K.ink};background:${K.lime};border-radius:8px;padding:5px 9px">${String.fromCharCode(65 + i)}</div>
      <div style="font-family:Bricolage;font-weight:700;font-size:28px;color:${K.bg};white-space:nowrap">${p}</div></div>`, A));
  const patKick = el(`<div class="abs" style="left:1300px;top:38px"><div class="mask"><div class="line kicker" id="pkick" style="color:${K.lime};font-size:18px">Pola integrasi</div></div></div>`, A);

  const sl = buildSlash([K.lime, K.ink]);
  const sl0 = buildSlash([K.teal, K.ink]);

  const cues = [{ t: 0.05, s: 'whoosh', v: .5 }, { t: .55, s: 'pop', v: .4 }, { t: .8, s: 'pop', v: .4 }, { t: 1.05, s: 'pop', v: .4 }, { t: 1.35, s: 'pop', v: .45 }, { t: 1.9, s: 'shimmer', v: .3, d: .8 }];
  STEPS.forEach((s, i) => {
    cues.push({ t: st(i), s: 'tick', v: .3 });
    if (s.path) { cues.push({ t: st(i) + .02, s: 'zip', v: .35, d: .7 }); cues.push({ t: arrive(i), s: 'blip', v: .45 }); }
    else cues.push({ t: arrive(i), s: 'blip', v: .4 });
  });
  cues.push({ t: st(7) + .35, s: 'scan', v: .45 }, { t: st(7) + .62, s: 'chime', v: .4 }, { t: arrive(2) + .05, s: 'chime', v: .3 }, { t: arrive(11) + .05, s: 'chime', v: .45 });
  P_T.forEach(p => cues.push({ t: p, s: 'pop', v: .5 }, { t: p + .05, s: 'shimmer', v: .3, d: 1 }));
  cues.push({ t: OUT - .45, s: 'whoosh', v: .6 });
  const music = { bpm: 112, sections: [[0, 2.8, 1], [2.8, 15.6, 2], [15.6, DUR, 3]], fadeOut: [DUR - .8, DUR] };
  const sheet = [0.15, 0.7, 1.6, 2.6, 3.5, 4.5, 5.5, 6.6, 7.6, 8.6, 9.6, 10.5, 11.6, 12.6, 13.6, 14.7, 16.3, 18, 19.8, 21.5];

  function rowState(rowEl, actT, t, extraHl = 0) {
    const hl = $('.hl', rowEl), ck = $('.ck', rowEl);
    let o = 0;
    if (t >= actT) o = Math.max(0, 1 - (t - actT - .5) / .5);
    o = Math.min(1, Math.max(o, extraHl));
    if (t < actT) o = extraHl;
    css(hl, { opacity: o.toFixed(3) });
    if (ck) css(ck, { transform: `scale(${(t < actT ? 0 : spring(t - actT, 420, 18)).toFixed(3)})` });
  }

  function seek(t) {
    rise($('#ak'), t, .1); rise($('#ah'), t, .2);
    // cards pop in
    [[core, .45], [tri, .7], [absen, .95], [rmq, 1.25]].forEach(([e, a]) => {
      const p = t < a ? 0 : sp(t - a, 'card');
      css(e, { opacity: p < .02 ? '0' : '1', transform: `translateY(${((1 - p) * 60).toFixed(1)}px) scale(${lerp(.86, 1, p).toFixed(4)})` });
    });
    pop(ver, t, 1.5, 'ui');
    Object.keys(PATHS).forEach((k, i) => css(base[k], { opacity: smooth((t - 1.8 - i * .08) / .4).toFixed(3) }));
    $('#ring').setAttribute('transform', `rotate(${(t * 4).toFixed(2)})`);

    // active path drawing + labels
    const doneRows = {};
    let pkVisible = false;
    STEPS.forEach((s, i) => {
      const s0 = st(i);
      if (s.path) {
        const L = LEN[s.path];
        const pr = easeInOut((t - s0) / .72);
        const a = act[s.path];
        let op = t < s0 ? 0 : (t < s0 + 1.2 ? 1 : .45);
        if (t >= P_T[0]) op = .25;
        css(a, { strokeDasharray: `${L} ${L}`, strokeDashoffset: `${(L * (1 - pr)).toFixed(1)}`, opacity: String(op) });
        if (lab[s.path]) fadeIn(lab[s.path], t, s0 + .1, .3);
        if (t >= s0 && t < s0 + .78) {
          pkVisible = true;
          const at = (q) => a.getPointAtLength(clamp(q) * L);
          const ph = at(pr);
          head.setAttribute('cx', ph.x.toFixed(1)); head.setAttribute('cy', ph.y.toFixed(1));
          ghosts.forEach((g, j) => {
            const q = easeInOut((t - s0 - (5 - j) * .028) / .72);
            const p2 = at(q); g.setAttribute('cx', p2.x.toFixed(1)); g.setAttribute('cy', p2.y.toFixed(1));
          });
        }
      }
      (s.rows || []).forEach(r => { doneRows[r] = arrive(i); });
    });
    css(pk, { opacity: pkVisible ? '1' : '0' });
    // core rows
    const coreRows = $$('.arow', core);
    const p360 = t >= P_T[1] ? t - P_T[1] : -1;
    coreRows.forEach((r, i) => {
      let extra = 0;
      if (p360 >= 0) extra = Math.max(0, Math.sin(clamp((p360 - i * .07) / .7) * Math.PI)) * .85;
      if (i === 6) {
        const a = P_T[2] + .1;
        rowState(r, a, t, 0);
        css($('.tg', r), { opacity: (1 - smooth((t - P_T[2]) / .2)).toFixed(3) });
        $$('.cb', r).forEach((b, j) => pop(b, t, P_T[2] + .25 + j * .12, 'ui'));
        $$('.cl', r).forEach((b, j) => css(b, { opacity: smooth((t - P_T[2] - .32 - j * .12) / .1).toFixed(3) }));
        return;
      }
      rowState(r, doneRows[i] ?? 1e9, t, extra);
    });
    if (true) {
      const ch = $('.chain', coreRows[6]);
      css(ch, { opacity: t < P_T[2] ? '0' : '1' });
    }
    // tripay rows
    const tr = $$('.trow', tri);
    [arrive(1), arrive(2)].forEach((a, i) => css($('.hl', tr[i]), { opacity: (t < a ? 0 : Math.max(.0, 1 - (t - a - .5) / .5)).toFixed(3) }));
    // RabbitMQ messages
    const m1 = $('#msg1'), m2 = $('#msg2');
    const a5 = arrive(4), s6 = st(5);
    if (t >= a5 && t < s6 + .15) { css(m1, { opacity: '1', transform: `translateX(${(41 * 5 * easeInOut((t - a5) / (s6 - a5))).toFixed(1)}px)` }); }
    else css(m1, { opacity: '0' });
    const b0 = st(5) + .75, b1 = st(6) + .05;
    if (t >= b0 && t < b1 + .2) { css(m2, { opacity: '1', transform: `translateX(${(41 * 5 * easeInOut((t - b0) / (b1 - b0))).toFixed(1)}px)` }); }
    else css(m2, { opacity: '0' });
    // absensi
    const br = $$('.brow', absen);
    [arrive(6), arrive(7) + .3, st(8) + .05].forEach((a, i) => css($('.hl', br[i]), { opacity: (t < a ? 0 : Math.max(.0, 1 - (t - a - .5) / .5)).toFixed(3) }));
    const sc = $('#scanline'); const s8 = st(7);
    if (t >= s8 && t < s8 + .7) css(sc, { opacity: '1', transform: `translateY(${(140 * (.5 - .5 * Math.cos((t - s8) / .6 * Math.PI))).toFixed(1)}px)` });
    else css(sc, { opacity: '0' });
    const vq = t < s8 + .6 ? 0 : spring(t - s8 - .6, 380, 16);
    css($('#valid'), { opacity: vq < .02 ? '0' : '1', transform: `rotate(-8deg) scale(${lerp(1.8, 1, vq).toFixed(3)})` });
    // verify
    const av = arrive(11);
    css($('.vfill', ver), { opacity: smooth((t - av) / .15).toFixed(3) });
    const vOn = t >= av;
    css($('.vt', ver), { color: vOn ? K.ink : K.bg }); css($('.vs', ver), { color: vOn ? K.ink : K.bg });
    $('.vs', ver).textContent = vOn ? 'valid' : 'publik';
    css(ver, { transform: `scale(${(1 + .08 * punch(t, av, .05, .4)).toFixed(4)})` });

    // captions
    capEls.forEach((c, i) => {
      const s0 = st(i), nxt = i < STEPS.length - 1 ? st(i + 1) : 15.4;
      const show_ = t >= s0 - .05 && t < nxt + .4;
      css(c, { visibility: show_ ? 'visible' : 'hidden' });
      if (!show_) return;
      rise($('.cn', c), t, s0, 'text', nxt); rise($('.cl1', c), t, s0 + .05, 'text', nxt + .03); rise($('.cd', c), t, s0 + .12, 'text', nxt + .06);
    });
    // patterns
    rise($('#pkick'), t, P_T[0] - .1);
    chips.forEach((c, i) => {
      const p = t < P_T[i] ? 0 : sp(t - P_T[i], 'ui');
      css(c, { opacity: p < .02 ? '0' : '1', transform: `translateX(${((1 - p) * 60).toFixed(1)}px)` });
      const on = (i === 0 && t >= P_T[0] && t < P_T[1]) || (i === 1 && t >= P_T[1] && t < P_T[2]) || (i === 2 && t >= P_T[2]);
      css(c, { filter: on || t < P_T[0] ? 'none' : 'opacity(.55)' });
    });
    // A: flow pulses along every path, in order of the chain
    const order = ['daftar', 'create', 'callback', 'publish', 'consume', 'put', 'webhook', 'verify'];
    order.forEach((k, i) => {
      const u = t - P_T[0] - i * .12;
      let o = u < 0 ? 0 : smooth(u / .3);
      if (t > P_T[1]) o *= Math.max(.3, 1 - (t - P_T[1]) / .5);
      css(flow[k], { opacity: o.toFixed(3), strokeDashoffset: `${(-t * 140).toFixed(1)}` });
    });
    // B: 360 view
    const r360 = t < P_T[1] ? 0 : smooth((t - P_T[1]) / .3) * (t > P_T[2] ? Math.max(.35, 1 - (t - P_T[2]) / .4) : 1);
    css(coreRing, { opacity: r360.toFixed(3) });
    pop(badge360, t, P_T[1] + .1, 'ui');
    // camera
    let s = 1 + t * .0016;
    let ox = 0, oy = 0;
    if (t >= P_T[1] && t < P_T[2] + 1.6) { const k = smooth((t - P_T[1]) / .6) * (1 - smooth((t - P_T[2] - 1.0) / .6)); s += .035 * k; ox = 70 * k; }
    css(cam, { transform: `translate(${ox.toFixed(1)}px, ${oy}px) scale(${s.toFixed(4)})` });
    grain(t, .13);
    slash(t, 0, sl0);
    slash(t, OUT, sl);
  }
  return { dur: DUR, seek, cues, music, sheet };
}

// ================================================================
// SEGMENT: KARTU BAB (3 s each)
// ================================================================
const BAB = [
  ['01', 'Daftar dan bayar', 'Persetujuan data dan pembayaran Tripay sandbox'],
  ['02', 'Tiket terbit', 'Outbox, RabbitMQ, lalu tiket QR'],
  ['03', 'Scan QR di gerbang', 'Sistem absensi mitra memvalidasi tiket'],
  ['04', 'Hadir dan sertifikat', 'Webhook kehadiran lalu sertifikat PDF'],
  ['05', 'View 360 dan audit trail', 'Satu halaman per peserta, rantai audit HMAC'],
];
function segBab(idx) {
  const DUR = 3, OUT = DUR - 1 / FPS;
  const [n, title, sub] = BAB[idx];
  const A = el(`<div class="scene" style="background:${K.teal}"></div>`);
  el(sunburst('sun', 1500, 540, 40, K.teal2, .45), A);
  el(rings('ring', 1500, 540, 470, 380, K.bg, .14), A);
  el(light(400, 200, 900, 'rgba(242,246,245,.55)', .16), A);
  const num = el(`<div class="abs outline-num" style="left:96px;top:120px;font-size:560px;color:${K.lime};-webkit-text-stroke:7px ${K.lime};opacity:0">${n}</div>`, A);
  const numFill = el(`<div class="abs disp" style="left:${96 + 14}px;top:${120 + 16}px;font-size:560px;color:${K.tealDeep};line-height:.9;opacity:0">${n}</div>`, A);
  A.insertBefore(numFill, num);
  el(`<div class="abs" style="left:110px;top:640px;width:1700px">
      <div class="mask" style="display:inline-block"><div class="line kicker" id="bk" style="color:${K.lime}">Bagian ${n} dari 05</div></div>
      <div class="disp" style="font-size:${title.length > 20 ? 118 : 132}px;color:${K.bg};margin-top:18px;text-shadow:${extrude(8, K.tealDeep, 'rgba(2,20,24,.35)')}">${maskHTML('bt', title)}</div>
      <div style="margin-top:22px">${maskHTML('bs', sub, 'display:inline-block')}</div></div>`, A);
  css($('#bs'), { fontWeight: '600', fontSize: '36px', color: K.mist });
  const prog = el(`<div class="abs" style="left:110px;top:996px;display:flex;gap:10px"></div>`, A);
  const segs = BAB.map((_, i) => el(`<div style="width:${i === idx ? 120 : 64}px;height:10px;border-radius:5px;background:${i === idx ? K.lime : (i < idx ? K.bg : 'rgba(242,246,245,.25)')};transform-origin:0 50%"></div>`, prog));
  const wmS = el(`<div class="abs disp" style="right:110px;top:978px;font-size:40px;white-space:nowrap"><span style="color:${K.bg}">Event</span><span style="color:${K.lime}">BEMHIM</span></div>`, A);
  const sIn = buildSlash([K.lime, K.ink]);
  const sOut = buildSlash([K.lime, K.ink]);
  const cues = [{ t: 0.0, s: 'whoosh', v: .6 }, { t: .3, s: 'thud', v: .5 }, { t: .45, s: 'tick', v: .3 }, { t: OUT - .42, s: 'whoosh', v: .6 }];
  const music = { bpm: 112, sections: [[0, DUR, 1]], fadeOut: [DUR - .5, DUR], sting: true };
  const sheet = [0.0, 0.15, 0.3, 0.5, 0.8, 1.5, 2.3, 2.62, 2.8, 2.967];
  function seek(t) {
    const p = t < .12 ? 0 : sp(t - .12, 'heavy');
    css(num, { opacity: p < .02 ? '0' : '1', transform: `translateX(${((1 - p) * -220).toFixed(1)}px)` });
    css(numFill, { opacity: (p < .02 ? 0 : .9).toString(), transform: `translateX(${((1 - p) * -220).toFixed(1)}px)` });
    rise($('#bk'), t, .22); rise($('#bt'), t, .3); rise($('#bs'), t, .45);
    segs.forEach((s, i) => css(s, { transform: `scaleX(${sp(t - .4 - i * .05, 'text').toFixed(3)})` }));
    fadeIn(wmS, t, .5, .4);
    $('#sun').setAttribute('transform', `rotate(${(t * 4).toFixed(2)})`);
    $('#ring').setAttribute('transform', `rotate(${(-t * 7).toFixed(2)})`);
    css(cam, { transform: `scale(${(1.03 - .03 * sp(t, 'soft') + t * .006).toFixed(4)})` });
    grain(t, .13);
    slash(t, 0, sIn); slash(t, OUT, sOut);
  }
  return { dur: DUR, seek, cues, music, sheet };
}

// ================================================================
// SEGMENT: PENUTUP (12 s)
// ================================================================
function segPenutup() {
  const DUR = 12, TC = 5.4;
  const PTS = [
    ['01', 'Tiga sistem terintegrasi', 'Layanan inti, Tripay sandbox, dan absensi QR mitra lewat REST, RabbitMQ, dan webhook'],
    ['02', 'Bayar sampai tiket, otomatis', 'Callback HMAC, outbox, lalu tiket QR terbit tanpa campur tangan panitia'],
    ['03', 'Kehadiran yang bisa diaudit', 'Sertifikat terverifikasi di /verify, view 360 peserta, audit trail berantai HMAC'],
  ];
  const A = el(`<div class="scene" style="background:${K.bg}"></div>`);
  el(rings('ringA', 1700, 120, 420, 340, K.teal, .1), A);
  el(`<div class="abs" style="left:120px;top:96px">
      <div class="mask" style="display:inline-block"><div class="line kicker" id="rk" style="color:${K.teal}">Ringkasan</div></div>
      <div class="disp" style="font-size:84px;color:${K.ink};margin-top:14px">${maskHTML('rh', 'Satu alur, dari daftar sampai sertifikat.')}</div></div>`, A);
  const rows = PTS.map(([n, h, d], i) => el(`<div class="abs" style="left:120px;top:${330 + i * 200}px;width:1680px;height:172px;background:${K.paper};border-radius:28px;box-shadow:0 18px 40px rgba(15,42,34,.10), 0 2px 0 ${K.mist};display:flex;align-items:center;gap:40px;padding:0 44px;opacity:0">
      <div class="outline-num" style="font-size:118px;color:${K.teal};-webkit-text-stroke:3px ${K.teal};width:150px">${n}</div>
      <div style="width:10px;height:96px;border-radius:5px;background:${K.teal}"></div>
      <div><div class="disp" style="font-size:52px;color:${K.ink}">${h}</div><div style="font-weight:600;font-size:27px;color:${K.ink};opacity:.72;margin-top:12px">${d}</div></div></div>`, A));

  const B = el(`<div class="scene" style="background:${K.ink};visibility:hidden"></div>`);
  el(sunburst('sunB', 960, 380, 36, K.ink2, .9), B);
  el(rings('ringB', 960, 380, 560, 460, K.bg, .07), B);
  el(light(960, 380, 800, 'rgba(13,120,136,.7)', .55), B);
  const lg = el(`<div class="abs" style="left:0;top:92px;width:${W}px;display:flex;justify-content:center;align-items:center;gap:26px"><div id="plogo">${logoDisc(96)}</div><div class="mask"><div class="line kicker" id="pk2" style="color:${K.lime};font-size:24px">Kelompok 3 · Arsitektur dan Integrasi Sistem</div></div></div>`, B);
  const ty = el(`<div class="abs disp" id="ty" style="left:0;top:262px;width:${W}px;text-align:center;font-size:200px;white-space:nowrap">${'Terima kasih'.split('').map(c => `<span class="tl" style="display:inline-block;color:${K.bg};text-shadow:${extrude(12, K.teal, 'rgba(0,0,0,.45)')};white-space:pre">${c}</span>`).join('')}</div>`, B);
  const link = (lbl, url, color, y, id) => el(`<div class="abs" id="${id}" style="left:${960 - 560}px;top:${y}px;width:1120px;height:104px;border-radius:24px;background:${K.ink2};border:2px solid rgba(242,246,245,.12);display:flex;align-items:center;gap:30px;padding:0 36px;opacity:0">
      <div class="kicker" style="color:${K.mist};font-size:18px;width:230px">${lbl}</div>
      <div style="font-family:Mono;font-weight:600;font-size:40px;color:${color};white-space:nowrap">${url}</div></div>`, B);
  const l1 = link('Aplikasi', 'https://bemhim.dandi.biz.id', K.lime, 600, 'l1');
  const l2 = link('Repositori', 'github.com/daaandiii/eventbemhim', K.bg, 724, 'l2');
  const wmB = el(`<div class="abs" style="left:0;top:900px;width:${W}px;text-align:center"><span class="disp" style="font-size:52px;white-space:nowrap"><span style="color:${K.bg}">Event</span><span style="color:${K.lime}">BEMHIM</span></span><span style="font-weight:600;font-size:26px;color:${K.mist};margin-left:22px">Pendaftaran, Tiket, dan Absensi QR</span></div>`, B);
  const sIn = buildSlash([K.teal, K.ink]);
  const sMid = buildSlash([K.lime, K.teal]);
  const cues = [{ t: 0, s: 'whoosh', v: .5 }, { t: .55, s: 'tick', v: .3 }, { t: 1.2, s: 'pop', v: .4 }, { t: 1.9, s: 'pop', v: .4 }, { t: 2.6, s: 'pop', v: .4 },
    { t: TC - .4, s: 'whoosh', v: .6 }, { t: 6.0, s: 'pop', v: .35 }, { t: 6.4, s: 'pop', v: .35 }, { t: 6.9, s: 'boom', v: .55 }, { t: 7.0, s: 'chime', v: .5 }];
  const music = { bpm: 112, sections: [[0, TC, 2], [TC, DUR, 3]], fadeOut: [DUR - 1.4, DUR] };
  const sheet = [0.1, 0.6, 1.4, 2.2, 3.2, 5.0, 5.4, 5.9, 6.5, 7.2, 8.5, 10.5, 11.6, 11.96];
  function seek(t) {
    const inA = t < TC;
    show(A, inA); show(B, !inA);
    if (inA) {
      rise($('#rk'), t, .35); rise($('#rh'), t, .45);
      rows.forEach((r, i) => {
        const a = 1.15 + i * .7;
        const p = t < a ? 0 : sp(t - a, 'card');
        css(r, { opacity: p < .02 ? '0' : '1', transform: `translateX(${((1 - p) * 140).toFixed(1)}px)` });
      });
      css(cam, { transform: `scale(${(1 + t * .004).toFixed(4)})` });
    } else {
      const u = t - TC;
      $('#sunB').setAttribute('transform', `rotate(${(u * 3).toFixed(2)})`);
      $('#ringB').setAttribute('transform', `rotate(${(-u * 5).toFixed(2)})`);
      pop($('#plogo'), u, .3, 'ui'); rise($('#pk2'), u, .45);
      [l1, l2].forEach((l, i) => {
        const a = .6 + i * .4, p = u < a ? 0 : sp(u - a, 'card');
        css(l, { opacity: p < .02 ? '0' : '1', transform: `translateY(${((1 - p) * 60).toFixed(1)}px)` });
      });
      $$('.tl', ty).forEach((s, i) => {
        const a = 1.5 + i * .04;
        if (u < a) { css(s, { opacity: '0', transform: 'translateY(110px) scale(.85)' }); return; }
        const p = sp(u - a, 'heavy');
        css(s, { opacity: smooth((u - a) / .12).toFixed(3), transform: `translateY(${((1 - p) * 110).toFixed(1)}px) scale(${lerp(.85, 1, p).toFixed(3)})` });
      });
      fadeIn(wmB, u, 2.4, .5);
      css(cam, { transform: `scale(${(1.04 - .04 * sp(u, 'soft') + u * .004 + .015 * punch(u, 1.5, .05, .5)).toFixed(4)})` });
    }
    grain(t, inA ? .1 : .14); vig(inA ? .35 : 1);
    slash(t, 0, sIn);
    slash(t, TC, sMid);
    css(flashEl, { background: K.ink, opacity: smooth((t - (DUR - 1.0)) / .95).toFixed(3) });
  }
  return { dur: DUR, seek, cues, music, sheet };
}

// ---------- boot ----------
const SEGS = { pembuka: segPembuka, arsitektur: segArsitektur, penutup: segPenutup };
for (let i = 0; i < 5; i++) SEGS['bab' + (i + 1)] = () => segBab(i);

async function boot() {
  await Promise.all([
    document.fonts.load('800 100px Bricolage'), document.fonts.load('700 100px Bricolage'),
    document.fonts.load('700 30px Jakarta'), document.fonts.load('600 30px Jakarta'), document.fonts.load('800 30px Jakarta'),
    document.fonts.load('600 30px Mono'),
  ]);
  const S = SEGS[SEG]();
  await Promise.all([...document.images].map(i => i.decode().catch(() => {})));
  await document.fonts.ready;
  window.SEGINFO = { seg: SEG, dur: S.dur, fps: FPS, cues: S.cues, music: S.music, sheet: S.sheet };
  window.seek = (t) => { S.seek(t); return true; };
  S.seek(0);
  window.__ready = true;
}
window.ready = boot();
