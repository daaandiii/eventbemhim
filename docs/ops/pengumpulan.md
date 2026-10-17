# Panduan pengumpulan tugas (Minggu ke-9)

Ketentuan dosen yang relevan ([KETENTUAN_DOSEN.md](../KETENTUAN_DOSEN.md)):

- laporan maksimal 20 halaman, dikumpulkan **PDF + PPTX** dengan nama `Tugas_Kelompok[N]_[NamaKelompok].pdf`;
- slide maksimal 15; demo saat presentasi berupa live run atau video maksimal 5 menit;
- kode dikumpulkan lewat repositori Git, tautannya dicantumkan di laporan;
- pengumpulan laporan **online via email** pada **Minggu ke-9**; keterlambatan mengurangi nilai;
- presentasi Kelompok 3 pada Minggu ke-11 sampai 12: 15 menit presentasi + 5 menit tanya jawab, demo termasuk di dalamnya, semua anggota hadir dan tampil dengan pembagian topik merata.

Kelompok 3 tidak memakai nama kelompok (keputusan user 17-10, dosen membolehkan penyesuaian): cover bertuliskan "Kelompok 3" dan nama berkas menjadi **`Tugas_Kelompok3.pdf`** dan **`Tugas_Kelompok3.pptx`**.

## 1. Status per 17-10-2026 malam

| Bagian | Status | Yang masih perlu dilakukan |
|---|---|---|
| Aplikasi | live di https://bemhim.dandi.biz.id (mode produksi Tripay, RBAC, semua fitur fase 1-2) | tidak ada |
| Tes | 938 dari 939 lulus, 1 dilewati (metrics.json, commit `e96ad77`) | ulangi `make ci` pada commit yang di-tag |
| Laporan dan slide | `Tugas_Kelompok3.pdf` 19 halaman, `.pptx` 15 slide, identitas lengkap | isi `video_url`, bangun ulang, `check:report -- --final` |
| Video demo | sedang dirakit (motion graphic + rekaman nyata) | unggah ke YouTube (unlisted), salin tautannya |
| Konsultasi dosen | selesai: semua penyesuaian disetujui (DECISIONS.md) | tidak ada |
| Tag `v1.0-pengumpulan`, Release, akses repo | belum | bagian 5 |
| Email ke dosen | belum | bagian 6, setelah UTS (Minggu ke-9) |

Urutan sisa:

1. Unggah video demo ke YouTube (unlisted) dan salin tautannya (bagian 3).
2. Masukkan tautan ke `video_url` di `identitas.local.json`, bangun ulang dan periksa (bagian 4).
3. Buat tag dan Release, beri akses repositori ke dosen (bagian 5).
4. Kirim email ke dosen (bagian 6), lalu siapkan presentasi (bagian 7).

## 2. Identitas laporan

```bash
cp docs/laporan/identitas.example.json docs/laporan/identitas.local.json
```

Isi di `identitas.local.json` (berkas ini ada di `.gitignore` dan **tidak pernah di-commit**):

| Kunci | Isi |
|---|---|
| `kelompok.nama` | `""` (kosong): cover "Kelompok 3", berkas `Tugas_Kelompok3` |
| `anggota[].nama`, `anggota[].npm` | nama dan NPM ketujuh anggota; ganti semua `[NPM]` |
| `tanggal` | `Oktober 2026` (tanggal pasti belum ada; ganti bila sudah diketahui lalu bangun ulang) |
| `video_url` | tautan video demo dari bagian 3 |

Kunci lain (institusi, mata kuliah, dosen, `repo_url`, logo) sudah terisi dan cukup diperiksa. Tanpa berkas lokal, alat dokumen memakai identitas contoh dan pemeriksaan `--final` menolaknya.

## 3. Demo lokal dan video demo

Demo dan rekaman **tidak memakai server produksi** `bemhim.dandi.biz.id`, karena produksi berisi data peserta nyata, akun demo dimatikan di sana (`DEMO_MODE=false`), dan seed serta demo-reset ditolak. Pakai salah satu:

