# Segmen papercut video demo (v2)

Versi kedua video demo memakai gaya papercut (kertas potong bertekstur, kit dari library papercut-explainer) untuk pembuka, arsitektur, kartu bab, dan penutup, ditambah narasi suara. Inti video tetap rekaman layar aplikasi nyata (`../video/record-demo.mjs`); hasil rakitan `artifacts/video/Demo_Kelompok3_EventBEMHIM_v2.mp4`.

| Berkas | Fungsi |
|---|---|
| `narration/script.json` | naskah per baris: `part` (segmen), `at` (detik dalam segmen; `null` = menyambung baris sebelumnya), `text` (teks layar), `tts` (ejaan bantu untuk mesin suara), `take` (opsional, take yang dipaksa setelah QA) |
| `tools/plan_vo.py` | memilih take terbaik per baris dari transkrip ASR, memangkas hening, menulis `src/vo.json` (waktu kata untuk isyarat adegan) dan `artifacts/video/pc/vo/place.json` (dibaca assemble) |
| `src/*.tsx` | satu komposisi Remotion 1920x1080 per segmen; semua isyarat animasi diturunkan dari waktu kata narasi (`src/vo.ts`) |
| `src/parts.tsx` | dinding, banner berlakban, blok diagram, panah, dan SFX versi 16:9 (kit di `src/lib` berukuran 9:16 dan tidak diubah) |
| `public/sfx/*.wav` | efek suara dari bank sintetis `../video/audio.py` |

## Alur

```bash
# 1. suara: dua take per baris, suara acuan pria (VoxCPM2 mode gabungan, alat milik seri ZetSet)
T=~/dev/zetset-ops/konten/zetset-reels/alat/tts.sh
$T artifacts/video/pc/vo/txt/<id>.txt artifacts/video/pc/vo/takes/<id>_s42.wav 42
# 2. QA ASR (whisper) lalu pilih take dan waktu
~/.local/share/papercut-explainer/asr-venv/bin/python ~/dev/zetset-ops/konten/zetset-reels/alat/asr_id.py artifacts/video/pc/vo/takes/*.wav > artifacts/video/pc/vo/asr_takes.json
~/.local/share/papercut-explainer/tools-venv/bin/python docs/demo/papercut/tools/plan_vo.py
# 3. render segmen (lambat: ±3 menit per 20 dtk karena filter kertas) dan rakit
docs/demo/papercut/tools/render.sh
node docs/demo/video/assemble.mjs --pc
```

`plan_vo.py --estimate` menulis `src/vo.json` perkiraan (2,8 kata/dtk) agar adegan bisa dipratinjau sebelum suara ada (`npx remotion studio`).

## Catatan

- Baris narasi rekaman ditaruh pada detik caption-nya (`at`), jadi suara mengikuti aksi di layar; `plan_vo.py` memperingatkan bila baris bertumpuk atau melewati durasi bagian.
- Istilah teknis diucapkan lewat ejaan bantu di `tts` (mis. "kolbek", "ha em a se", "Rebit em kyu"). Dua kalimat diganti setelah QA ASR karena salah ucap konsisten: "pindaian" menjadi "hasil pindai", "audit trail" menjadi "jejak audit".
- Isyarat kata yang tidak ditemukan di ASR maupun teks membuat render gagal (`src/vo.ts`), agar animasi tidak diam-diam muncul di awal baris.
- `src/lib` adalah salinan kit (sync_kit.sh); backdrop vertikal dan tekstur yang tidak dipakai tidak masuk git.
