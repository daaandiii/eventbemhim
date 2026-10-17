# Prosedur insiden data pribadi (notifikasi 3 x 24 jam)

Dokumen ini dipakai saat ada dugaan **kegagalan pelindungan data pribadi** di EventBEMHIM: data pribadi peserta, panitia, atau admin terungkap, diubah, hilang, rusak, atau diakses pihak yang tidak berwenang, baik disengaja maupun tidak. Dasar hukumnya Pasal 46 UU 27/2022 tentang Pelindungan Data Pribadi (UU PDP).

Ringkasan kewajiban Pasal 46:

| Ayat | Isi | Cara kita memenuhinya |
|---|---|---|
| (1) | Pemberitahuan **tertulis** paling lambat **3 x 24 jam** kepada subjek data dan lembaga | Templat A (subjek) dan B (lembaga) di bawah; jam dihitung dari T0 |
| (2) | Isi minimal: data yang terungkap; kapan dan bagaimana terungkap; upaya penanganan dan pemulihan | Ketiga bagian itu wajib ada di setiap templat |
| (3) | Dalam hal tertentu, pemberitahuan kepada masyarakat | Templat C, diputuskan pengendali |

Catatan konteks (per 17-10-2026):
- UU 27/2022 berlaku penuh sejak 17-10-2024. PP 33/2026 baru berlaku 16-01-2027 dan naskahnya belum ada di JDIH resmi, jadi prosedur ini hanya merujuk pasal UU.
- **Lembaga PDP belum terbentuk.** Surat untuk lembaga (templat B) tetap disiapkan dan diarsipkan bersama log insiden. Ke mana surat itu dikirim selama lembaga belum ada diputuskan dan dicatat oleh pengendali.
- Selama prototipe memakai **data demo sintetis** (akun `@example.com`), insiden pada data demo tetap dicatat dan ditangani, tetapi tidak ada subjek nyata yang perlu diberi tahu. Begitu ada peserta nyata, seluruh prosedur ini berlaku.

## 1. Peran

| Peran | Siapa | Tugas saat insiden |
|---|---|---|
| Pengendali data | `PDP_CONTROLLER_NAME` di `.env` (juga tampil di `/privasi`) | Memutuskan notifikasi, menandatangani surat, menjadi kontak resmi |
| Kontak PDP | `PDP_CONTACT_EMAIL` di `.env` | Kotak masuk laporan dan balasan subjek data |
| Penanggung jawab teknis | Operator server (pemegang akses `docker compose` dan `.env`) | Penahanan, pengumpulan bukti, pemulihan, rotasi kredensial |
| Pencatat | Anggota tim yang ditunjuk | Mengisi log insiden (bagian 6) secara kronologis |

Nama orang tidak ditulis di repo. Daftar kontak tim disimpan di luar repo.

## 2. Linimasa (T0 = saat insiden **diketahui**, bukan saat terjadi)

| Batas | Langkah | Keluaran |
|---|---|---|
| T0 | Catat waktu diketahui, sumber laporan, dan pelapor di log insiden | Baris pertama log |
| T0 + 1 jam | Penahanan awal (bagian 4) dan pengamanan bukti (bagian 5) | Kebocoran berhenti; bukti tersalin |
| T0 + 24 jam | Penilaian: data apa, berapa subjek, sejak kapan, apakah masih berlangsung, risiko bagi subjek | Ringkasan penilaian + daftar subjek terdampak |
| T0 + 48 jam | Draf notifikasi A, B (dan C bila perlu) disetujui pengendali | Draf final |
| **T0 + 72 jam** | **Notifikasi tertulis terkirim** ke subjek dan (bila sudah ada) lembaga | Bukti kirim (log email, salinan surat) |
| T0 + 7 hari | Tinjauan pasca-insiden: akar masalah, perbaikan, pembaruan dokumen | Catatan tinjauan di log |

Menghitung tenggat dari T0 (contoh T0 17-10-2026 08:30 WIB):

```bash
# macOS
date -j -v+72H -f '%Y-%m-%d %H:%M' '2026-10-17 08:30' '+%Y-%m-%d %H:%M WIB'
# Linux
TZ=Asia/Jakarta date -d '2026-10-17 08:30 +72 hours' '+%Y-%m-%d %H:%M WIB'
```

