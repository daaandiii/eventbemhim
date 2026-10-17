# Alat Dokumen Eventbemhim

Pembangun laporan (DOCX + PDF), slide (PPTX), dan gerbang mutu dokumen sesuai docs/PLAN.md §10.4-§10.8.

## Pasang

```sh
cd docs/tools
npm ci            # docx 9.11.0, pptxgenjs 4.0.1, marked 18.0.14, yaml 2.9.1, playwright-core 1.64.1 (versi dipin)
```

PDF dirender Google Chrome terpasang (playwright-core `channel: 'chrome'`, tanpa unduhan peramban). Butuh juga poppler (`pdfinfo`, `pdftotext`, `pdffonts`) dan `sips` (macOS) untuk kompresi gambar.

## Perintah

| Perintah | Fungsi |
|---|---|
| `npm run metrics -- --artifacts <dir>` | baca artefak uji (bawaan `<repo>/artifacts`, atau `ARTIFACTS_DIR`) lalu tulis `docs/laporan/metrics.json` |
| `npm run build:laporan` | `bab*.md` + `lampiran.md` + identitas -> `docs/laporan/final/Tugas_Kelompok3_<Nama>.docx` dan `.pdf` |
| `npm run build:slides` | `docs/slides/outline.json` -> `docs/slides/final/Tugas_Kelompok3_<Nama>.pptx` |
| `npm run build:paket` | `outline.json` + `QA.md` -> `docs/slides/timing.md` dan `docs/slides/paket-anggota/<Nama>.md` (USULAN pembagian presentasi, angka terisi dari metrics.json) |
| `npm run check:report` | halaman (≤ 19 bila bukan render Word), struktur dan urutan judul, bagian terlarang, cover 4 unsur, URL repo, ukuran PDF; `--final` menolak placeholder |
| `npm run check:format` | DOCX (A4, margin 4/3/3/3 cm, TNR 12, spasi 1,5, heading, cantSplit, TOC) dan font PDF |
| `npm run check:claims` | angka hanya `{{m.*}}`/`{{c.*}}`/`[@id]`; `klaim.yaml` (label wajib, bukti uji lulus); drift `constants.json`; label mitigasi risiko |
| `npm run check:refs` | URL referensi daring, kutipan pendukung, tumpang-tindih ≥ 10 kata; `--offline`, `--strict` |
| `npm test` | uji unit dan integrasi ringan alat dokumen (`node --test`) |

## Identitas dan versi placeholder

`identitas.local.json` (gitignored) dipakai bila ada; tanpa berkas itu build memakai `identitas.example.json` (NPM, tanggal, dan URL video masih placeholder). `IDENTITAS=contoh` memaksa identitas contoh walau berkas lokal ada dan menulis ke subfolder `identitas-contoh/`:

```sh
IDENTITAS=contoh npm run build:laporan   # docs/laporan/final/identitas-contoh/Tugas_Kelompok3_<Nama>.{pdf,docx}
IDENTITAS=contoh npm run build:slides    # docs/slides/final/identitas-contoh/Tugas_Kelompok3_<Nama>.pptx
IDENTITAS=contoh npm run check:report    # memeriksa versi placeholder
```

`npm run check:report -- --final` menjadikan placeholder cover dan `[[ISI` sebagai GALAT (gerbang sebelum pengumpulan).

## Artefak uji yang dikenali `metrics`

`go-test-*.json` (`go test -json`; nama memuat `integration` = uji integrasi, uji unit yang ikut jalan tidak dihitung ulang; uji yang sama di beberapa berkas integrasi, mis. suite penuh dan `go-test-integration-security-*.json`, dihitung sekali dan gagal menang), `cover-*.out` (`-coverprofile`), `vitest*.json` (`vitest run --reporter=json`), `playwright*.json` (reporter JSON), `e2e-*.log` (keluaran `scripts/e2e/vertical-slice.sh`; `email-flows.log` sengaja tidak dihitung). Berkas lain diabaikan. Contoh:

```sh
mkdir -p artifacts
(cd backend && go test -json -coverprofile=../artifacts/cover-backend.out ./... > ../artifacts/go-test-backend.json)
(cd absensi && go test -json -coverprofile=../artifacts/cover-absensi.out ./... > ../artifacts/go-test-absensi.json)
bash scripts/agent/heavy.sh bash -c 'cd backend && go test -tags integration -json -coverprofile=../artifacts/cover-integration-backend.out ./... > ../artifacts/go-test-integration-backend.json'
(cd web && npx vitest run --reporter=json --outputFile=../artifacts/vitest.json)
bash scripts/e2e/vertical-slice.sh | tee artifacts/e2e-vertical-slice.log
(cd docs/tools && npm run metrics)
```

Render final G4 membaca salinan `docs/laporan/build/artifacts-g4/` (isi `artifacts/` ditambah hasil uji integrasi yang dijalankan ulang pada kode *freeze*), karena `artifacts/` di luar wilayah agen dokumen: `npm run metrics -- --artifacts ../laporan/build/artifacts-g4`. Bila `artifacts/` sudah segar (`make test test-integration e2e`), cukup `make report-metrics`.

## Konvensi naskah

- `<!-- GAMBAR G3.1: docs/diagrams/png/G3.1.png -->` lalu paragraf `Gambar 3.1 ...` = gambar selebar 14 cm (aturan huruf diagram ≥ 8 pt), judul di bawah.
- `<!-- GAMBAR GRID: img/a.png | img/b.png -->` lalu paragraf `Gambar 4.2 ...` = kisi cuplikan tiga kolom; berkas yang belum ada dirender sebagai kotak "Cuplikan belum tersedia".
- Paragraf `Tabel X.Y ...` tepat sebelum tabel = judul tabel di atas tabel.
- `<!-- GEN:endpoint-table|test-table|claims-summary|risk-table|drawio-list -->` = isi yang dibangkitkan dari OpenAPI, metrics.json, klaim.yaml, risiko.yaml, dan `docs/diagrams/`.
- `{{m.*}}`, `{{c.*}}`, `{{i.*}}` (identitas), `[@id]` (sitasi IEEE), `[[ISI: ...]]` (data tim/user).
