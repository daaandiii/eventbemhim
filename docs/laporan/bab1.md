<!-- Bab I. Anggaran: 1 halaman (sekitar 280 kata). Angka hanya dari {{m.*}}, {{c.*}}, [@id]. -->

# BAB I PENDAHULUAN

## 1.1 Latar Belakang

Pada studi kasus Kelompok 3, pendaftaran *event* Badan Eksekutif Mahasiswa (BEM) dan Himpunan Mahasiswa (HIMA) memakai Google Form, pembayaran memakai transfer manual, dan absensi dicatat lewat grup WhatsApp. Panitia sulit merekap peserta, tiket, dan dana sponsor, sedangkan sertifikat dibuat manual satu per satu. Kondisi ini mencerminkan *silo* data: setiap unit menyimpan datanya sendiri sehingga sulit dijangkau unit lain [@p1], dan perpindahan informasi bergantung pada serah terima manual [@p3].

Laporan ini membangun prototipe integrasi EventBEMHIM: layanan *event* utama untuk pendaftaran dan tiket yang terhubung dengan *payment gateway* Tripay dan sistem absensi QR sebagai sistem mitra terpisah melalui *event* dan *webhook*; sistem juga berjalan dalam mode produksi (subbab 4.1). Dosen pengampu menyetujui penyesuaian berikut: Tripay menggantikan anjuran Midtrans atau Xendit (subbab 3.3), tujuh anggota kelompok, dan istilah NPM sebagai pengganti NIM. BEM UNIPI dan HIMA Teknologi Informasi dipakai sebagai contoh penyelenggara dalam studi kasus; sistem belum diujicobakan pada kegiatan nyata. Tahapan kerja mengikuti ADM pada TOGAF Standard, 10th Edition [@togaf10] sesuai materi kuliah [@p2]: fase A sampai D di Bab II dan III, fase E sampai G di Bab IV.

## 1.2 Tujuan

- T1. Menganalisis kondisi saat ini pada empat domain arsitektur *enterprise* untuk menurunkan *pain point* dan kebutuhan terukur.
- T2. Merancang arsitektur integrasi layanan *event*, Tripay, dan sistem absensi QR beserta justifikasi polanya.
- T3. Membangun prototipe berjalan dengan REST API berautentikasi dan pesan asinkron untuk alur bayar sampai sertifikat.
- T4. Menerapkan *audit trail* lintas sistem dan pendanaan yang *tamper-evident* serta prinsip Undang-Undang Nomor 27 Tahun 2022 tentang Pelindungan Data Pribadi (UU PDP) [@uu-pdp].
- T5. Menyusun peta jalan adopsi dan penilaian risiko sebagai dasar rekomendasi.
