"""Pilih take narasi terbaik per baris, pangkas hening, lalu tulis waktu narasi.

  python plan_vo.py [--estimate]

Masukan:  narration/script.json, artifacts/video/pc/vo/takes/<id>_s<seed>.wav,
          artifacts/video/pc/vo/asr_takes.json (dari zetset-reels/alat/asr_id.py)
Keluaran: artifacts/video/pc/vo/final/<id>.wav, src/vo.json (dibaca adegan Remotion),
          artifacts/video/pc/vo/place.json (dibaca assemble.mjs: bagian, detik mulai, berkas)
--estimate menulis src/vo.json dari perkiraan 2,8 kata/dtk (sebelum TTS selesai).
Baris dengan "at": null menyambung baris sebelumnya setelah GAP detik (bagian papercut).
"""
import json, re, sys, difflib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[4]
PC = ROOT / 'docs/demo/papercut'
VO = ROOT / 'artifacts/video/pc/vo'
GAP, RATE = 0.45, 2.8
TAIL = {'pembuka': 1.0, 'arsitektur': 1.4, 'penutup': 2.2}
BAB_MIN = 3.0


def rec_durations():
    """Durasi bagian rekaman s1..s5, dihitung seperti assemble.mjs (interval + hold)."""
    tl = json.loads((ROOT / 'artifacts/video/rec/run/timeline.json').read_text())
    return {s['id']: round(sum(iv.get('hold', iv['b'] - iv['a']) for iv in s['iv']), 3) for s in tl['sections']}


def norm(s):
    return re.sub(r'[^a-z0-9 ]', '', s.lower().replace('-', ' ')).split()


def pick(line, asr):
    """Take dengan transkrip paling mirip teks lisan; seri -> yang lebih pendek."""
    best = None
    if line.get('take'):  # take dipaksa setelah QA dengar/ASR
        p = next(k for k in asr if k.endswith('/' + line['take']))
        v = asr[p]
        return p, v, difflib.SequenceMatcher(None, norm(line['tts']), norm(v['text'])).ratio()
    for p, v in asr.items():
        if not re.search(rf'/{re.escape(line["id"])}_s\d+\.wav$', p):
            continue
        sim = difflib.SequenceMatcher(None, norm(line['tts']), norm(v['text'])).ratio()
        key = (round(sim, 2), -v['dur'])
        if best is None or key > best[0]:
            best = (key, p, v, sim)
    if best is None:
        sys.exit(f'tidak ada take untuk {line["id"]}')
    return best[1], best[2], best[3]


def trim(src, dst, words):
    import numpy as np, soundfile as sf
    a, sr = sf.read(src, dtype='float32')
    mono = a if a.ndim == 1 else a.mean(1)
    env = np.abs(mono) > 0.012
    idx = np.flatnonzero(env)
    s = max(0, idx[0] - int(0.04 * sr)) if len(idx) else 0
    e = min(len(mono), idx[-1] + int(0.12 * sr)) if len(idx) else len(mono)
    dst.parent.mkdir(parents=True, exist_ok=True)
    sf.write(dst, a[s:e], sr, subtype='PCM_16')
    off = s / sr
    return (e - s) / sr, [{'w': w['w'], 's': round(max(0, w['s'] - off), 3), 'e': round(max(0, w['e'] - off), 3)} for w in words]


def main():
    est = '--estimate' in sys.argv
    script = json.loads((PC / 'narration/script.json').read_text())
    asr = {} if est else json.loads((VO / 'asr_takes.json').read_text())
    recs = rec_durations()
    parts, place, report = {}, [], []
    for ln in script:
        part = parts.setdefault(ln['part'], {'lines': []})
        if est:
            dur, words, sim, take = len(ln['tts'].split()) / RATE, [], 1.0, '-'
        else:
            take, v, sim = pick(ln, asr)
            out = VO / 'final' / f'{ln["id"]}.wav'
            dur, words = trim(VO / take, out, v['words'])
            place.append({'part': ln['part'], 'id': ln['id'], 'file': str(out)})
        prev = part['lines'][-1] if part['lines'] else None
        at = ln['at'] if ln['at'] is not None else (prev['at'] + prev['dur'] + GAP)
        part['lines'].append({'id': ln['id'], 'at': round(at, 3), 'dur': round(dur, 3), 'text': ln['text'], 'words': words})
        if place:
            place[-1]['at'] = round(at, 3)
        report.append(f'{ln["id"]:5} {ln["part"]:10} at {at:6.2f} dur {dur:5.2f} sim {sim:.2f} {Path(take).name}')
    warn = []
    for name, p in parts.items():
        end = max(l['at'] + l['dur'] for l in p['lines'])
        if name in recs:
            p['dur'] = recs[name]
        elif name.startswith('bab'):
            p['dur'] = round(max(BAB_MIN, end + 0.7), 3)
        else:
            p['dur'] = round(end + TAIL[name], 3)
        ls = p['lines']
        for a, b in zip(ls, ls[1:]):
            if b['at'] < a['at'] + a['dur'] + 0.15:
                warn.append(f'{name}: {b["id"]} mulai {b["at"]:.2f} sebelum {a["id"]} selesai {a["at"] + a["dur"]:.2f}')
        if end > p['dur'] - 0.2:
            warn.append(f'{name}: narasi selesai {end:.2f} melewati durasi bagian {p["dur"]:.2f}')
    (PC / 'src/vo.json').write_text(json.dumps({'parts': parts}, ensure_ascii=False, indent=1))
    if not est:
        (VO / 'place.json').write_text(json.dumps(place, indent=1))
    print('\n'.join(report))
    total = sum(p['dur'] for p in parts.values())
    print(f'total {total:.1f} dtk ({int(total // 60)}:{int(total % 60):02d})')
    print('\n'.join('! ' + w for w in warn) or 'tanpa tumpang tindih')


if __name__ == '__main__':
    main()
