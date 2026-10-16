# Penilaian dampak pelindungan data pribadi (DPIA): view 360 peserta

| Atribut | Nilai |
|---|---|
| Dasar | Pasal 34 UU 27/2022: penilaian dampak wajib untuk pemrosesan berisiko tinggi, antara lain pemrosesan untuk **pencocokan atau penggabungan sekelompok data** |
| Pemicu | Endpoint view 360 menggabungkan data pendaftaran, pembayaran, tiket, kehadiran, sertifikat, dan timeline audit satu peserta dalam satu tampilan untuk panitia |
| Cakupan | `GET /api/v1/orgs/{orgID}/participants/{userId}/360` dan daftar peserta `GET /api/v1/orgs/{orgID}/events/{eventId}/participants` (panel panitia); pembacaan admin lintas org |
| Penilai | Kelompok 3 (operator prototipe), untuk disetujui pengendali (`PDP_CONTROLLER_NAME`) |
| Tanggal | 17-10-2026 (berdasarkan kode Gelombang 1) |
| Status | Draf untuk prototipe dengan data sintetis; wajib ditinjau ulang sebelum dipakai peserta nyata |

## 1. Deskripsi pemrosesan

**Apa yang digabung.** Untuk satu peserta, view 360 menyusun:
- kartu identitas: nama, email **dimasking**, NPM **dimasking**;
- pendaftaran di event milik org panitia: status, tahapan perjalanan (pendaftaran → pembayaran → tiket → hadir → sertifikat);
- status pembayaran dan metode (tanpa data kartu atau rekening, karena sistem tidak pernah menerimanya);
- status tiket dan kehadiran (waktu pindai, gerbang);
- sertifikat (nomor seri, status);
- timeline dari `audit_log` yang dibatasi pada subjek tersebut **dan** org/event/registrasi milik org panitia.

**Bagaimana.** Read model dihitung per permintaan dari tabel DB core (`backend/internal/registration/panel.go`, `regview`); hasilnya tidak disimpan sebagai profil terpisah. Setiap pembukaan menulis audit `participant360.viewed` (aktor, org, subjek) yang tidak ditampilkan di feed aktivitas peserta.

**Siapa yang mengakses.** Anggota org yang memiliki event tempat peserta mendaftar. Admin dapat membaca lintas org; akses lintas org diaudit.

**Tujuan.** Membantu panitia menyelesaikan masalah nyata peserta: pembayaran macet, tiket belum terbit, pemindaian ditolak, nama di sertifikat salah. View ini bukan alat penilaian, pemeringkatan, atau pemasaran.

## 2. Kebutuhan dan proporsionalitas

| Pertanyaan | Jawaban |
|---|---|
| Apakah tujuan bisa dicapai tanpa penggabungan? | Sulit. Tanpa view 360, panitia harus menelusuri lima layar atau meminta tangkapan layar dari peserta lewat WhatsApp, yang justru menyebarkan data lebih luas |
| Data paling sedikit yang cukup? | Identitas dimasking; hanya event milik org panitia; timeline tanpa isi pesan, hanya jenis aksi dan waktu |
| Apakah subjek diberi tahu? | Sebagian. `/privasi` menyatakan penyelenggara hanya melihat data peserta event miliknya dan menyebut kategori data (pendaftaran, pembayaran, tiket, kehadiran, sertifikat), tetapi belum menyebut bahwa data itu ditampilkan tergabung dalam satu view (tindakan 5) |
| Dasar pemrosesan | Pelaksanaan pendaftaran yang diminta subjek dan kepentingan sah penyelenggara menangani masalah layanan (Pasal 20) |
| Hak subjek tetap bisa dijalankan? | Ya. Ekspor menyertakan seluruh riwayat audit subjek; setelah hapus akun, view 360 hanya menampilkan "Pengguna terhapus" tanpa email atau NPM |

## 3. Penilaian risiko

Skala: kemungkinan dan dampak **R**endah, **S**edang, **T**inggi. Risiko sisa dinilai setelah kontrol yang sudah ada di kode.

