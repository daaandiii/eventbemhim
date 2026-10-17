#!/usr/bin/env python3
"""Synthesised music bed + SFX for one motion segment (numpy only, no samples).

usage: python3 audio.py <seg.cues.json> <out_base> [--no-music]
writes <out_base>.music.wav, <out_base>.sfx.wav, <out_base>.mix.wav (48 kHz stereo)
Cue file = window.SEGINFO from comp.js: {dur, cues:[{t,s,v,d}], music:{bpm, sections:[[t0,t1,level]], fadeOut, sting}}
Loudness (-14 LUFS) is applied afterwards by render.mjs (ffmpeg loudnorm, two-pass).
"""
import json
import sys
import wave

import numpy as np

SR = 48000
RNG = np.random.default_rng(7)


def midi(m):
    return 440.0 * 2 ** ((m - 69) / 12)


def tt(d):
    return np.arange(int(d * SR)) / SR


def band(x, lo=None, hi=None):
    """Crude FFT band filter with soft edges."""
    n = len(x)
    if n == 0:
        return x
    X = np.fft.rfft(x)
    f = np.fft.rfftfreq(n, 1 / SR)
    g = np.ones_like(f)
    if lo:
        g *= 1 / (1 + (lo / np.maximum(f, 1)) ** 4)
    if hi:
        g *= 1 / (1 + (f / hi) ** 4)
    return np.fft.irfft(X * g, n)


def noise(d):
    return RNG.uniform(-1, 1, int(d * SR))


def tri(ph):
    return 2 / np.pi * np.arcsin(np.sin(ph))


def env_ad(n, a, dcy):
    t = np.arange(n) / SR
    e = np.minimum(1, t / max(a, 1e-4)) * np.exp(-np.maximum(0, t - a) / dcy)
    return e


def sweep_sine(f0, f1, d, curve=1.0):
    t = tt(d)
    f = f0 + (f1 - f0) * (t / d) ** curve
    return np.sin(2 * np.pi * np.cumsum(f) / SR)


def place(buf, sig, t, gain=1.0, pan=0.0):
    i = int(t * SR)
    if i >= buf.shape[1] or len(sig) == 0:
        return
    if i < 0:
        sig = sig[-i:]
        i = 0
    n = min(len(sig), buf.shape[1] - i)
    l, r = np.cos((pan + 1) * np.pi / 4), np.sin((pan + 1) * np.pi / 4)
    buf[0, i:i + n] += sig[:n] * gain * l * 1.414
    buf[1, i:i + n] += sig[:n] * gain * r * 1.414


def reverb(x, d=1.1, mix=0.18):
    ir = noise(d) * np.exp(-tt(d) * 5.5)
    ir = band(ir, 200, 7000)
    ir /= np.sqrt((ir ** 2).sum())
    out = np.empty_like(x)
    for c in range(2):
        n = len(x[c]) + len(ir)
        y = np.fft.irfft(np.fft.rfft(x[c], n) * np.fft.rfft(ir, n), n)[:len(x[c])]
        out[c] = x[c] * (1 - mix) + y * mix * 2.2
    return out


# ---------------------------------------------------------------- SFX
def s_whoosh(d=.45):
    n = noise(d)
    lo, hi = band(n, 150, 900), band(n, 1500, 7000)
    t = tt(d) / d
    x = np.sin(np.pi * t)
    e = np.sin(np.pi * np.clip(t, 0, 1)) ** 2 * (t ** .6)
    return (lo * (1 - x) + hi * x) * e * 1.6


def s_thud():
    d = .45
    s = sweep_sine(110, 42, d, .35) * np.exp(-tt(d) * 9)
    c = band(noise(.02), 100, 2500) * np.exp(-tt(.02) * 200)
    s[:len(c)] += c * .6
    return s


def s_stamp():
    d = .25
    s = sweep_sine(180, 70, d, .4) * np.exp(-tt(d) * 16) * .7
    b = band(noise(d), 800, 3500) * np.exp(-tt(d) * 38)
    return s + b * .7


def s_tick():
    d = .05
    return np.sin(2 * np.pi * 2300 * tt(d)) * np.exp(-tt(d) * 90) * .6


def s_pop():
    d = .12
    return sweep_sine(480, 1150, d, .5) * env_ad(int(d * SR), .004, .04) * .7


def s_blip():
    d = .16
    t = tt(d)
    s = np.sin(2 * np.pi * 1320 * t) * (t < .06) + np.sin(2 * np.pi * 1760 * t) * (t >= .06)
    return s * env_ad(len(t), .003, .07) * .45


def s_zip(d=.7):
    n = band(noise(d), 2500, 9000)
    t = tt(d) / d
    return n * np.sin(np.pi * t) ** 2 * .35


