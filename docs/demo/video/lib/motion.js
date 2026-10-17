// Motion primitives. Every function here is a pure function of its inputs,
// so any frame can be rendered in any order (window.seek(t)).

export const clamp = (x, a = 0, b = 1) => Math.min(b, Math.max(a, x));
export const lerp = (a, b, t) => a + (b - a) * t;
export const inv = (a, b, x) => clamp((x - a) / (b - a));

// Closed-form damped spring from 0 to 1 (mass 1, starts at rest).
export function spring(t, k = 170, d = 26) {
  if (t <= 0) return 0;
  const w0 = Math.sqrt(k), z = d / (2 * w0);
  if (z < 1) {
    const wd = w0 * Math.sqrt(1 - z * z);
    return 1 - Math.exp(-z * w0 * t) * (Math.cos(wd * t) + (z * w0 / wd) * Math.sin(wd * t));
  }
  if (Math.abs(z - 1) < 1e-6) return 1 - Math.exp(-w0 * t) * (1 + w0 * t);
  const s = Math.sqrt(z * z - 1), r1 = -w0 * (z - s), r2 = -w0 * (z + s);
  const A = r2 / (r1 - r2), B = -r1 / (r1 - r2);
  return 1 + A * Math.exp(r1 * t) + B * Math.exp(r2 * t);
}

// Presets (k, d) from the spring-motion table.
export const SP = {
  text: [170, 27],   // no overshoot
  ui: [380, 22],     // UI pop, small overshoot
  heavy: [90, 15],   // logo / wordmark
  soft: [120, 22],
  card: [260, 19],
};
export const sp = (t, preset = 'text') => spring(t, ...SP[preset]);

// Smooth easing helpers (for transitions, not for objects).
export const smooth = (x) => { x = clamp(x); return x * x * (3 - 2 * x); };
export const easeInOut = (x) => { x = clamp(x); return x < .5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2; };
export const easeOut = (x) => 1 - Math.pow(1 - clamp(x), 3);
export const easeIn = (x) => Math.pow(clamp(x), 3);

// Seeded hash in [0,1).
export function hash(n) {
  const s = Math.sin(n * 127.1 + 311.7) * 43758.5453123;
  return s - Math.floor(s);
}

// Decaying shake from start time t0.
export function shake(t, t0, amp = 10, freq = 22, decay = 7) {
  const u = t - t0;
  if (u < 0) return 0;
  return amp * Math.exp(-decay * u) * Math.sin(u * freq * Math.PI * 2 * 0.25);
}

// Punch: quick 0 -> 1 -> 0 envelope for zoom snaps.
export function punch(t, t0, up = .06, down = .45) {
  const u = t - t0;
  if (u < 0) return 0;
  if (u < up) return u / up;
  return Math.exp(-(u - up) / (down / 4));
}

// Hard text extrusion (stacked offsets) + long soft drop.
export function extrude(n, color, soft = 'rgba(0,0,0,.35)', dx = 1, dy = 1) {
  const parts = [];
  for (let i = 1; i <= n; i++) parts.push(`${i * dx}px ${i * dy}px 0 ${color}`);
  parts.push(`${n * dx + 6}px ${n * dy + 18}px 30px ${soft}`);
  return parts.join(',');
}

// Core-shadow shading helper for flat SVG shapes (light from top-left).
let UID = 0;
export function sh(shape, fill, shade, ox = -10, oy = -9, sw = 4, stroke = '#0B1F19') {
  const id = 'c' + (UID++);
  return `<clipPath id="${id}">${shape}</clipPath>` +
    `<g clip-path="url(#${id})"><g fill="${shade}">${shape}</g>` +
    `<g fill="${fill}" transform="translate(${ox} ${oy})">${shape}</g></g>` +
    `<g fill="none" stroke="${stroke}" stroke-width="${sw}" stroke-linejoin="round">${shape}</g>`;
}

// Style setter that skips unchanged values.
export function css(el, props) {
  if (!el) return;
  for (const k in props) {
    const v = props[k];
    if (el.__s === undefined) el.__s = {};
    if (el.__s[k] !== v) { el.style[k] = v; el.__s[k] = v; }
  }
}