| No | Risiko bagi subjek | Kemungkinan | Dampak | Kontrol yang sudah ada (bukti) | Risiko sisa |
|---|---|---|---|---|---|
| 1 | Panitia org lain melihat profil peserta (IDOR/BOLA) | S | T | `RequireOrgMember` dicek ke DB per permintaan; repository panel wajib menerima `orgID`; peserta tanpa pendaftaran di org itu dijawab 404 (tes integrasi subtes "panel peserta, 360, dashboard": org HIMA mendapat 404; `TestAuthzMatrixAdminAndOrg`) | R |
| 2 | Identitas lengkap tersebar dari layar panel (tangkapan layar, salin-tempel) | S | S | Email dan NPM dimasking di daftar peserta dan view 360 (`regview.MaskEmail`, tes `TestMasking`); tidak ada fitur ekspor view 360 | R |
| 3 | Panitia yang sah membuka profil tanpa keperluan (penyalahgunaan orang dalam) | S | S | Audit `participant360.viewed` per pembukaan (tes memastikan tepat satu baris audit); admin dapat meninjau lewat `GET /api/v1/admin/audit` | S, perlu tinjauan berkala (tindakan 2) |
| 4 | Timeline membocorkan kegiatan peserta di org lain | R | S | Timeline difilter pada subjek **dan** org/event/registrasi milik org pemanggil | R |
| 5 | Penggabungan dipakai untuk profiling (mis. menilai keaktifan mahasiswa) | R | S | Tidak ada skor, peringkat, atau ekspor 360; tujuan dibatasi di `/privasi` | R |
| 6 | Akses admin lintas org disalahgunakan | R | T | Admin hanya dari `ADMIN_EMAILS` + akun terverifikasi; dicabut otomatis bila email dihapus dari daftar; akses lintas org diaudit | R |
| 7 | Sesi panitia dicuri lalu dipakai membuka banyak profil | R | T | Token akses 15 menit di memori, refresh cookie `__Host-` HttpOnly dengan deteksi reuse, `CrossOriginProtection`; logout-all mencabut semua sesi | R |
| 8 | Data setelah hapus akun masih tampil | R | S | Hapus akun menganonimkan identitas dalam satu transaksi; tes integrasi "ekspor dan hapus akun" | R |
| 9 | Rantai audit dimanipulasi untuk menutupi akses | R | S | Audit append-only (trigger + REVOKE), rantai HMAC + checkpoint, `GET /api/v1/admin/audit/verify` (tes `TestAuditChainConcurrentTwoPools`, `TestAuditTruncatedTailAndRollback`, `TestVerifyIntactChain`) | R, bergantung kerahasiaan `AUDIT_HMAC_KEY` |

Pemicu risiko tinggi lain menurut Pasal 34 juga diperiksa: tidak ada pengambilan keputusan otomatis berakibat hukum, tidak ada data spesifik (kesehatan, biometrik, agama, anak), skala kecil (event kampus). Pencatatan kehadiran bersifat per event untuk sertifikat, bukan pemantauan sistematis lintas waktu.

## 4. Tindakan tambahan

| No | Tindakan | Penanggung jawab | Status |
|---|---|---|---|
| 1 | Tampilkan alasan atau konteks pembukaan view 360 (mis. nomor tiket bantuan) sebagai field opsional di audit | Tim pengembang | Usulan |
| 2 | Admin meninjau audit `participant360.viewed` per event setelah event selesai | Admin | Prosedur, belum terjadwal |
| 3 | Batasi frekuensi pembukaan view 360 per panitia per jam untuk mendeteksi penelusuran massal | Tim pengembang | Usulan |
| 4 | Ulangi DPIA sebelum peserta nyata, setelah lokasi VPS diketahui (manual-steps butir 1) | Pengendali | Wajib sebelum produksi |
| 5 | Tambah satu kalimat di `/privasi` (`web/src/copy/privasi.ts`): panitia dapat melihat ringkasan gabungan pendaftaran, pembayaran, tiket, kehadiran, dan sertifikat peserta event miliknya, dan setiap pembukaan dicatat | Tim pengembang (pemilik teks UI) | Usulan |

## 5. Kesimpulan

Dengan kontrol yang sudah ada di kode, risiko sisa penggabungan data di view 360 dinilai **rendah sampai sedang** dan dapat diterima untuk prototipe dengan data sintetis. Sebelum dipakai peserta nyata, pengendali perlu menyetujui dokumen ini, menjalankan tindakan 2, 4, dan 5, serta memutuskan tindakan 1 dan 3.

| Persetujuan | Nama | Tanggal |
|---|---|---|
| Pengendali data | (diisi pengendali) | |
| Perwakilan tim | (diisi tim) | |
