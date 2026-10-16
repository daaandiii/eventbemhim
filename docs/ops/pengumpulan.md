# Panduan pengumpulan tugas (Minggu ke-9)

Ketentuan dosen yang relevan ([KETENTUAN_DOSEN.md](../KETENTUAN_DOSEN.md)):
- laporan maksimal 20 halaman, dikumpulkan **PDF + PPTX** dengan nama `Tugas_Kelompok[N]_[NamaKelompok].pdf`;
- kode dikumpulkan lewat repositori Git, tautannya dicantumkan di laporan;
- pengumpulan laporan **online via email** pada Minggu ke-9; presentasi Kelompok 3 pada Minggu ke-11 sampai 12 (20 menit termasuk demo, video demo maksimal 5 menit).

Untuk Kelompok 3 nama berkasnya: `Tugas_Kelompok3_[NamaKelompok].pdf` dan `Tugas_Kelompok3_[NamaKelompok].pptx`.

## 1. Pemeriksaan sebelum membuat tag

Jalankan dari direktori repo, stack menyala:

```bash
make ci                 # vet + tes unit + build web
make e2e                # irisan vertikal terhadap stack (butuh make seed)
make dod                # tabel Definition of Done
gitleaks detect --redact --source . && echo "gitleaks bersih"
git status --short      # harus kosong: semua perubahan sudah di-commit
```

Lalu bangun dokumen final dengan identitas asli:

1. Isi `docs/laporan/identitas.local.json` (nama kelompok, nama + NPM anggota, tanggal). Berkas ini ada di `.gitignore` dan **tidak pernah di-commit**.
2. `make laporan slides` (bila perlu `npm --prefix docs/tools ci` lebih dulu), lalu `npm --prefix docs/tools run check:all` untuk pemeriksaan format, isi, dan klaim.
3. Periksa PDF: jumlah halaman isi maksimal 20, nama berkas sesuai, tautan repositori benar, tidak ada placeholder `[NPM ...]` tersisa.

Berkas final yang memuat NPM berada di `docs/laporan/final/` dan `docs/slides/final/`, yang juga di-`.gitignore`.

## 2. Tag `v1.0-pengumpulan`

```bash
git switch main && git pull --ff-only
git tag -a v1.0-pengumpulan -m "Versi pengumpulan tugas AIS Kelompok 3"
git push origin v1.0-pengumpulan
```

Hook `pre-push` menjalankan gitleaks dan pemeriksaan pola PII atas isi diff. Bila hook menolak, perbaiki dulu; jangan memakai `--no-verify`. Tag tidak dipindah setelah dikumpulkan; perbaikan sesudahnya memakai tag baru (`v1.0.1-pengumpulan`).

## 3. GitHub Release dan aset

Aset Release tidak masuk riwayat git, cocok untuk PDF, PPTX, dan video (`*.mp4` memang di-`.gitignore`). Batas GitHub per berkas aset adalah 2 GiB.

**Perhatikan privasi:** PDF dan PPTX final memuat nama dan NPM anggota. Lampirkan ke Release hanya bila repositori **privat**. Bila repositori dibuat publik, unggah versi tanpa NPM ke Release dan kirim versi lengkap lewat email saja.

```bash
gh release create v1.0-pengumpulan \
  docs/laporan/final/Tugas_Kelompok3_[NamaKelompok].pdf \
  docs/slides/final/Tugas_Kelompok3_[NamaKelompok].pptx \
  artifacts/demo-eventbemhim-720p.mp4 \
  --title "v1.0 Pengumpulan Tugas AIS Kelompok 3" \
  --notes "Laporan (PDF), slide (PPTX), dan video demo. Cara menjalankan: README.md."
gh release view v1.0-pengumpulan --web
```

Lewat web: repositori → Releases → Draft a new release → pilih tag `v1.0-pengumpulan` → seret berkas → Publish release.

## 4. Ukuran berkas dan email

Lampiran Gmail dibatasi **25 MB per email** (total semua lampiran). Berkas yang lebih besar otomatis diubah Gmail menjadi tautan Google Drive; lebih rapi bila video dikirim sebagai tautan aset Release.

Batas internal yang dicek `make dod` (D6): PDF laporan maksimal 5 MB, PPTX maksimal 15 MB dan maksimal 15 slide tanpa slide tersembunyi. Dengan batas itu, PDF + PPTX selalu muat dalam satu email (di bawah 25 MB); video dikirim sebagai tautan.

Kompres video demo (maksimal 5 menit) menjadi 720p agar sekitar 15 sampai 25 MB:

```bash
mkdir -p artifacts
ffmpeg -i rekaman-demo.mov -vf "scale=-2:720,fps=30" -c:v libx264 -preset slow -crf 28 \
  -c:a aac -b:a 96k -movflags +faststart artifacts/demo-eventbemhim-720p.mp4
ls -lh artifacts/demo-eventbemhim-720p.mp4
```

Bila masih di atas 25 MB, naikkan `-crf` ke 30 atau 32. PDF yang besar karena gambar dapat dikecilkan dengan ekspor ulang dari Word memakai opsi ukuran minimum.

Templat email:

```text
Kepada  : [email dosen]
Subjek  : Pengumpulan Tugas AIS Kelompok 3 - [NamaKelompok]
Lampiran: Tugas_Kelompok3_[NamaKelompok].pdf, Tugas_Kelompok3_[NamaKelompok].pptx

Yth. Bapak Nana Supiana,

Bersama email ini kami Kelompok 3 mengumpulkan tugas mata kuliah Arsitektur dan Integrasi
Sistem dengan topik "Event BEM/HIMA: Pendaftaran, Tiket, dan Absensi QR".

- Laporan (PDF) dan slide (PPTX): terlampir.
- Repositori kode: https://github.com/daaandiii/eventbemhim (tag v1.0-pengumpulan).
- Video demo (maksimal 5 menit): [tautan aset Release atau Google Drive].
- Akses repositori: [sudah diundang sebagai kolaborator / tautan publik].

Anggota kelompok:
[nama 1 - NPM]
[nama 2 - NPM]
...

Terima kasih.
Hormat kami,
Kelompok 3
```

## 5. Akses repositori untuk dosen

- Repositori personal: kolaborator selalu mendapat akses **tulis**. Akses baca-saja hanya tersedia lewat organisasi GitHub.
- Bila ingin publik, publikasikan dari snapshot bersih (riwayat tanpa rahasia), setelah gitleaks atas seluruh riwayat bersih. Kredensial yang pernah muncul di transkrip pengembangan wajib dirotasi lebih dulu ([runbook.md](runbook.md#rotasi-kredensial)).
- Cantumkan tautan repositori dan tag di lampiran laporan.

## 6. Daftar periksa akhir

- [ ] `make ci`, `make e2e`, `make dod` lulus pada commit yang di-tag.
- [ ] Laporan: maksimal 20 halaman, format A4 (margin 4-3-3-3 cm), Times New Roman 12, spasi 1,5, nama berkas benar.
- [ ] PDF maksimal 5 MB, PPTX maksimal 15 MB dan 15 slide (D6), video demo maksimal 5 menit siap.
- [ ] Tag `v1.0-pengumpulan` terdorong; Release berisi aset yang sesuai tingkat privasi repositori.
- [ ] Email terkirim dengan lampiran 25 MB atau kurang; tautan video dapat dibuka tanpa login (atau dosen sudah diberi akses).
- [ ] Kredensial dirotasi sebelum URL demo dibagikan ke pihak lain.
