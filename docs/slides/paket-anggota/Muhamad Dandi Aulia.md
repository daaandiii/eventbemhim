# Paket Presentasi: Muhamad Dandi Aulia (USULAN)

Dibangkitkan `docs/tools/build-paket.mjs` dari `docs/slides/outline.json` dan `docs/slides/QA.md`; jangan disunting manual. Pembagian pembicara berstatus USULAN pembagian presentasi, bukan klaim siapa menulis kode atau teks.

Slide 1, 2, 15; durasi 90 detik (1:30).

## Slide 1: EventBEMHIM: integrasi pendaftaran, pembayaran, absensi, dan sertifikat

Durasi 20 detik; bab Cover.

- Kelompok 3
- Arsitektur dan Integrasi Sistem, kelas TI5

Naskah: Salam pembuka, perkenalan kelompok dan anggota, lalu sebutkan studi kasus event BEM/HIMA.

## Slide 2: Latar belakang dan tujuan

Durasi 45 detik; bab 1.1, 1.2.

- Google Form, transfer manual, dan WhatsApp membentuk silo data
- T1–T5: analisis, arsitektur, prototipe, audit dan UU PDP, roadmap
- Penyesuaian disetujui dosen: Tripay, tujuh anggota, NPM

Naskah: Jelaskan masalah silo data [1] [2], lalu tujuan T1 sampai T5. Sebut penyesuaian yang disetujui dosen: Tripay pengganti Midtrans atau Xendit, tujuh anggota, dan istilah NPM. Tegaskan BEM UNIPI dan HIMA Teknologi Informasi hanya contoh penyelenggara dan sistem belum diujicobakan pada kegiatan nyata, walau sudah berjalan dalam mode produksi.

## Slide 15: Kesimpulan dan rekomendasi

Durasi 25 detik; bab Bab V, Lampiran.

- K1–K5 menjawab T1–T5
- Rekomendasi: IP whitelist Tripay, MFA, Parallel Run
- Repo: https://github.com/daaandiii/eventbemhim
- Video: [[ISI]]

Naskah: Ringkas K1 sampai K5, sebutkan langkah yang masih perlu (whitelist IP Tripay produksi, Google Console, autentikasi multifaktor, DPIA formal, Parallel Run), tutup dengan URL repositori dan video, lalu buka sesi tanya jawab.

## Tanya jawab

Pendukung untuk: Q2 (pemilik Rayhan Nur Fauzan).

## Cek sebelum tampil

- Baca label wajib: Tripay "transaksi sandbox nyata + callback ditandatangani tripaysim"; Google "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi".
- Angka hanya dari slide (sumber `metrics.json`); jangan menyebut angka lain.
- Jangan menampilkan sandi, token, isi `.env`, atau alamat surel asli di layar.