- **Mac sendiri (disarankan untuk rekaman):** `.env` lokal berisi `DEMO_MODE=true` (tanpa ini akun demo tidak bisa masuk dan seed ditolak), `PUBLIC_BASE_URL=http://localhost:3017`, dan `TRIPAY_CALLBACK_VERIFY=off` (dipakai `tripaysim`).
- **Stack demo di server** pada subdomain terpisah ([../../deploy/demo/README.md](../../deploy/demo/README.md)), bila sudah dipasang ([manual-steps.md](manual-steps.md) langkah 8).

Persiapan di Mac:

```bash
make up                                          # stack di http://127.0.0.1:3017
make demo-reset DEMO_MODE=true CONFIRM="$(hostname)" DRY_RUN=1   # periksa langkah tanpa menjalankan
make demo-reset DEMO_MODE=true CONFIRM="$(hostname)"             # data demo segar, Event A berlangsung 8 jam
make demo-accounts                               # email akun demo; sandi = DEMO_PASSWORD di .env
```

`demo-reset` menghapus dan membuat ulang data demo, lalu menyimpan cadangan otomatis di `artifacts/backups/`. `CONFIRM` wajib berisi nama host Mac ini (keluaran `hostname`); `CONFIRM=1` yang tertulis di dokumen lama sudah ditolak. Jalankan paling lama 8 jam sebelum rekaman atau presentasi agar Event A masih berlangsung.

Rekaman mengikuti [../demo/STORYBOARD.md](../demo/STORYBOARD.md) dan naskah [../demo/naskah.md](../demo/naskah.md) (durasi 4:30). Callback pembayaran lokal: `docker compose --profile tools run --rm -T tripaysim -reference <REFERENSI_TRIPAY> -fetch -scenario paid`. Jangan menampilkan sandi, token, isi `.env`, atau alamat email asli di layar.

Kompres ke 720p agar sekitar 15 sampai 25 MB:

```bash
mkdir -p artifacts
ffmpeg -i rekaman-demo.mov -vf "scale=-2:720,fps=30" -c:v libx264 -preset slow -crf 28 \
  -c:a aac -b:a 96k -movflags +faststart artifacts/demo-eventbemhim-720p.mp4
ffprobe -v error -show_entries format=duration -of csv=p=0 artifacts/demo-eventbemhim-720p.mp4   # maksimal 300 detik
ls -lh artifacts/demo-eventbemhim-720p.mp4
```

Bila masih di atas 25 MB, naikkan `-crf` ke 30 atau 32. Berkas `*.mp4` dan folder `artifacts/` di-`.gitignore`.

Video final ada di `artifacts/video/Demo_Kelompok3_EventBEMHIM.mp4` (1080p, maksimal 5 menit, dirakit dari motion graphic `docs/demo/video/` dan rekaman demo nyata). Unggah ke **YouTube dengan visibilitas "Tidak publik" (unlisted)**, lalu salin tautannya ke `video_url`. Alternatif:

- **Google Drive** dengan akses "Siapa saja yang memiliki link" (bisa dibuka tanpa akses repositori), atau
- **aset GitHub Release** (bagian 5). Alamatnya bisa ditentukan sebelum Release dibuat: `https://github.com/daaandiii/eventbemhim/releases/download/v1.0-pengumpulan/demo-eventbemhim-720p.mp4`. Karena repositori privat, tautan ini hanya terbuka setelah dosen punya akses repositori.

## 4. Bangun dan periksa dokumen

Jalankan di Mac dengan stack demo menyala:

```bash
npm --prefix docs/tools ci                        # sekali, bila docs/tools/node_modules belum ada
make laporan slides                               # docs/laporan/final/*.pdf + .docx, docs/slides/final/*.pptx
npm --prefix docs/tools run check:all             # struktur, format A4/TNR 12/spasi 1,5, klaim angka
npm --prefix docs/tools run check:report -- --final   # gerbang pengumpulan: menolak placeholder ([NPM], [[ISI ...]])
```

