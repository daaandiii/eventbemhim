# Jadwal retensi data pribadi

Dokumen ini menjelaskan berapa lama setiap kelompok data disimpan, bagaimana data dihapus atau dianonimkan, dan bagian mana yang masih manual. Dasarnya prinsip pembatasan tujuan dan penyimpanan (Pasal 27 sampai 28) serta kewajiban menghapus atau memusnahkan data (Pasal 42 sampai 45) UU 27/2022.

Kolom **Mekanisme**: **Otomatis** = dijalankan kode tanpa campur tangan; **Hak subjek** = terjadi saat subjek memakai fitur hapus akun; **Manual** = prosedur operator; **Belum** = celah yang diketahui (usulan ada di kolom tindakan).

## 1. Tabel retensi

| Data | Lokasi | Retensi | Mekanisme | Bukti kode atau prosedur |
|---|---|---|---|---|
| Akun belum terverifikasi (dibuat lewat sandi, bukan demo) | `users` + baris terkait (CASCADE) | **7 hari** sejak dibuat | Otomatis: `auth.RunCleanup` tiap jam (advisory lock), audit `auth.unverified_purged` per akun | `backend/internal/auth/cleanup.go`, konstanta `UnverifiedMaxAge`; tes `TestCleanupUnverified` |
| OTP verifikasi dan reset sandi | `auth_codes` (hanya HMAC kode) | Berlaku 10 menit; baris dihapus 1 hari setelah kedaluwarsa | Otomatis (`RunCleanup`) | `backend/internal/auth/config.go` (`CodeTTL`), `cleanup.go` |
| Refresh token | `refresh_tokens` | Berlaku 14 hari (bergeser saat rotasi); baris dihapus 1 hari setelah kedaluwarsa; seluruhnya dihapus saat logout-all, reset sandi, atau hapus akun | Otomatis + hak subjek | `config.go` (`RefreshTTL`), `cleanup.go`, `registration/pdp.go` |
| Token akses | Memori SPA saja | 15 menit | Otomatis (kedaluwarsa) | `backend/internal/authn/jwt.go` (`AccessTTL`) |
| Akun aktif: nama, email, NPM, hash sandi | `users`, `identities` | Selama akun aktif | Hak subjek: `POST /api/v1/me/erase` menganonimkan (`erased-<id>@erased.invalid`, nama "Pengguna terhapus", NPM dan sandi NULL) dan menghapus `identities`, `auth_codes`, `refresh_tokens` | `backend/internal/registration/pdp.go`; tes integrasi subtes "ekspor dan hapus akun" |
| Akun tidak aktif bertahun-tahun | `users` | Tidak dibatasi | **Belum** | Usulan: pengendali menetapkan batas (mis. 2 tahun tanpa login), dengan email pemberitahuan 30 hari sebelum anonimisasi |
| Riwayat persetujuan | `consents` (append-only; penarikan = baris baru `granted=false`) | Selama baris `users` ada (setelah hapus akun, baris tetap ada tetapi hanya terhubung ke ID yang sudah anonim) | Otomatis terhubung ke anonimisasi | Bukti persetujuan (Pasal 24) tetap bisa ditunjukkan tanpa mengungkap identitas |
| Pendaftaran | `registrations` | Selama akun aktif; saat hapus akun, `certificate_name` NULL dan pendaftaran yang masih menunggu bayar dibatalkan (`user_erased`) | Hak subjek | `registration/pdp.go` |
| Tiket | `tickets` | Selama pendaftaran ada; saat hapus akun kode tiket NULL, tiket di-void, versi naik | Hak subjek | `registration/pdp.go` |
| Pass di sistem absensi mitra | mitra `passes` (hash kode) | Sampai tiket di-void atau akun dihapus: core mengirim `PUT pass` berstatus `erased` dengan kode NULL (outbox `user.erased`, at-least-once) | Otomatis setelah hak subjek | `backend/internal/absensisync/absensisync.go`; tes `TestPutPassErasedSendsNullCodes` |
| Riwayat pindai dan pengiriman webhook mitra | mitra `scans`, `webhook_deliveries` | Tidak dibatasi (pseudonim: hanya `ticket_ref`, tanpa nama/email) | **Belum** | Usulan: hapus 90 hari setelah event selesai |
| Kehadiran | core `attendances`, `attendance_rejections` | Selama pendaftaran ada (bukti kepesertaan untuk sertifikat) | Terikat anonimisasi akun | ID saja, tanpa identitas langsung |
| Sertifikat (PDF) | `certificate_files` | Sampai akun dihapus | Hak subjek: berkas dihapus | `registration/pdp.go` |
| Metadata sertifikat | `certificates` | Permanen (nomor seri harus unik dan dapat dilacak); `recipient_name` NULL dan `erased_at` diisi saat akun dihapus, sehingga `/verify/{kode}` menampilkan "tidak tersedia" | Hak subjek | `registration/pdp.go`, `backend/internal/certificate/http.go` |
| Pembayaran | `payments` (tanpa nama/email), `payment_callbacks`, `ledger_entries` | Permanen sebagai catatan keuangan; tidak memuat identitas langsung | Tidak dihapus (catatan keuangan org) | Ledger dilindungi REVOKE UPDATE/DELETE dari role app |
| Notifikasi email | `email_log` (alamat dimasking + hash, tanpa isi email) | Tidak dibatasi | **Belum** | Usulan: hapus baris lebih dari 90 hari |
| Outbox event | `outbox` | Baris yang sudah terkirim dihapus setelah 7 hari | Otomatis (relay, tiap jam) | `backend/internal/outbox/relay.go` |
| Penanda idempotensi | `processed_messages`, `inbound_webhooks` (hanya ID) | Tidak dibatasi | **Belum** (tanpa PII) | Usulan: hapus lebih dari 30 hari |
| Jejak audit | `audit_log`, `audit_checkpoints` | **Permanen**, append-only (trigger menolak UPDATE, DELETE, TRUNCATE) | Tidak dihapus | Detail hanya berisi ID dan nama field; setelah hapus akun, `subject_user_id` menunjuk ke akun anonim. Alasan: integritas rantai tamper-evident dan akuntabilitas pemrosesan (Pasal 31) |
| Pesan antrean | RabbitMQ (`ticketing`, `absensi-sync`, `certificates`, `notifications`, retry, DLQ) | Sampai diproses; DLQ sampai di-requeue atau di-purge operator | Manual untuk DLQ | Payload hanya ID; email hanya dalam bentuk terenkripsi (`email_enc` untuk konfirmasi hapus akun) |
| Log kontainer | Docker json-file | Rotasi 10 MB x 3 berkas per service (lebih cepat terhapus bila trafik tinggi) | Otomatis | `docker-compose.yml` (`x-logging`); email dimasking, rahasia `[REDACTED]` |
| Backup basis data | Berkas `pg_dump` di luar repo | **14 hari** (cron contoh) | Manual + cron | [../ops/deploy.md bagian 6](../ops/deploy.md#6-backup-dan-restore-pg_dump). Data yang sudah dihapus subjek masih ada di backup sampai backup itu kedaluwarsa; restore wajib mengulang penghapusan ([../ops/runbook.md](../ops/runbook.md#backup-dan-restore)) |
| Peramban perangkat gerbang | localStorage (antrean pindai belum terkirim, berisi kode tiket), sessionStorage (kunci perangkat) | Antrean dihapus setelah terkirim; kunci perangkat hilang saat tab ditutup atau perangkat dicabut | Otomatis | `absensi/web/static/js/core.js` (`ScanQueue`), `app.js` |
| Log insiden dan bukti | Di luar repo | Usulan 2 tahun | Manual | [../ops/pdp-incident.md](../ops/pdp-incident.md) |
| Data demo | Semua tabel di atas (akun `is_demo`) | Sampai demo reset | Manual (`make demo-reset DEMO_MODE=true CONFIRM=1`) | Data sintetis; tidak tunduk pada jadwal di atas |

## 2. Data di prosesor

Retensi di pihak prosesor mengikuti kebijakan masing-masing dan berada di luar kendali teknis sistem ini. Rinciannya di [PROSESOR.md](PROSESOR.md).

| Prosesor | Data | Catatan retensi |
|---|---|---|
| Tripay | nama, email, nominal, metode, status transaksi | Mengikuti kebijakan privasi Tripay; tidak bisa dihapus dari sisi aplikasi |
| Google | identitas Google subjek yang memilih login Google | Mengikuti kebijakan Google; subjek dapat mencabut akses aplikasi dari akun Google-nya |
| SMTP `mail.dandi.biz.id` | alamat penerima dan isi email | Server milik operator; rotasi log dan kotak keluar diatur di server mail |
| Cloudflare | metadata koneksi dan isi lalu lintas yang melewati edge (TLS diterminasi di edge) | Mengikuti DPA Cloudflare |

## 3. Tindakan lanjutan

1. Pengendali menetapkan batas akun tidak aktif dan masa simpan log insiden (baris **Belum** di tabel 1).
2. Tambah job pembersihan untuk `email_log`, `processed_messages`, `inbound_webhooks`, serta `scans` dan `webhook_deliveries` di mitra, dengan audit jumlah baris yang dihapus.
3. Saat PP 33/2026 berlaku (16-01-2027) dan naskahnya ada di JDIH resmi, tinjau ulang seluruh angka retensi di dokumen ini.