def s_scan():
    d = .55
    s = sweep_sine(700, 1500, d, 1) * np.sin(np.pi * tt(d) / d) * .35
    return s


def s_chime():
    d = 1.6
    t = tt(d)
    s = np.zeros_like(t)
    for f, a, k in [(1174.7, 1, 3), (1174.7 * 2.76, .35, 6), (1760, .6, 3.5), (2349, .25, 7)]:
        s += a * np.sin(2 * np.pi * f * t) * np.exp(-t * k)
    return s * env_ad(len(t), .003, 10) * .32


def s_shimmer(d=.8):
    out = np.zeros(int((d + .8) * SR))
    notes = [74, 78, 81, 86, 90]
    for i, m in enumerate(notes):
        nd = .7
        t = tt(nd)
        s = np.sin(2 * np.pi * midi(m) * t) * np.exp(-t * 6) * .22
        j = int(i * d / len(notes) * SR)
        out[j:j + len(s)] += s
    return out


def s_riser(d=1.3):
    t = tt(d)
    n = noise(d)
    hi = band(n, 2000, 9000)
    lo = band(n, 300, 1500)
    x = (t / d)
    s = (lo * (1 - x) + hi * x) * x ** 2 * .9
    s += sweep_sine(180, 900, d, 1.6) * x ** 2.5 * .25
    return s


def s_boom():
    d = 2.0
    t = tt(d)
    s = sweep_sine(70, 34, d, .3) * np.exp(-t * 2.4) * 1.1
    s += band(noise(d), 40, 600) * np.exp(-t * 6) * .9
    s += band(noise(d), 2000, 9000) * np.exp(-t * 14) * .25
    return s


def s_sting():
    d = 1.4
    t = tt(d)
    s = np.zeros_like(t)
    for m in [47, 50, 54, 59]:
        s += tri(2 * np.pi * midi(m) * t) * .18
    return band(s, 60, 1800) * env_ad(len(t), .01, .45)


def s_shutter():
    out = np.zeros(int(.6 * SR))
    for i in range(6):
        c = band(noise(.03), 600, 4000) * np.exp(-tt(.03) * 140) * .7
        j = int(i * .035 * SR)
        out[j:j + len(c)] += c
    w = s_whoosh(.4) * .6
    out[:len(w)] += w
    return out


SFX = {
    'whoosh': lambda c: s_whoosh(c.get('d', .45)), 'thud': lambda c: s_thud(), 'stamp': lambda c: s_stamp(),
    'tick': lambda c: s_tick(), 'pop': lambda c: s_pop(), 'blip': lambda c: s_blip(), 'zip': lambda c: s_zip(c.get('d', .7)),
    'scan': lambda c: s_scan(), 'chime': lambda c: s_chime(), 'shimmer': lambda c: s_shimmer(c.get('d', .8)),
    'riser': lambda c: s_riser(c.get('d', 1.3)), 'boom': lambda c: s_boom(), 'sting': lambda c: s_sting(), 'shutter': lambda c: s_shutter(),
}
# sounds that end exactly at the cue (riser) are placed earlier
PRE = {'riser': lambda c: c.get('d', 1.3)}
PAN = {'whoosh': (-.5, .5), 'zip': (-.3, .3)}


# ---------------------------------------------------------------- music
CHORDS = [[50, 57, 62, 66], [47, 54, 59, 62], [43, 55, 59, 62], [45, 57, 61, 64]]  # D Bm G A
BASS = [38, 35, 31, 33]


def level_env(sections, dur, lvl, fade=.12):
    """gain curve (0..1) that is 1 where section level >= lvl."""
    t = np.arange(int(dur * SR)) / SR
    g = np.zeros_like(t)
    for t0, t1, L in sections:
        if L >= lvl:
            a = np.clip((t - t0) / fade, 0, 1) if t0 > 0 else np.ones_like(t)
            b = np.clip((t1 - t) / fade, 0, 1) if t1 < dur else np.ones_like(t)
            g = np.maximum(g, np.minimum(a, b))
    return g


