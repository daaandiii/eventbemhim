<!-- Draf M10a. Anggaran: 1 halaman, sekitar 300 kata. Angka hanya dari {{m.*}}, {{c.*}}, [@id]. -->

# BAB I PENDAHULUAN

## 1.1 Latar Belakang

Badan Eksekutif Mahasiswa (BEM) dan Himpunan Mahasiswa (HIMA) rutin menyelenggarakan seminar, pelatihan, dan lomba. Pada studi kasus Kelompok 3, pendaftaran memakai Google Form, pembayaran memakai transfer manual, dan absensi dicatat lewat grup WhatsApp. Ketiganya berjalan terpisah sehingga panitia sulit merekap peserta, tiket, dan dana sponsor, sedangkan sertifikat dibuat manual satu per satu.

Kondisi ini mencerminkan *silo* data: setiap unit menyimpan datanya sendiri dan data itu sulit dijangkau unit lain [@p1]. Perpindahan informasi antarbagian pun bergantung pada serah terima manual dan pengetikan ulang [@p3]. Panitia tidak memiliki satu sumber data tepercaya untuk mengetahui siapa yang sudah membayar, siapa yang hadir, dan ke mana dana sponsor digunakan.

Laporan ini merancang dan membangun prototipe integrasi EventBEMHIM. Layanan *event* utama menangani pendaftaran dan tiket, lalu terhubung dengan *payment gateway* Tripay mode *sandbox* dan sistem absensi QR yang berjalan sebagai sistem mitra terpisah melalui *event* dan *webhook*. Dokumen tugas menganjurkan Midtrans atau Xendit; alasan pemilihan Tripay diuraikan pada subbab 3.3. BEM UNIPI dan HIMA Teknologi Informasi dipakai sebagai contoh penyelenggara dalam studi kasus; sistem belum diujicobakan pada kegiatan nyata. Tahapan kerja mengikuti *Architecture Development Method* (ADM) pada TOGAF Standard, 10th Edition [@togaf10], sesuai materi kuliah [@p2].

## 1.2 Tujuan

Tujuan penyusunan prototipe dan laporan ini sebagai berikut.

- T1. Menganalisis kondisi saat ini (*current state*) penyelenggaraan *event* pada empat domain arsitektur *enterprise* untuk menurunkan *pain point* dan kebutuhan terukur (Bab II).
- T2. Merancang arsitektur integrasi antara layanan *event*, Tripay, dan sistem absensi QR beserta justifikasi pola, terutama *event/webhook chain*, *360-degree view* peserta, dan otomatisasi sertifikat (Bab III).
- T3. Membangun prototipe berjalan dengan REST API berautentikasi, pesan asinkron melalui RabbitMQ, dan alur bayar, tiket terbit, pindai QR, tercatat hadir, hingga sertifikat (subbab 4.2).
- T4. Menerapkan *audit trail* lintas sistem dan *audit trail* pendanaan yang *tamper-evident*, serta pelindungan data pribadi sesuai prinsip Undang-Undang Nomor 27 Tahun 2022 tentang Pelindungan Data Pribadi (UU PDP) [@uu-pdp] (subbab 3.5 dan 4.2).
- T5. Menyusun peta jalan adopsi dan penilaian risiko solusi sebagai dasar rekomendasi bagi penyelenggara (subbab 4.1, 4.3, dan Bab V).
