# Naskah Narasi Demo (4:30)

Dibacakan bersama `STORYBOARD.md`. Sasaran tempo sekitar 120 kata per menit; total narasi sekitar 500 kata agar tersisa jeda untuk transisi layar. Pembicara usulan: Muhamad Bustomi (USULAN pembagian presentasi). Angka uji tidak diucapkan di demo; angka ada di slide Bukti Implementasi dan bersumber dari `metrics.json`.

## Adegan 1 (0:00-0:20) Tiga sistem

"Demo ini memperlihatkan tiga sistem yang saling terhubung: layanan event utama, payment gateway Tripay mode sandbox, dan sistem absensi QR yang berjalan sebagai sistem mitra dengan basis data sendiri. Panel Integrasi menampilkan kesehatan ketiganya."

## Adegan 2 (0:20-0:55) Daftar dan persetujuan

"Peserta masuk lalu membuka seminar yang sedang berlangsung. Sebelum mendaftar, peserta mencentang persetujuan pemrosesan data. Kotak ini terpisah dan tidak tercentang otomatis, sesuai prinsip persetujuan pada UU Pelindungan Data Pribadi. Setelah mendaftar, peserta memilih kanal pembayaran dan menerima instruksi pembayaran dari Tripay sandbox."

## Adegan 3 (0:55-1:30) Pembayaran

"Transaksi dibuat di Tripay sandbox. Pada demo lokal, callback pembayaran disimulasikan oleh alat tripaysim yang menandatangani pesan dengan HMAC, sama seperti Tripay. Layanan inti memverifikasi tanda tangan itu sebelum mengubah status. Callback yang dikirim ulang tidak menggandakan efek."

## Adegan 4 (1:30-1:50) Tiket terbit

"Begitu status lunas tercatat, event penerbitan tiket ditulis dalam transaksi yang sama melalui outbox, lalu dikirim lewat RabbitMQ. Worker menerbitkan tiket berkode QR dan kode pendek. Halaman peserta berubah tanpa dimuat ulang karena memakai server-sent events."

## Adegan 5 (1:50-2:35) Pemindaian

"Di gerbang, petugas memakai pemindai milik sistem absensi. Pindaian pertama dinyatakan valid. Saat tiket yang sama dipindai lagi, sistem menolak dengan pesan sudah dipakai, sehingga tiket tidak bisa dititipkan. Hasil pindaian dikirim ke layanan inti melalui webhook bertanda tangan, dan penghitung kehadiran di panel panitia bertambah."

## Adegan 6 (2:35-3:15) Sertifikat

"Setelah acara selesai, panitia menutup event. Sistem menerbitkan sertifikat PDF untuk setiap peserta yang hadir, tanpa membuat satu per satu. Setiap sertifikat memiliki kode yang dapat diverifikasi siapa pun di halaman verifikasi publik."

## Adegan 7 (3:15-3:40) View 360

"Panitia dapat melihat 360-degree view seorang peserta: status pendaftaran, pembayaran, tiket, kehadiran, sertifikat, dan riwayat aktivitas dalam satu halaman. Setiap aktivitas membawa request_id sehingga satu permintaan dapat dilacak sampai ke sistem mitra."

## Adegan 8 (3:40-4:15) Audit, ledger, dan DLQ

"Pendanaan tercatat di ledger: sponsor, pengeluaran, dan pembalikan. Semua aksi lintas sistem masuk ke audit trail berantai HMAC, dan verifikasi rantai menunjukkan tidak ada entri yang diubah. Pesan yang gagal berkali-kali masuk ke dead letter queue; admin dapat mengintip isinya lalu mengirim ulang dari panel Integrasi."

## Adegan 9 (4:15-4:30) Penutup

"Kode lengkap tersedia di repositori GitHub daaandiii/eventbemhim. Sistem ini masih prototipe dan belum diujicobakan pada kegiatan nyata. Terima kasih."