Periksa PDF secara manual: isi maksimal 20 halaman, cover memuat nama kelompok, anggota + NPM, studi kasus, dan tanggal, tautan repositori dan video benar, tidak ada placeholder tersisa. Berkas final yang memuat NPM berada di `docs/laporan/final/` dan `docs/slides/final/` (di-`.gitignore`).

Lalu periksa repositori pada commit yang akan di-tag:

```bash
make ci                 # gofmt + vet + tes unit + build web
make e2e                # irisan vertikal terhadap stack lokal (butuh kredensial Tripay sandbox di .env lokal)
make dod                # tabel Definition of Done D1 sampai D7
gitleaks git --redact . && echo "gitleaks bersih"   # gitleaks < 8.19: gitleaks detect --redact --source .
git status --short      # harus kosong: semua perubahan sudah di-commit
```

`make e2e` dan `make dod` membuat event uji `e2e-*`. Bila setelahnya akan merekam atau presentasi, jalankan lagi `make demo-reset` (bagian 3). Batas yang dicek `make dod` (D6): PDF maksimal 5 MB, PPTX maksimal 15 MB, 1 sampai 15 slide, tanpa slide tersembunyi.

## 5. Tag, Release, dan akses repositori

```bash
git switch main && git pull --ff-only
git tag -a v1.0-pengumpulan -m "Versi pengumpulan tugas AIS Kelompok 3"
git push origin v1.0-pengumpulan
```

