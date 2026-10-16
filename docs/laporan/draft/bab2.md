<!-- Draf M10a. Anggaran: 3 halaman, sekitar 900 kata termasuk tabel. Angka hanya dari {{m.*}}, {{c.*}}, [@id]. Langkah bertanda "asumsi" wajib dikonfirmasi lewat wawancara panitia. -->

# BAB II ANALISIS MASALAH

## 2.1 Current State

Analisis kondisi saat ini memakai dua sumber: uraian studi kasus pada dokumen tugas dan [[ISI: hasil wawancara panitia BEM UNIPI dan HIMA Teknologi Informasi, berisi narasumber, tanggal, serta jumlah peserta dan lama rekap pada satu event terakhir]]. Langkah yang tidak disebut dokumen tugas ditandai "asumsi". Pemetaan memakai analisis *baseline*, *target*, dan *gap* pada fase B sampai D TOGAF ADM [@p2] [@togaf10].

Gambar 2.1 memodelkan proses saat ini dengan BPMN [@p5]. Panitia membagikan tautan Google Form, peserta mengisi data lalu mentransfer biaya, kemudian mengirim bukti transfer lewat WhatsApp (asumsi). Bendahara mencocokkan mutasi rekening dengan isian formulir secara manual (asumsi). Pada hari pelaksanaan, kehadiran dicatat di grup WhatsApp. Setelah acara, sekretaris menyalin nama peserta hadir ke templat sertifikat satu per satu, sedangkan dana sponsor dicatat di *spreadsheet* terpisah (asumsi).

<!-- GAMBAR G2.1: docs/diagrams/png/G2.1.png -->
Gambar 2.1 BPMN *as-is* penyelenggaraan *event* (G2.1)

Tabel 2.1 *Baseline*, *target*, dan *gap* pada empat domain arsitektur

| Domain | *Baseline* | *Target* | *Gap* |
|---|---|---|---|
| Bisnis | Pendaftaran, pembayaran, absensi, dan sertifikat berjalan terpisah; rekap manual | Satu alur otomatis dari daftar sampai sertifikat; panitia bekerja per organisasi | Belum ada aturan status pendaftaran dan syarat hadir untuk sertifikat |
| Data | Data peserta tersebar di formulir, mutasi rekening, obrolan, dan *spreadsheet*; tanpa pengenal bersama | Satu identitas peserta, tiket berkode unik, *ledger* pendanaan, *360-degree view* | Belum ada model data terpadu serta aturan persetujuan dan retensi |
| Aplikasi | Google Form, *mobile banking*, WhatsApp, dan aplikasi desain tidak saling terhubung | Layanan inti (API dan *worker*), sistem mitra absensi QR, Tripay *sandbox*, dasbor web | Belum ada API, *webhook*, dan antrean pesan antarsistem |
| Teknologi | Layanan umum di perangkat pribadi panitia; tanpa log terpusat | Kontainer di balik satu *gateway*, PostgreSQL, RabbitMQ, *observability* | Belum ada infrastruktur bersama, autentikasi terpusat, dan jejak audit |

Tabel 2.2 memetakan pemangku kepentingan ke kategori *stakeholder* pada materi kuliah [@p1], sedangkan Tabel 2.3 meringkas pembagian peran saat ini dengan notasi RACI dari materi yang sama.

Tabel 2.2 Pemangku kepentingan

| Pemangku kepentingan | Kategori [@p1] | Kepentingan utama |
|---|---|---|
| Ketua BEM/HIMA | C-Level (*executive sponsor*) | Pertanggungjawaban kegiatan dan dana |
| Ketua pelaksana, sekretaris, petugas gerbang | *End users* (panitia) | Rekap tanpa kerja ulang; validasi tiket tidak ganda |
| Bendahara | *Data steward* | Kecocokan pembayaran, sponsor, dan pengeluaran |
| Peserta | *End users*, subjek data pribadi | Status jelas, tiket, sertifikat, dan hak atas data |
| Tripay, pengelola sistem absensi | *Vendor/partner* | Integrasi aman dan sesuai kontrak API |
| Tim pengembang, admin platform | *Solution architect*, *IT operations* | Sistem mudah dipasang dan dipantau |
| Sponsor | Pihak eksternal | Bukti penggunaan dana |

Tabel 2.3 RACI ringkas kondisi saat ini (asumsi, dikonfirmasi lewat wawancara)

| Aktivitas | Ketua BEM/HIMA | Ketua pelaksana | Bendahara | Sekretaris | Petugas gerbang |
|---|---|---|---|---|---|
| Membuka pendaftaran | I | A | C | R | - |
| Verifikasi pembayaran | I | A | R | C | - |
| Pencatatan kehadiran | - | A | - | C | R |
| Pembuatan sertifikat | I | A | - | R | - |
| Rekap dana sponsor | A | C | R | I | - |

Sekretaris dan bendahara memegang R pada pekerjaan yang paling banyak menyalin data. Pada kondisi target, langkah rutin tersebut dijalankan sistem, sedangkan panitia tetap A.

## 2.2 Pain Points

Tabel 2.4 merunut setiap *pain point* ke dampak menurut kategori dampak *silo* pada materi kuliah [@p3], akar masalah, dan ID kebutuhan.

