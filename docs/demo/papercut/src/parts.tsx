// Bagian bersama untuk kanvas 16:9 (kit papercut berukuran 1080x1920, jadi dinding, banner, dan
// panah dibuat ulang di sini tanpa menyentuh src/lib).
import React from 'react';
import {Audio} from '@remotion/media';
import {AbsoluteFill, Easing, Img, interpolate, random, Sequence, spring, staticFile, useCurrentFrame, useVideoConfig} from 'remotion';
import {C, FONT, ROOM, type RoomColor} from './lib/tokens';
import {Boil, GRAIN, GrainOverlay, Paper, PaperDefs, PopIn, Slab} from './lib/paper/kit';
import {FilmWeave} from './lib/paper/look';

export const W = 1920;
export const H = 1080;
const clamp = {extrapolateLeft: 'clamp', extrapolateRight: 'clamp'} as const;
export const INK = '#0F2A22';

// Efek suara dari bank audio.py (public/sfx/*.wav), dipicu pada frame `at`.
export const Sfx: React.FC<{at: number; name: 'pop' | 'stamp' | 'whoosh' | 'zip' | 'tick' | 'chime'; volume?: number}> = ({at, name, volume = 0.5}) => (
  <Sequence from={Math.max(0, at)} layout="none" name={`sfx ${name}`}>
    <Audio src={staticFile(`sfx/${name}.wav`)} volume={volume} />
  </Sequence>
);

// Dinding kertas berwarna + lantai selebar kanvas (Room di kit hanya 1120 px).
export const Room16: React.FC<{color: RoomColor | string; floorY?: number}> = ({color, floorY = 900}) => (
  <AbsoluteFill style={{backgroundColor: color in ROOM ? ROOM[color as RoomColor] : color}}>
    <Img src={staticFile('assets/wall.png')} style={{position: 'absolute', inset: 0, width: '100%', height: '100%', objectFit: 'cover', mixBlendMode: 'multiply', opacity: 0.85}} />
    <AbsoluteFill style={{background: 'radial-gradient(ellipse at 50% 40%, rgba(255,255,255,0.10) 0%, rgba(0,0,0,0) 45%, rgba(0,0,0,0.34) 100%)'}} />
    <Slab x={-20} y={floorY} w={W + 40} h={H - floorY + 20} r={0} color={C.floor} grain={0.6} />
    <Slab x={-20} y={floorY - 22} w={W + 40} h={26} r={0} color={C.woodLo} shade={C.floorLo} shadeH={0.35} />
    <AbsoluteFill style={{top: floorY, height: 70, background: 'linear-gradient(rgba(0,0,0,0.28), rgba(0,0,0,0))'}} />
  </AbsoluteFill>
);

// Banner kertas berlakban berisi takeaway; masuk dengan pegas di frame `at`, mendidih tiap 2 frame.
export const Banner16: React.FC<{text: string; at?: number; seed?: string; y?: number}> = ({text, at = 0, seed = 'b', y = 58}) => {
  const f = useCurrentFrame();
  const {fps} = useVideoConfig();
  const s = spring({frame: f - at, fps, config: {damping: 14, stiffness: 220, mass: 0.6}});
  // Sfx selalu terpasang (from absolut) agar audionya terkumpul utuh; banner baru tampil sejak `at`.
  const sfx = <Sfx at={at} name="whoosh" volume={0.25} />;
  if (f < at) return sfx;
  return (
    <Boil seed={`b${seed}`}>
      {sfx}
      <div style={{position: 'absolute', top: y, left: 0, right: 0, display: 'flex', justifyContent: 'center'}}>
        <div style={{position: 'relative', rotate: `${-1 + (random(seed) - 0.5) * 0.8}deg`, scale: String(0.9 + 0.1 * s), opacity: Math.min(1, s * 1.6)}}>
          <div style={{
            backgroundColor: C.cream, backgroundImage: `url(${GRAIN})`, backgroundSize: '520px', backgroundBlendMode: 'multiply',
            padding: '20px 42px 22px', fontFamily: FONT.banner, fontSize: 52, lineHeight: 1.05, color: C.ink,
            textTransform: 'uppercase', whiteSpace: 'nowrap', filter: 'url(#torn) drop-shadow(2px 6px 8px rgba(0,0,0,0.38))',
          }}>{text}</div>
          {[{left: -34, rotate: '-35deg'}, {right: -34, rotate: '35deg'}].map((p, i) => (
            <div key={i} style={{position: 'absolute', top: -14, width: 110, height: 40, background: C.tape, opacity: 0.8, filter: 'url(#torn)', ...p}} />
          ))}
        </div>
      </div>
    </Boil>
  );
};

