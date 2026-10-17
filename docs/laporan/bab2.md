<!-- Bab II. Anggaran: 3 halaman. Angka hanya dari {{m.*}}, {{c.*}}, [@id]. Langkah bertanda "asumsi" wajib dikonfirmasi lewat wawancara panitia. -->

# BAB II ANALISIS MASALAH

## 2.1 Current State

Gambar 2.1 memodelkan proses saat ini dengan BPMN [@p5] berdasarkan uraian studi kasus pada dokumen tugas dan praktik umum kepanitiaan event mahasiswa; langkah yang tidak disebut dokumen tugas ditandai "asumsi".

<!-- GAMBAR G2.1: docs/diagrams/png/G2.1.png -->
Gambar 2.1 BPMN *as-is* penyelenggaraan *event* (G2.1)

Peserta mengisi Google Form, mentransfer biaya, dan mengirim bukti lewat WhatsApp (asumsi); bendahara mencocokkan mutasi secara manual (asumsi); kehadiran dicatat di grup WhatsApp; sekretaris menyalin nama peserta hadir ke templat sertifikat. Tabel 2.1 memuat analisis *baseline*, *target*, dan *gap* [@p2], Tabel 2.2 memetakan pemangku kepentingan [@p1], dan Tabel 2.3 meringkas peran saat ini (RACI).

Tabel 2.1 *Baseline*, *target*, dan *gap* pada empat domain arsitektur

| Domain | *Baseline* | *Target* | *Gap* |
|---|---|---|---|
| Bisnis | proses terpisah; rekap manual | satu alur otomatis daftar sampai sertifikat | aturan status dan syarat hadir |
| Data | tersebar di formulir, mutasi, obrolan | identitas tunggal, tiket unik, *ledger* | model terpadu, persetujuan, retensi |
| Aplikasi | aplikasi tidak terhubung | layanan inti, mitra absensi, Tripay, dasbor | API, *webhook*, antrean pesan |
| Teknologi | perangkat pribadi panitia | kontainer di balik satu *gateway* | autentikasi, jejak audit |

Tabel 2.2 Pemangku kepentingan

| Pemangku kepentingan | Kategori [@p1] | Kepentingan utama |
|---|---|---|
| Ketua BEM/HIMA | C-Level (*executive sponsor*) | pertanggungjawaban kegiatan dan dana |
| Panitia (pelaksana, sekretaris, gerbang) | *End users* | rekap tanpa kerja ulang |
| Bendahara | *Data steward* | kecocokan bayar, sponsor, pengeluaran |
| Peserta | *End users*, subjek data | status jelas, hak atas data |
| Tripay, pengelola absensi, tim TI | *Vendor/partner*, *IT operations* | integrasi aman, mudah dipantau |

Tabel 2.3 RACI ringkas kondisi saat ini (asumsi, dikonfirmasi lewat wawancara)

| Aktivitas | Ketua BEM/HIMA | Ketua pelaksana | Bendahara | Sekretaris | Petugas gerbang |
|---|---|---|---|---|---|
| Membuka pendaftaran | I | A | C | R | - |
| Verifikasi pembayaran | I | A | R | C | - |
| Pencatatan kehadiran | - | A | - | C | R |
| Pembuatan sertifikat | I | A | - | R | - |
| Rekap dana sponsor | A | C | R | I | - |

## 2.2 Pain Points

Tabel 2.4 merunut *pain point* ke dampak *silo* [@p3], akar masalah, dan kebutuhan; NFR-01, NFR-06, dan NFR-07 berasal dari kewajiban tugas.

Tabel 2.4 *Pain point*, dampak, akar masalah, dan kebutuhan

| ID | *Pain point* | Dampak [@p3] | Akar masalah | Kebutuhan |
|---|---|---|---|---|
| PP1 | bukti transfer dicocokkan manual | kesalahan, status bayar terlambat | bayar tidak terhubung dengan daftar | FR-02, FR-03, NFR-02 |
| PP2 | rekap tersebar di beberapa kanal | status tidak terlihat *real-time* | tanpa pengenal peserta bersama | FR-01, FR-06 |
| PP3 | absensi WhatsApp mudah dititipkan | data hadir tidak valid | tiket tidak unik dan tidak terverifikasi | FR-03, FR-04, NFR-03 |
| PP4 | sertifikat dibuat satu per satu | biaya administrasi berulang | tidak ada pemicu dari data hadir | FR-05 |
| PP5 | dana sponsor dicatat terpisah | sulit diaudit | tanpa *ledger* dan jejak tahan ubah | FR-07, NFR-04 |
| PP6 | data pribadi tanpa persetujuan dan retensi | risiko pelanggaran UU PDP [@uu-pdp] | tanpa tata kelola data pribadi | NFR-05 |

### Kebutuhan terukur

Tabel 2.5 Kebutuhan fungsional

| ID | Kebutuhan | Ukuran penerimaan |
|---|---|---|
| FR-01 | pendaftaran dengan persetujuan | kapasitas tidak terlampaui saat bersamaan; persetujuan tersimpan |
| FR-02 | pembayaran Tripay *sandbox* | *callback* sah mengubah status; *callback* ganda tanpa efek ganda |
| FR-03 | tiket otomatis setelah lunas | QR dan kode pendek {{c.short_code_len}} karakter lewat *outbox* dan RabbitMQ |
| FR-04 | pemindaian di sistem mitra | pindai ulang ditolak; kehadiran sampai ke inti lewat *webhook* |
| FR-05 | sertifikat otomatis | peserta hadir memperoleh PDF terverifikasi publik setelah *event* ditutup |
| FR-06 | *360-degree view* peserta | daftar, bayar, tiket, hadir, sertifikat dalam satu halaman |
| FR-07 | *audit trail* dan *ledger* | pelaku, waktu, aksi, sistem asal; sponsor, pengeluaran, pembalikan |

Tabel 2.6 Kebutuhan nonfungsional

| ID | Kebutuhan | Ukuran dan bukti |
|---|---|---|
| NFR-01 | autentikasi dan otorisasi | JWT {{c.access_token_ttl_min}} menit, Google OIDC; uji API1 dan API5 [@owasp-api-2023] |
| NFR-02 | integritas pesan | tanda tangan Tripay [@tripay-dev]; Standard Webhooks [@standard-webhooks], toleransi {{c.webhook_tolerance_min}} menit |
| NFR-03 | pesan tidak hilang | *outbox*; *quorum queue*, {{c.rabbit_delivery_limit}} kali pengiriman lalu *dead letter* |
| NFR-04 | audit *tamper-evident* | perubahan entri terdeteksi rantai HMAC |
| NFR-05 | prinsip UU PDP | persetujuan, *masking*, ekspor, hapus; akun belum terverifikasi dihapus {{c.unverified_retention_days}} hari |
| NFR-06 | mudah dipasang | `docker compose up`; hanya port {{c.gateway_port}} terbuka |
| NFR-07 | keteramatan | `request_id` di *log*; metrik antrean di panel Integrasi |