Jangan menunda notifikasi hanya karena penyelidikan belum tuntas. Kirim yang sudah diketahui dalam 72 jam, lalu kirim pembaruan.

## 3. Sumber deteksi di sistem ini

| Sinyal | Tempat melihat | Arti |
|---|---|---|
| Rantai audit rusak | `GET /api/v1/admin/audit/verify` (admin): `valid=false`, `first_broken_seq` terisi; gauge `audit_chain_valid` di `/metrics` internal | Baris audit diubah, dihapus, atau ekornya dipotong |
| Kegagalan tanda tangan webhook atau callback | Counter webhook_failures, tabel `payment_callbacks` (`signature_valid=false`, hanya sha256 yang disimpan) | Ada pihak yang mencoba memalsukan callback Tripay atau webhook absensi |
| Login gagal beruntun | audit `auth.login_failed`, respons 429 | Tebakan sandi (throttle 10 gagal per 15 menit per akun) |
| Penyalahgunaan view 360 | audit `participant360.viewed` | Panitia membuka profil peserta di luar keperluan |
| Rahasia ikut ter-commit | gitleaks di CI dan hook `pre-push` | Kredensial bocor ke riwayat git |
| Email salah kirim | tabel `email_log` (`to_masked`, `to_hash`, status) | Email berisi data pribadi terkirim ke alamat yang salah |
| Laporan dari luar | `PDP_CONTACT_EMAIL`, dosen, peserta | Apa pun; tetap dicatat walau belum terbukti |

## 4. Penahanan awal (pilih sesuai skenario)