// Blok sistem untuk diagram: kartu kertas dengan judul dan subjudul; (x, y) = pusat.
export const Node: React.FC<{x: number; y: number; w?: number; h?: number; title: string; sub?: string; color?: string; ink?: string; at: number; seed?: string; glyph?: string}> = (
  {x, y, w = 300, h = 130, title, sub, color = C.cream, ink = C.ink, at, seed = title, glyph},
) => (
  <PopIn at={at} seed={seed} origin={`${x}px ${y}px`}>
    <Sfx at={at} name="pop" volume={0.45} />
    <Paper lift={8}>
      <Slab x={x - w / 2} y={y - h / 2} w={w} h={h} color={color} r={10} shade="rgba(0,0,0,0.16)" shadeH={0.1} hi="rgba(255,255,255,0.14)" hiH={0.08} />
    </Paper>
    <div style={{position: 'absolute', left: x - w / 2, top: y - h / 2, width: w, height: h, display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 4, color: ink, textAlign: 'center'}}>
      <div style={{fontFamily: FONT.banner, fontSize: glyph ? 30 : 34, lineHeight: 1.05}}>{glyph ? <span style={{marginRight: 10}}>{glyph}</span> : null}{title}</div>
      {sub ? <div style={{fontFamily: FONT.label, fontWeight: 700, fontSize: 21, opacity: 0.78, lineHeight: 1.15}}>{sub}</div> : null}
    </div>
  </PopIn>
);

// Panah kertas tebal yang tergambar dari a ke b mulai frame `at`, dengan label opsional di tengah.
export const Arrow: React.FC<{a: [number, number]; b: [number, number]; at: number; dur?: number; color?: string; label?: string; bend?: number; labelColor?: string}> = (
  {a, b, at, dur = 12, color = C.creamHi, label, bend = 0, labelColor = C.ink},
) => {
  const f = useCurrentFrame();
  const p = interpolate(f, [at, at + dur], [0, 1], {...clamp, easing: Easing.out(Easing.cubic)});
  const sfx = <Sfx at={at} name="zip" volume={0.18} />;
  if (p <= 0) return sfx;
  const mx = (a[0] + b[0]) / 2, my = (a[1] + b[1]) / 2;
  const dx = b[0] - a[0], dy = b[1] - a[1], len = Math.hypot(dx, dy);
  const cx = mx - (dy / len) * bend, cy = my + (dx / len) * bend;
  const d = `M ${a[0]} ${a[1]} Q ${cx} ${cy} ${b[0]} ${b[1]}`;
  const ang = Math.atan2(b[1] - cy, b[0] - cx);
  const head = p > 0.92;
  return (
    <AbsoluteFill style={{filter: 'url(#torn) drop-shadow(2px 5px 6px rgba(0,0,0,0.35))'}}>
      {sfx}
      <svg width={W} height={H} style={{position: 'absolute', inset: 0}}>
        <path d={d} fill="none" stroke={color} strokeWidth={12} strokeLinecap="round" pathLength={1} strokeDasharray="1" strokeDashoffset={1 - p} />
        {head ? (
          <polygon
            points="0,0 -30,-18 -30,18"
            fill={color}
            transform={`translate(${b[0]} ${b[1]}) rotate(${(ang * 180) / Math.PI})`}
          />
        ) : null}
      </svg>
      {label && p > 0.6 ? (
        <div style={{position: 'absolute', left: (mx + cx) / 2, top: (my + cy) / 2, translate: '-50% -50%', background: C.sparkYellow, color: labelColor, fontFamily: FONT.label, fontWeight: 800, fontSize: 21, padding: '5px 13px 6px', borderRadius: 6, whiteSpace: 'nowrap', rotate: `${(random(label) - 0.5) * 6}deg`, backgroundImage: `url(${GRAIN})`, backgroundSize: '400px', backgroundBlendMode: 'multiply'}}>{label}</div>
      ) : null}
    </AbsoluteFill>
  );
};

// Bingkai setiap segmen: filter kertas, goyang film, butir, serta pudar dari/ke tinta di tepi
// agar tersambung mulus dengan rekaman (assemble.mjs juga memakai tinta di batas bagian).
export const Frame: React.FC<{dur: number; children: React.ReactNode}> = ({dur, children}) => {
  const f = useCurrentFrame();
  const ink = Math.max(interpolate(f, [0, 8], [1, 0], clamp), interpolate(f, [dur - 9, dur - 1], [0, 1], clamp));
  return (
    <AbsoluteFill style={{backgroundColor: '#1a1a1a'}}>
      <PaperDefs />
      <FilmWeave>{children}</FilmWeave>
      <GrainOverlay />
      <AbsoluteFill style={{backgroundColor: INK, opacity: ink}} />
    </AbsoluteFill>
  );
};
