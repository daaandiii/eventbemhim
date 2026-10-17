# Storyboard Video Demo EventBEMHIM

Sumber: PLAN.md §10.6 (storyboard demo ≤4:30) dan §10.7 (seed dan data demo). Durasi total 4:30 (270 detik), di bawah batas dosen 5 menit. Naskah narasi ada di `naskah.md`; pembicara usulan untuk slide demo adalah Muhamad Bustomi (USULAN pembagian presentasi, bukan klaim kepengarangan).

## Persiapan

| Butir | Nilai |
|---|---|
| Alamat lokal | `http://127.0.0.1:3017` (satu port *gateway*) |
| Data | `make demo-reset DEMO_MODE=true CONFIRM=1` (destruktif: DB demo dibuat ulang lalu seed + gerbang Event A + self-check): org BEM UNIPI dan HIMA TI, Event A berbayar sedang berlangsung (`DEMO_EVENT_HOURS`, bawaan 8 jam), Event D sudah lewat dengan sertifikat terbit, satu pesan contoh di DLQ `absensi-sync` |
| Akun | `make demo-accounts`: peserta `peserta@example.com`, panitia `panitia.bem@example.com`, admin = alamat pertama `ADMIN_EMAILS`; sandi = `DEMO_PASSWORD` di `.env` (tidak ditampilkan di layar) |
| Peramban | Chrome 1280 x 720, zoom 100%, bahasa Indonesia, mode tamu (tanpa ekstensi, tanpa riwayat) |
| Pemindai | UI absensi di `/absensi/` pada jendela kedua; pada rekaman manual pakai input manual kode pendek tiket atau pindai QR dari layar ponsel; kamera palsu dari berkas Y4M hanya untuk rekaman otomatis |
| Rekaman | skrip `docs/demo/video/record-demo.mjs` + `assemble.mjs` (lihat `docs/demo/video/README.md`) menghasilkan video final otomatis; alternatif rekam layar manual (QuickTime atau OBS) 1280 x 720, 25 fps, caption ditambahkan saat penyuntingan; encode libx264 crf 20 yuv420p +faststart; cek `ffprobe` ≤ 270 detik; MP4 disimpan terpisah dari PPTX |

Larangan di layar: sandi, token, kunci API, isi `.env`, alamat surel asli, dan nomor rekening. Kode tiket dan `request_id` boleh tampil karena data sintetis.

## Adegan

| No | Waktu | Layar | Aksi | Caption di layar |
|---|---|---|---|---|
| 1 | 0:00-0:20 | Beranda + panel Integrasi (kesehatan sistem) | Tunjukkan tiga sistem: layanan *event* (api + *worker*), Tripay *sandbox*, sistem mitra absensi dengan basis data sendiri | Tiga sistem terintegrasi lewat REST, RabbitMQ, dan *webhook* |
| 2 | 0:20-0:55 | Detail Event A, formulir daftar | Peserta masuk, centang persetujuan pemrosesan data (kotak terpisah, tidak tercentang), daftar, pilih kanal pembayaran, tampilkan instruksi *sandbox* | Persetujuan tercatat sesuai UU PDP |
| 3 | 0:55-1:30 | Terminal tripaysim / simulator Tripay | Lokal: jalankan tripaysim untuk mengirim *callback* PAID bertanda tangan. Di domain publik: pakai simulator pembayaran Tripay | Lokal: callback disimulasikan (CLI bertanda tangan HMAC) |
| 4 | 1:30-1:50 | Halaman tiket peserta | Status berubah menjadi lunas lewat SSE; tiket QR dan kode pendek terbit otomatis | Lunas, outbox, RabbitMQ, tiket terbit |
| 5 | 1:50-2:35 | UI pemindai absensi | Pindai QR: VALID. Pindai ulang tiket yang sama: SUDAH DIPAKAI. Panel panitia: penghitung hadir naik | Pindai ulang ditolak; kehadiran dikirim ke inti lewat *webhook* |
| 6 | 2:35-3:15 | Panel panitia, lalu `/verify` | Tutup event, tunggu sertifikat terbit, buka PDF, salin kode, verifikasi di halaman publik `/verify` | Sertifikat otomatis untuk peserta hadir |
| 7 | 3:15-3:40 | View 360 peserta | Tunjukkan status daftar, bayar, tiket, hadir, sertifikat, dan aktivitas; sorot `request_id` pada satu aktivitas | 360-degree view peserta untuk panitia |
| 8 | 3:40-4:15 | Ledger, audit, panel Integrasi | Tunjukkan *ledger* (sponsor, pengeluaran, pembalikan), jalankan verifikasi rantai audit (valid), intip pesan DLQ lalu kirim ulang | Audit trail tamper-evident dan DLQ yang bisa dikirim ulang |
| 9 | 4:15-4:30 | Slide penutup | Tampilkan URL repositori dan URL video | https://github.com/daaandiii/eventbemhim |

## Cadangan bila live demo gagal

- Putar MP4 hasil rekaman (adegan sama).
- Bila Tripay *sandbox* tidak dapat dihubungi, jelaskan bahwa transaksi dibuat lewat adaptor yang sama dan tampilkan riwayat transaksi *sandbox* sebelumnya; *callback* lokal tetap lewat tripaysim.
- Bila sistem mitra absensi mati, tunjukkan pesan tertahan di antrean lalu dikirim ulang setelah layanan hidup (bukti *outbox* dan *retry*).

## Pemeriksaan sebelum rekam

1. `docker compose ps`: semua layanan sehat.
2. Bila `make e2e` perlu dijalankan, jalankan lebih dulu: uji membuat event `e2e-*` sendiri (tidak menyentuh Event A) yang ikut tampil di daftar event dan panel.
3. `make demo-reset DEMO_MODE=true CONFIRM=1` agar jadwal Event A segar dan data uji bersih, lalu `make demo-check` (self-check angka demo dan pesan DLQ).
4. Jam sistem sesuai WIB; tampilan waktu di UI memakai WIB.
5. Notifikasi sistem operasi dimatikan.