Semua perintah dijalankan dari direktori repo di server. Rincian rotasi ada di [runbook.md bagian Rotasi kredensial](runbook.md#rotasi-kredensial).

| Skenario | Tindakan segera |
|---|---|
| Kredensial pihak ketiga bocor (Tripay, Google, SMTP) | Rotasi di dasbor penyedia, isi `.env`, `docker compose up -d`; periksa transaksi atau email yang tidak dikenal |
| Kunci aplikasi bocor (`JWT_SIGNING_KEYS`, `AUTH_CODE_KEY`, `OAUTH_COOKIE_KEY`) | Ganti kunci dan **langsung hapus kunci lama** (untuk JWT: hanya kunci baru yang tersisa), lalu `docker compose up -d api worker`. Token akses palsu yang ditandatangani kunci lama langsung ditolak; pengguna sah tetap masuk lewat refresh token |
| `AUDIT_HMAC_KEY` bocor | Tambah kunci dengan kid baru di posisi pertama, **jangan hapus kunci lama**; catat seq pergantian. Klaim tamper-evident untuk baris lama melemah dan ini harus disebut di laporan insiden |
| Akun panitia atau admin disalahgunakan | Admin mencabut keanggotaan org (`DELETE /api/v1/admin/orgs/{orgID}/members/{userID}`) atau menghapus email dari `ADMIN_EMAILS` lalu `docker compose up -d api`; minta pemilik akun **Keluar dari semua perangkat** dan reset sandi (keduanya mencabut semua sesi) |
| Kebocoran database atau berkas backup | Tentukan salinan mana yang bocor (lihat [deploy.md bagian 6](deploy.md#6-backup-dan-restore-pg_dump)); rotasi sandi role DB; inventaris tabel yang memuat PII ([../pdp/ROPA.md](../pdp/ROPA.md)) |
| Sistem absensi mitra disusupi | Rotasi `ABSENSI_API_KEY` dan `ABSENSI_WEBHOOK_SECRET`; cabut perangkat gerbang di panel; data mitra hanya `ticket_ref`, hash kode, dan `event_ref` (tanpa nama atau email) |
| Situs harus ditutup sementara | `docker compose stop gateway` (data tetap utuh; antrean dan outbox melanjutkan setelah dinyalakan lagi) |

Hindari langkah yang menghapus bukti: jangan `docker compose down -v`, jangan purge DLQ, jangan restore backup sebelum bukti tersalin.

## 5. Pengamanan bukti

Simpan bukti di luar repo, dengan izin 700/600, karena isinya bisa memuat data pribadi.

```bash
mkdir -p ~/insiden/$(date +%Y%m%d) && chmod 700 ~/insiden/$(date +%Y%m%d) && cd ~/insiden/$(date +%Y%m%d)
# 1) log kontainer sejak perkiraan awal insiden (log sudah memasking PII, tetapi tetap rahasia)
(cd /home/dandi/eventbemhim && docker compose logs --since 48h --timestamps) > compose-logs.txt
# 2) status rantai audit (butuh token admin; lihat runbook bagian "Token admin dari terminal")
curl -fsS -H "Authorization: Bearer $TOKEN" http://127.0.0.1:3017/api/v1/admin/audit/verify > audit-verify.json
# 3) salinan baca-saja tabel audit untuk analisis (format custom, bisa dibuka pg_restore)
(cd /home/dandi/eventbemhim && docker compose exec -T postgres pg_dump -U postgres -d eventbem -Fc -t audit_log -t audit_checkpoints -t audit_head) > audit.dump
sha256sum compose-logs.txt audit-verify.json audit.dump > SHA256SUMS   # macOS: shasum -a 256 ...
```

`/home/dandi/eventbemhim` adalah lokasi repo di server produksi; sesuaikan bila berbeda. Salin juga set backup terenkripsi terbaru sebagai bukti kondisi sebelum insiden (`cp -a /home/dandi/eventbemhim-backups/latest/. ./backup-set/`, lihat [backup.md](backup.md)), karena retensi otomatis menghapus set setelah 14 hari. Log nginx existing dan log Cloudflare (bila tersedia di paket akun) ikut disalin bila insiden melibatkan akses dari luar.

## 6. Log insiden

Tabel `pdp_incidents` belum diimplementasikan (SHOULD di PLAN §8.4), jadi log dicatat manual. Salin templat ini ke berkas di luar repo:

```text
ID insiden        : INS-YYYYMMDD-01
T0 (diketahui)    : YYYY-MM-DD HH:MM WIB      Tenggat 72 jam: YYYY-MM-DD HH:MM WIB
Perkiraan terjadi : YYYY-MM-DD HH:MM WIB s.d. YYYY-MM-DD HH:MM WIB
Sumber laporan    : (audit verify | gitleaks | email ke kontak PDP | lainnya)
Sistem terdampak  : (core api/worker | DB eventbem | absensi | email | backup | lainnya)
Kategori data     : (nama | email | NPM | status pembayaran | tiket | kehadiran | sertifikat | lainnya)
Jumlah subjek     : (angka atau perkiraan)    Data demo saja? (ya/tidak)
Kronologi         : [YYYY-MM-DD HH:MM] kejadian ... (satu baris per langkah)
Penahanan         : ...
Bukti tersimpan   : (lokasi + SHA256SUMS)
Notifikasi subjek : (terkirim YYYY-MM-DD HH:MM, kanal, jumlah)
Notifikasi lembaga: (terkirim/diarsipkan YYYY-MM-DD HH:MM, alasan)
Pengumuman publik : (ya/tidak, alasan)
Akar masalah      : ...
Perbaikan         : ...
Disetujui         : (pengendali, tanggal)
```

## 7. Templat notifikasi

Isi bagian dalam kurung siku. Bahasa Indonesia, sapaan "Anda", tanpa istilah teknis yang tidak perlu. Ketiga unsur wajib Pasal 46 ayat (2) ditandai.

### A. Kepada subjek data (email dari alamat pengirim aplikasi, salinan ke kontak PDP)

Subjek: `Pemberitahuan insiden data pribadi di EventBEMHIM`

```text
Yth. [nama atau "Pengguna EventBEMHIM"],

Kami memberi tahu Anda tentang insiden yang menyangkut data pribadi Anda di EventBEMHIM,
sesuai Pasal 46 Undang-Undang Nomor 27 Tahun 2022 tentang Pelindungan Data Pribadi.

1. Data pribadi yang terungkap (Pasal 46 ayat (2) huruf a)
   [contoh: nama lengkap, alamat email, dan nama event yang Anda daftari.
    Kata sandi tidak termasuk karena disimpan dalam bentuk hash.]

2. Kapan dan bagaimana data terungkap (Pasal 46 ayat (2) huruf b)
   [contoh: pada 16 Oktober 2026 pukul 21.00 sampai 22.30 WIB, sebuah berkas cadangan
    basis data dapat diakses pihak yang tidak berwenang karena kesalahan konfigurasi server.]
   Kami mengetahui insiden ini pada [tanggal, jam] WIB.

3. Upaya penanganan dan pemulihan (Pasal 46 ayat (2) huruf c)
   [contoh: akses ke berkas sudah ditutup pada [jam], seluruh kredensial server sudah diganti,
    dan sesi masuk semua pengguna sudah dicabut.]

Yang kami sarankan untuk Anda lakukan:
   [contoh: masuk kembali dan ganti kata sandi Anda; waspadai email yang mengaku dari panitia
    dan meminta pembayaran di luar aplikasi.]

Hak Anda tetap berlaku: Anda dapat mengunduh data Anda atau menghapus akun dari halaman Profil,
dan menghubungi kami di [PDP_CONTACT_EMAIL] untuk pertanyaan atau keberatan.

Hormat kami,
[PDP_CONTROLLER_NAME]
Pengendali data EventBEMHIM
```

### B. Kepada lembaga penyelenggara pelindungan data pribadi (surat resmi)

```text
Nomor    : [nomor surat]
Lampiran : [kronologi, daftar kategori data, bukti penanganan]
Perihal  : Pemberitahuan kegagalan pelindungan data pribadi

Dengan hormat,

Berdasarkan Pasal 46 ayat (1) huruf b Undang-Undang Nomor 27 Tahun 2022 tentang Pelindungan
Data Pribadi, kami selaku pengendali data pribadi sistem EventBEMHIM menyampaikan pemberitahuan
sebagai berikut.

Identitas pengendali : [PDP_CONTROLLER_NAME], kontak [PDP_CONTACT_EMAIL]
Sistem               : EventBEMHIM, pendaftaran, tiket, dan absensi event BEM/HIMA
Waktu diketahui      : [tanggal, jam] WIB
Perkiraan waktu      : [rentang] WIB

a. Data pribadi yang terungkap: [kategori data] milik sekitar [jumlah] subjek data.
b. Kapan dan bagaimana terungkap: [uraian singkat penyebab dan jalur akses].
c. Upaya penanganan dan pemulihan: [penahanan, rotasi kredensial, perbaikan, pemberitahuan
   kepada subjek pada tanggal ...].

Kami akan menyampaikan pembaruan bila ada temuan baru.

[kota], [tanggal]
[PDP_CONTROLLER_NAME]
```

Selama lembaga belum terbentuk: tanda tangani, simpan sebagai PDF bersama log insiden, dan catat keputusan pengendali tentang penerima surat.

### C. Pengumuman publik (Pasal 46 ayat (3), bila diputuskan perlu)

Dipasang sebagai pengumuman di beranda atau dikirim ke kanal resmi BEM/HIMA. Pertimbangannya antara lain: subjek terdampak tidak bisa dihubungi satu per satu, jumlahnya besar, atau ada risiko penipuan yang perlu diwaspadai publik.

```text
Pengumuman insiden data pribadi EventBEMHIM

Pada [tanggal] kami mengetahui adanya insiden yang menyangkut data pribadi sebagian pengguna
EventBEMHIM, yaitu [kategori data]. Insiden terjadi karena [penyebab singkat] dan sudah kami
tangani dengan [tindakan]. Pengguna terdampak sudah kami hubungi lewat email pada [tanggal].
Bila Anda punya pertanyaan, hubungi [PDP_CONTACT_EMAIL].
```

## 8. Setelah insiden

- Perbarui [../pdp/RETENSI.md](../pdp/RETENSI.md), [../pdp/DPIA.md](../pdp/DPIA.md), dan [../pdp/COMPLIANCE_MATRIX.md](../pdp/COMPLIANCE_MATRIX.md) bila akar masalah menunjukkan celah kontrol.
- Bila backup dipulihkan, ulangi penghapusan akun yang terjadi setelah waktu backup (lihat [runbook.md bagian Backup dan restore](runbook.md#backup-dan-restore)).
- Simpan log insiden dan bukti selama masa yang ditetapkan pengendali; usulan default 2 tahun di [../pdp/RETENSI.md](../pdp/RETENSI.md).