Hook repo aktif bila `git config core.hooksPath` bernilai `scripts/agent/git-hooks` (sudah disetel di Mac pemilik repo; clone baru menjalankan `git config core.hooksPath scripts/agent/git-hooks` sekali). Hook `pre-push` memeriksa: `.env` tidak ter-track, gitleaks atas seluruh riwayat, nilai rahasia `.env` tidak ada di riwayat, pola PII, dan tidak ada trailer atribusi di pesan commit. Bila hook menolak, perbaiki dulu; jangan memakai `--no-verify`. Tag tidak dipindah setelah dikumpulkan; perbaikan sesudahnya memakai tag baru (`v1.0.1-pengumpulan`). Tag ini tidak di-deploy ke produksi. Bila ingin bukti CI untuk dosen, tag bisa dibuat lewat workflow `release` ([ci.md](ci.md#1-membuat-rilis)), yang menerima nama `v1.0-pengumpulan`.

Release dan aset (aset tidak masuk riwayat git; batas per berkas 2 GiB):

```bash
gh release create v1.0-pengumpulan \
  docs/laporan/final/Tugas_Kelompok3.pdf \
  docs/slides/final/Tugas_Kelompok3.pptx \
  artifacts/video/Demo_Kelompok3_EventBEMHIM.mp4 \
  --title "v1.0 Pengumpulan Tugas AIS Kelompok 3" \
  --notes "Laporan (PDF), slide (PPTX), dan video demo. Cara menjalankan: README.md."
gh release view v1.0-pengumpulan --web
```

Lewat web: repositori, Releases, Draft a new release, pilih tag `v1.0-pengumpulan`, seret berkas, Publish release.

**Privasi:** PDF dan PPTX final memuat nama dan NPM anggota. Lampirkan ke Release hanya selama repositori **privat**. Bila repositori dibuat publik, unggah versi tanpa NPM ke Release dan kirim versi lengkap lewat email saja.

Akses repositori untuk dosen:

- Repositori personal: kolaborator selalu mendapat akses **tulis** (Settings, Collaborators, Add people). Akses baca-saja hanya tersedia lewat organisasi GitHub.
- Bila ingin publik, publikasikan dari snapshot bersih (riwayat tanpa rahasia) setelah gitleaks atas seluruh riwayat bersih dan kredensial yang pernah muncul di transkrip sudah dirotasi ([manual-steps.md](manual-steps.md) langkah 2).
- Tautan repositori dan tag tercantum di lampiran laporan (`repo_url` di identitas).

## 6. Email ke dosen

Lampiran Gmail dibatasi **25 MB per email** (total semua lampiran); berkas lebih besar otomatis menjadi tautan Google Drive. Dengan batas D6, PDF + PPTX selalu muat dalam satu email; video dikirim sebagai tautan. Kirim paling lambat sehari sebelum tenggat Minggu ke-9 agar masih ada waktu memperbaiki.

```text
Kepada  : [email dosen]
Subjek  : Pengumpulan Tugas AIS Kelompok 3 - Event BEM/HIM
Lampiran: Tugas_Kelompok3.pdf, Tugas_Kelompok3.pptx

Yth. Bapak Nana Supiana,

Bersama email ini kami Kelompok 3 mengumpulkan tugas mata kuliah Arsitektur dan Integrasi
Sistem dengan studi kasus "Event BEM/HIM: Pendaftaran, Tiket, dan Absensi QR".

- Laporan (PDF) dan slide (PPTX): terlampir.
- Repositori kode: https://github.com/daaandiii/eventbemhim (tag v1.0-pengumpulan).
- Aplikasi berjalan: https://bemhim.dandi.biz.id
- Video demo (maksimal 5 menit): [tautan YouTube].
- Akses repositori: [Bapak sudah kami undang sebagai kolaborator / tautan publik].

Anggota kelompok (salin nama dan NPM dari docs/laporan/identitas.local.json; NPM tidak ditulis di repo):
1. [nama] - [NPM]
2. [nama] - [NPM]
3. [nama] - [NPM]
4. [nama] - [NPM]
5. [nama] - [NPM]
6. [nama] - [NPM]
7. [nama] - [NPM]

Terima kasih.
Hormat kami,
Kelompok 3
```

Simpan email terkirim sebagai bukti waktu pengumpulan.

## 7. Presentasi (Minggu ke-11 sampai 12)

- Pembagian pembicara dan waktu per slide (USULAN): [../slides/timing.md](../slides/timing.md) dan paket per anggota di [../slides/paket-anggota/](../slides/paket-anggota/). Persiapan tanya jawab: [../slides/QA.md](../slides/QA.md).
- Total 15 menit presentasi + 5 menit tanya jawab; video demo (maksimal 5 menit) diputar di slide demo sebagai berkas MP4 terpisah dari PPTX.
- Demo langsung memakai stack lokal di Mac atau stack demo (bagian 3), tidak memakai produksi. Cadangannya video MP4 yang sama dengan yang dikumpulkan.
- Sebelum tampil: laptop terisi penuh, `docker compose ps` semua sehat, `make demo-reset` paling lama 8 jam sebelumnya, peramban mode tamu 1280 x 720, notifikasi dimatikan.
- Semua anggota hadir dan tampil; gladi minimal sekali dengan pengatur waktu.

## 8. Daftar periksa akhir

- [x] Konsultasi dosen selesai: semua penyesuaian disetujui.
- [x] `identitas.local.json`: tujuh nama + NPM, Kelompok 3 tanpa nama, Oktober 2026.
- [ ] Tautan video YouTube diisi ke `video_url`, laporan dan slide dibangun ulang.
- [ ] `make ci`, `make e2e`, dan `make dod` lulus pada commit yang di-tag.
- [ ] `check:all` dan `check:report -- --final` lulus; PDF maksimal 20 halaman isi, A4 (margin 4-3-3-3 cm), Times New Roman 12, spasi 1,5, nama berkas benar.
- [ ] PDF maksimal 5 MB, PPTX maksimal 15 MB dan 15 slide; video maksimal 5 menit dan tautannya bisa dibuka dosen.
- [ ] Tag `v1.0-pengumpulan` terdorong; Release berisi aset sesuai tingkat privasi repositori; dosen punya akses repositori.
- [ ] Opsional bukti CI: workflow `integration` hijau pada tag (`gh workflow run integration.yml --ref v1.0-pengumpulan`), atau tag dibuat lewat workflow `release`.
- [ ] Email terkirim sebelum tenggat Minggu ke-9, lampiran 25 MB atau kurang.
- [ ] Gladi presentasi selesai; demo memakai stack lokal atau stack demo.
