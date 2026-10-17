# Kerangka Laporan Kelompok 3

Sumber aturan: docs/PLAN.md §10.4-§10.8. Batas 20 halaman; PDF yang dirender Chrome (bukan Word) wajib ≤ 19 halaman (`check-report`). Judul bab dan subbab persis format dosen; Daftar Isi level 1-2; tanpa Kata Pengantar, Abstrak, maupun Daftar Gambar/Tabel/Singkatan. Setiap BAB, Daftar Pustaka, dan Lampiran mulai di halaman baru.

## 1. Sumber naskah dan keluaran

| Berkas | Isi |
|---|---|
| `bab1.md` sampai `bab5.md`, `lampiran.md` | naskah final (Markdown); `draft/` hanya arsip draf M10a/D1 |
| `identitas.local.json` (gitignored) atau `identitas.example.json` | data cover; tanpa berkas lokal, build memakai contoh (NPM dan tanggal masih placeholder) |
| `constants.json` | nilai `{{c.*}}` beserta sumber dan pola cek ke berkas konfigurasi |
| `metrics.json` | nilai `{{m.*}}`, dibangkitkan `npm run metrics` dari artefak uji |
| `klaim.yaml` | klaim, status, label wajib, dan bukti uji |
| `risiko.yaml` | risiko 4.3; tingkat risiko dihitung dari matriks NIST SP 800-30 Rev. 1 |
| `referensi.json` | kandidat pustaka; yang disitasi `[@id]` menjadi Daftar Pustaka IEEE (urut kemunculan) |
| `img/` | logo dan cuplikan `e2e-01-beranda.png` sampai `e2e-06-scanner-valid.png` dari web/e2e `report-shots` (diambil ulang 17 Okt 2026 malam pada kode siap produksi + RBAC) |
| `final/` (gitignored) | `Tugas_Kelompok3.pdf` dan `.docx` (kelompok tanpa nama); `final/identitas-contoh/` = versi placeholder identitas (`IDENTITAS=contoh`); `final/arsip-pra-produksi/` = render lama bernama `Gate3Integrators` |
| `build/artifacts-final/` (gitignored) | salinan artefak uji yang dibaca `metrics.json` saat ini: `make test`, `make test-integration` (heavy.sh) + ulangan satu uji yang berubah saat run, `vertical-slice.sh`, Playwright project `chrome` (lihat `docs/decisions/docs-render-produksi.md`) |
| `build/artifacts-b/` (gitignored) | riwayat render arah B: uji Go, cakupan, dan *end-to-end* API dari `artifacts-g4/`, Vitest dan Playwright dari kode arah B (lihat `docs/decisions/b-dokumen.md`) |
| `build/artifacts-g4/` (gitignored) | salinan artefak uji render final G4 (lihat `docs/decisions/docs-final-g4.md`), dipertahankan sebagai riwayat |

Perintah (dari `docs/tools`): `npm run metrics`, `npm run build:laporan`, `npm run build:slides`, `npm run check:report`, `npm run check:format`, `npm run check:claims`, `npm run check:refs`, `npm test`. Versi placeholder: `IDENTITAS=contoh npm run build:laporan` (dan `build:slides`, `check:report`, `check:format`).

## 2. Anggaran dan status (render ulang kondisi akhir siap produksi, 17 Okt 2026 malam, 19 halaman, PDF 2,79 MB)

| Bagian | Anggaran | Hasil | Isi |
|---|---|---|---|
| Cover | 1 | 1 | kelompok, anggota + NPM, studi kasus, tanggal, logo, MK, dosen, prodi |
| Daftar Isi | 1 | 1 | level 1-2, nomor halaman dari lintasan render pertama |
| BAB I | 1 | 1 | 1.1 (penyesuaian yang disetujui dosen; mode produksi; kalimat wajib contoh penyelenggara dan belum diujicobakan; peta ADM), 1.2 T1-T5 |
| BAB II | 3 | 3 | Gambar 2.1 (G2.1); Tabel 2.1-2.6 (4 domain, stakeholder P1, RACI, pain point, FR, NFR) |
| BAB III | 6 | 6 | Gambar 3.1-3.3 (G3.1-G3.3); Tabel 3.1-3.7 |
| BAB IV | 4 | 4 | Gambar 4.1 (G4.1), Gambar 4.2 (kisi cuplikan); Tabel 4.1 roadmap + status produksi, 4.2 endpoint `x-report`, 4.3 uji, 4.4 risiko R1-R9; ringkasan status klaim |
| BAB V | 1 | 1 | 5.1 K1-K5 menjawab T1-T5; 5.2 rekomendasi |
| Daftar Pustaka | 1 | 1 | 12 entri IEEE (P1-P5, UU PDP, TOGAF 10th Edition, NIST CSF 2.0, SP 800-30, OWASP API 2023, Tripay, Standard Webhooks) |
| Lampiran | 1 | 1 | Gambar L.1 ERD; URL repo dan video; daftar berkas `.drawio` |

## 3. Penempatan diagram

| Kode | Gambar | Lokasi | Catatan |
|---|---|---|---|
| G2.1 | 2.1 | 2.1 | BPMN *as-is* |
| G3.1 | 3.1 | 3.1 | *blueprint* empat domain dan level L1-L4 |
| G3.2 | 3.2 | 3.2 | *context map* dan ACL |
| G3.3 | 3.3 | 3.4 | *sequence* alur utama (proses *to-be* L4) |
| G3.4 | - | Lampiran (daftar berkas) dan slide 9 | tidak disisipkan agar Bab III ≤ 6 halaman |
| G4.1 | 4.1 | 4.1 | *roadmap* lima fase |
| L.1 | L.1 | Lampiran | ERD ringkas |

Gambar ditempatkan agar jatuh di awal halaman (meniru *float*); setelah naskah berubah, jalankan `build:laporan` dan periksa `check-report` (anggaran per bab).

## 4. Placeholder yang masih menunggu tim/user

Hanya URL video di Lampiran dan slide 15 (`video_url` di `identitas.local.json`, diisi orkestrator). Wawancara panitia tidak dipakai (keputusan konsultasi dosen); NPM, tanggal ("Oktober 2026"), dan kelompok tanpa nama sudah terisi di `identitas.local.json`. Setelah URL video diisi: `npm run build:laporan && npm run build:slides && npm run check:report -- --final`.
