# Ketentuan Dosen: Tugas Kelompok AIS (Kelompok 3)

> **Catatan prioritas (dibaca sebelum kutipan).**
> Isi di bawah garis adalah kutipan **verbatim** PDF tugas dosen. Bila teks dosen berbeda dengan keputusan user, yang dipakai adalah **keputusan user**, dan perbedaannya dijelaskan di laporan atau ADR (lihat [PLAN.md §1](PLAN.md#1-context)):
>
> | Teks dosen | Keputusan user (berlaku) | Penjelasan |
> |---|---|---|
> | "anggota + NIM" (Format Laporan) | **NPM** | Istilah kampus UNIPI. |
> | "Payment sandbox: Midtrans/Xendit mode sandbox (Kelompok 1 dan 3)" | **Tripay sandbox** | [ADR-0002](adr/0002-payment-gateway-tripay.md); dikonsultasikan ke dosen sebelum pengumpulan. |
> | "4-5 orang per kelompok" | **7 anggota** | Dikonfirmasi manual ke dosen ([langkah manual butir 8](ops/manual-steps.md)). |
>
> Kutipan tidak boleh disunting. Yang dirapikan hanya tata letak (hasil `pdftotext -layout`) menjadi Markdown: baris yang terpotong kolom disambung, tabel dijadikan tabel Markdown, dan butir "•" dijadikan daftar.

**Sumber:** `~/.eventbemhim/dosen/Tugas_AIS_v2.pdf` (SHA-256 `41bfe191f7117465d4ee1d8b961cb16409c2111e66cd9c2622d8a8d459514cba`), teks `tugas.txt` (SHA-256 `8f20207874ccdd3fbfc85be5e2ad5133c1aeeda31698a23993437a8062a899f2`).

---

## Kepala dokumen

TUGAS KELOMPOK

ARSITEKTUR DAN INTEGRASI SISTEM - Semester 2026/2027 (TI5)

Mata Kuliah: Arsitektur dan Integrasi Sistem

Jumlah Kelompok: 5 Kelompok (4-5 orang per kelompok)

Dosen: Nana Supiana S.Kom.,M.Kom. | Tenggat: Minggu Ke 9

## Panduan Umum

- Setiap kelompok terdiri dari 4-5 orang mahasiswa; setiap anggota berkontribusi aktif
- Kerja mandiri; plagiarisme bernilai 0
- Gunakan referensi dan literatur valid
- Laporan dan presentasi menggunakan bahasa Indonesia yang baik dan benar

## Studi kasus kelompok: baris tabel Kelompok 3

| No | Tema | Masalah Utama | Sistem yang Diintegrasikan | Pola Integrasi Kunci |
|---|---|---|---|---|
| 3 | Event BEM/HIM: Tiket & Absensi QR | Pendaftaran, pembayaran, absensi, sertifikat jalan sendiri-sendiri | Layanan event, payment gateway sandbox, sistem absensi QR | Event/webhook chain, 360-degree view peserta, otomatisasi sertifikat |

## KELOMPOK 3: Event BEM/HIM - Pendaftaran, Tiket, dan Absensi QR

**Kasus**

- Pendaftaran pakai Google Form, pembayaran via transfer manual, absensi lewat WA group - semua terpisah
- Panitia kesulitan merekap peserta, tiket, dan dana sponsor
- Sertifikat participant dibuat manual satu per satu

**Tugas**

- Bangun layanan event utama (pendaftaran + tiket)
- Integrasikan payment gateway sandbox dan sistem absensi QR via event/webhook
- Alur otomatis: bayar -> tiket terbit -> scan QR -> tercatat hadir -> sertifikat otomatis
- 360-degree view peserta untuk panitia; audit trail pendanaan

## OUTPUT TUGAS (SERAGAM UNTUK KELOMPOK 1-6)

### Wajib 1 - Aplikasi Integrasi (Prototype)

- 1 layanan utama sesuai skenario kelompok (API + database)
- 1-2 sistem mitra (mock) yang diintegrasikan, bukan sekadar data seed di DB yang sama
- 1 dashboard web sederhana untuk pengguna dan/atau admin
- Kode dikumpulkan via repositori Git (link GitHub/GitLab pada laporan)

### Wajib 2 - Unsur Integrasi yang Harus Terasa

- REST API dengan autentikasi (API key, OAuth2, atau JWT)
- Event/webhook antar layanan memakai queue (Redis/RabbitMQ) atau mekanisme async setara
- Audit trail transaksi/aksi lintas sistem (siapa, kapan, apa, dari sistem mana)

### Wajib 3 - Dokumen dan Presentasi

- Laporan maksimal 20 halaman (format pada bagian berikutnya)
- Slide presentasi maksimal 15 slide
- Demo saat presentasi: live run atau video maksimal 5 menit

### Teknologi

- Bebas; contoh anjuran: Node.js/Express, Python/FastAPI, atau PHP + SQLite/PostgreSQL + frontend sederhana (React/HTMX)
- Hosting lokal/campus laptop cukup; cloud tidak diwajibkan
- Payment sandbox: Midtrans/Xendit mode sandbox (Kelompok 1 dan 3)

## FORMAT LAPORAN

- Cover: nama kelompok, anggota + NIM, studi kasus, tanggal
- Daftar Isi
- Bab 1: Pendahuluan (latar belakang, tujuan)
- Bab 2: Analisis Masalah (current state, pain points)
- Bab 3: Arsitektur Integrasi: 3.1 High-Level Diagram, 3.2 Component Design, 3.3 Technology Stack, 3.4 Integration Patterns, 3.5 Security Framework, 3.6 Monitoring and Observability
- Bab 4: Implementasi dan Migrasi: 4.1 Roadmap, 4.2 Bukti Implementasi (screenshot demo, skema API, hasil uji), 4.3 Risk Assessment
- Bab 5: Kesimpulan dan Rekomendasi
- Daftar Pustaka (APA/IEEE)
- Lampiran: link repositori kode, diagram detail

Kertas A4; margin kiri 4 cm, kanan 3 cm, atas 3 cm, bawah 3 cm; Times New Roman 12 pt; spasi 1,5; diagram pakai draw.io/Lucidchart/Visio; kumpulkan PDF + PPTX; penamaan: Tugas_Kelompok[N]_[NamaKelompok].pdf

## KRITERIA PENILAIAN

| Komponen | Bobot | Deskripsi |
|---|---|---|
| Analisis Masalah dan Kebutuhan | 15% | Kelengkapan dan kedalaman analisis current state |
| Arsitektur dan Ketepatan Pola Integrasi | 20% | Pemilihan pola (API, event, SSO, CQRS, MDM, dsb.) dan justifikasinya |
| Aplikasi Output dan Demo | 25% | Prototype berjalan, minimal 2 sistem terintegrasi, audit trail berfungsi |
| Security dan Compliance | 10% | Autentikasi, proteksi data, kesesuaian prinsip UU PDP |
| Presentasi dan Tanya Jawab | 15% | Kejelasan, pemeran pembagian topik, kualitas jawaban |
| Dokumentasi | 15% | Kualitas dan kerapian dokumen, link repositori kode |
| Nilai tambah: pengujian otomatis (test suite) | +3 | Bukti kode teruji |
| Nilai tambah: inovasi/usability solusi | +2 | Di luar kewajiban minimum |

*Catatan penyalin: kata "pemeran" tertulis demikian di PDF dan sengaja tidak diubah.*

## JADWAL PENGUMPULAN DAN PRESENTASI

| Tanggal | Kelompok | Kegiatan | Keterangan |
|---|---|---|---|
| Minggu ke-9 | Semua | Pengumpulan Laporan | Online via Email |
| Minggu ke-9 s/d 10 | Kelompok 1 dan 2 | Presentasi | 20 menit per kelompok (termasuk demo) |
| Minggu ke-11 s/d 12 | Kelompok 3 dan 4 | Presentasi | 20 menit per kelompok (termasuk demo) |
| Minggu ke-13 | Kelompok 5 dan 6 | Presentasi | 20 menit per kelompok (termasuk demo) |

## Ketentuan Presentasi

- Durasi: 15 menit presentasi + 5 menit tanya jawab; demo live atau video maksimal 5 menit termasuk dalam durasi
- Setiap anggota presentasi dengan pembagian topik merata
- Slide maksimal 15; siapkan demo jika live
- Seluruh anggota wajib hadir

## CATATAN PENTING

- Plagiarisme: tugas yang terdeteksi plagiat bernilai 0; cantumkan semua referensi
- Keterlambatan: pengurangan nilai
- Kontribusi: peer evaluation dipakai menilai kontribusi individual
- Konsultasi dengan dosen boleh dilakukan sebelum tenggat

Dosen Pengampu,

NANA SUPIANA S.KOM.,M.KOM.