def music(info):
    dur = info['dur']
    m = info.get('music', {})
    bpm = m.get('bpm', 112)
    beat = 60 / bpm
    n = int(dur * SR)
    pad, drums, bass, arp = (np.zeros((2, n)) for _ in range(4))
    nbeats = int(dur / beat) + 2
    for b in range(nbeats):
        tb = b * beat
        bar = (b // 4) % 4
        ch = CHORDS[bar]
        # pad: one chord per bar
        if b % 4 == 0:
            d = beat * 4 + .3
            t = tt(d)
            s = np.zeros_like(t)
            for i, mm in enumerate(ch):
                for det in (-.07, .07):
                    s += tri(2 * np.pi * midi(mm + 12) * (1 + det / 100) * t) * .07
            s = band(s, 80, 2200) * np.minimum(1, t / .25) * np.minimum(1, (d - t) / .3)
            place(pad, s, tb, 1, -.2)
            place(pad, s, tb + .011, .8, .2)
        # kick
        if b % 2 == 0:
            d = .32
            k = sweep_sine(120, 46, d, .3) * np.exp(-tt(d) * 11)
            place(drums, k, tb, .9)
        # clap on 2 & 4 (level 3 only, handled by gain below via separate buffer)
        # hats on 8ths
        for h in (0, .5):
            hd = .05
            hh = band(noise(hd), 6000, 15000) * np.exp(-tt(hd) * 70)
            place(drums, hh, tb + h * beat, .16 if h else .09, .25)
        # bass: root on beats, octave on offbeat
        bd = beat * .9
        t = tt(bd)
        f = midi(BASS[bar])
        s = (np.sin(2 * np.pi * f * t) + .35 * np.sin(2 * np.pi * 2 * f * t)) * np.exp(-t * 3.2) * np.minimum(1, t / .01)
        place(bass, np.tanh(s * 1.5) * .45, tb)
        # arp 8ths
        tones = ch[1:] + [ch[1] + 12, ch[2] + 12]
        for h in range(2):
            mm = tones[(b * 2 + h) % len(tones)] + 12
            ad = .32
            t = tt(ad)
            s = (np.sin(2 * np.pi * midi(mm) * t) + .3 * tri(2 * np.pi * midi(mm) * 2 * t)) * np.exp(-t * 10) * np.minimum(1, t / .003)
            place(arp, s * .16, tb + h * beat / 2, 1, .35 if h else -.35)
    claps = np.zeros((2, n))
    for b in range(nbeats):
        if b % 4 in (1, 3):
            cd = .2
            c = band(noise(cd), 900, 5000) * (np.exp(-tt(cd) * 30) + .5 * np.exp(-np.abs(tt(cd) - .012) * 400))
            place(claps, c * .35, b * beat)
    secs = m.get('sections', [[0, dur, 2]])
    g1, g2, g3 = (level_env(secs, dur, L) for L in (1, 2, 3))
    out = pad * np.maximum(g1, g2) + arp * (g1 * .45 + g2 * .55) + bass * g2 + drums * g2 + claps * g3
    out += arp * g3 * .4 + pad * g3 * .3
    if m.get('sting'):
        out *= 0
        st = s_sting() * 1.3 + 0
        place(out, band(st, 60, 3000), 0, 1)
        sh = s_shimmer(.5)
        place(out, sh, .3, .8)
        t = tt(1.6)
        k = sweep_sine(110, 42, 1.0, .35)
        place(out, k * np.exp(-tt(1.0) * 6) * .7, .3)
    fo = m.get('fadeOut')
    t = np.arange(n) / SR
    fin = np.clip(t / .25, 0, 1)
    out *= fin
    if fo:
        out *= np.clip((fo[1] - t) / (fo[1] - fo[0]), 0, 1)
    return reverb(out, 1.2, .2)


def sfx(info):
    dur = info['dur']
    buf = np.zeros((2, int(dur * SR)))
    for i, c in enumerate(info['cues']):
        s = c['s']
        if s not in SFX:
            continue
        sig = SFX[s](c)
        t0 = c['t'] - (PRE[s](c) if s in PRE else 0)
        pan = 0.0
        if s in PAN:
            pan = PAN[s][i % 2]
        place(buf, sig, t0, c.get('v', .5), pan)
    return reverb(buf, .9, .15)


def write(path, x):
    x = np.clip(x, -1, 1)
    pcm = (x.T * 32767).astype('<i2')
    with wave.open(path, 'wb') as w:
        w.setnchannels(2)
        w.setsampwidth(2)
        w.setframerate(SR)
        w.writeframes(pcm.tobytes())


def main():
    cue_file, base = sys.argv[1], sys.argv[2]
    no_music = '--no-music' in sys.argv
    info = json.load(open(cue_file))
    mu = music(info)
    fx = sfx(info)
    mu *= .55 / max(1e-6, np.abs(mu).max())
    fx *= .8 / max(1e-6, np.abs(fx).max())
    mix = fx + (0 if no_music else mu * .75)
    mix /= max(1.0, np.abs(mix).max() / .95)
    write(base + '.music.wav', mu)
    write(base + '.sfx.wav', fx)
    write(base + '.mix.wav', mix)


if __name__ == '__main__':
    main()