Tabel 2.4 *Pain point*, dampak, akar masalah, dan kebutuhan

| ID | *Pain point* | Dampak [@p3] | Akar masalah | Kebutuhan |
|---|---|---|---|---|
| PP1 | Bukti transfer dicocokkan manual dengan isian formulir | Kesalahan dan pengerjaan ulang; status bayar terlambat | Pembayaran tidak terhubung dengan pendaftaran | FR-02, FR-03, NFR-02 |
| PP2 | Rekap peserta, tiket, dan kehadiran tersebar di beberapa kanal | Status tidak terlihat secara *real-time* | *Silo* data tanpa pengenal peserta bersama | FR-01, FR-06 |
| PP3 | Absensi lewat grup WhatsApp mudah dititipkan atau tercatat ganda | Data hadir dan sertifikat tidak valid | Tiket tidak unik dan tidak dapat diverifikasi | FR-03, FR-04, NFR-03 |
| PP4 | Sertifikat dibuat satu per satu | Biaya operasional tinggi karena kerja administrasi berulang | Tidak ada pemicu otomatis dari data kehadiran | FR-05 |
| PP5 | Dana sponsor dan pengeluaran dicatat terpisah | Pertanggungjawaban dana sulit diaudit | Tidak ada *ledger* dan jejak audit tahan ubah | FR-07, NFR-04 |
| PP6 | Data pribadi peserta tersebar tanpa persetujuan dan retensi jelas | Risiko pelanggaran UU PDP [@uu-pdp] | Tidak ada tata kelola data pribadi | NFR-05 |

NFR-01, NFR-06, dan NFR-07 diturunkan dari kewajiban tugas (REST API berautentikasi, aplikasi yang benar-benar berjalan, dan demo), bukan dari *pain point*.

### Kebutuhan terukur

Tabel 2.5 Kebutuhan fungsional

| ID | Kebutuhan | Ukuran penerimaan |
|---|---|---|
| FR-01 | Peserta terverifikasi mendaftar *event* dengan persetujuan pemrosesan data | Pendaftaran bersamaan tidak melampaui kapasitas; persetujuan tersimpan beserta waktunya |
| FR-02 | Pembayaran melalui Tripay *sandbox* | *Callback* bertanda tangan sah mengubah status; *callback* ganda tidak menggandakan efek |
| FR-03 | Tiket terbit otomatis setelah lunas | Tiket berisi kode QR dan kode pendek {{c.short_code_len}} karakter terbit lewat *outbox* dan RabbitMQ |
| FR-04 | Pemindaian tiket oleh sistem mitra absensi | Pindai pertama tercatat hadir; pindai ulang ditolak "sudah dipakai"; kehadiran sampai ke layanan inti lewat *webhook* |
| FR-05 | Sertifikat otomatis | Setelah *event* ditutup, setiap peserta hadir memperoleh PDF dengan halaman verifikasi publik |
| FR-06 | *360-degree view* peserta untuk panitia | Status daftar, bayar, tiket, hadir, sertifikat, dan aktivitas tampil dalam satu halaman |
| FR-07 | *Audit trail* lintas sistem dan *ledger* pendanaan | Setiap entri memuat pelaku, waktu, aksi, dan sistem asal; sponsor, pengeluaran, dan pembalikan tercatat |

Tabel 2.6 Kebutuhan nonfungsional

| ID | Kebutuhan | Ukuran dan bukti |
|---|---|---|
| NFR-01 | Autentikasi dan otorisasi API | JWT dengan *access token* {{c.access_token_ttl_min}} menit dan Google OIDC; uji otorisasi objek dan fungsi (API1 dan API5 [@owasp-api-2023]) lulus {{m.security_tests_passed}} dari {{m.security_tests_total}} |
| NFR-02 | Integritas pesan antarsistem | Tanda tangan *callback* Tripay diverifikasi [@tripay-dev]; *webhook* absensi memakai Standard Webhooks dengan toleransi waktu {{c.webhook_tolerance_min}} menit dan `webhook-id` sebagai kunci idempotensi [@standard-webhooks] |
| NFR-03 | Pesan tidak hilang saat layanan atau *broker* mati | *Transactional outbox* [@outbox]; *quorum queue* dengan batas pengiriman {{c.rabbit_delivery_limit}} kali lalu *dead letter* [@rabbitmq-quorum] |
| NFR-04 | Jejak audit *tamper-evident* | Perubahan satu entri audit terdeteksi oleh verifikasi rantai HMAC |
| NFR-05 | Kepatuhan prinsip UU PDP | Persetujuan tercatat, *masking* di tampilan, ekspor dan hapus data atas permintaan subjek, akun belum terverifikasi dihapus setelah {{c.unverified_retention_days}} hari |
| NFR-06 | Kemudahan pemasangan | Seluruh layanan berjalan dengan `docker compose up` dan hanya membuka port {{c.gateway_port}} |
| NFR-07 | Keteramatan | Setiap permintaan membawa `request_id` di log; metrik antrean dan *outbox* terbaca di panel Integrasi |

Status pemenuhan setiap kebutuhan dilaporkan pada subbab 4.2.
