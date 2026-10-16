# Rekaman kegiatan pemrosesan data pribadi (ROPA)

Rekaman ini memenuhi kewajiban pengendali untuk merekam seluruh kegiatan pemrosesan data pribadi (Pasal 31 UU 27/2022). Isinya diturunkan dari kode dan skema yang benar-benar berjalan (bukan rencana), per 17-10-2026. Bila kode berubah, perbarui baris yang terdampak.

| Atribut | Nilai |
|---|---|
| Sistem | EventBEMHIM: pendaftaran, pembayaran, tiket, absensi QR, sertifikat event BEM/HIMA |
| Pengendali | `PDP_CONTROLLER_NAME` (ditampilkan di `/privasi`); kontak `PDP_CONTACT_EMAIL` |
| Penyelenggara contoh | Organisasi BEM/HIMA yang memakai sistem (di data demo: BEM UNIPI, HIMA Teknologi Informasi) |
| Operator prototipe | Kelompok 3 MK Arsitektur dan Integrasi Sistem (mengoperasikan server dan basis data) |
| Status data | Prototipe dengan data demo sintetis (`@example.com`). Saat dipakai peserta nyata, rekaman ini berlaku penuh |
| Dokumen terkait | [RETENSI.md](RETENSI.md), [PROSESOR.md](PROSESOR.md), [DPIA.md](DPIA.md), [COMPLIANCE_MATRIX.md](COMPLIANCE_MATRIX.md), [../ops/pdp-incident.md](../ops/pdp-incident.md) |

## Kategori subjek dan data

| Subjek | Data yang diproses | Tidak dikumpulkan |
|---|---|---|
| Peserta | Nama lengkap, email, NPM (hanya bila event mewajibkan), nama di sertifikat, konfirmasi usia dewasa, status pendaftaran, status pembayaran, tiket, kehadiran, sertifikat, riwayat persetujuan, jejak audit | Agama, kesehatan, foto, tanggal lahir, alamat, nomor HP, data kartu/rekening |
| Panitia | Nama, email, keanggotaan organisasi, tindakan di panel (audit) | Sama seperti di atas |
| Admin | Nama, email (terdaftar di `ADMIN_EMAILS`), tindakan admin (audit) | Sama seperti di atas |
| Petugas gerbang | Tidak ada identitas pribadi; perangkat dikenali lewat label perangkat dan kunci perangkat (hash) | Nama petugas, lokasi |

Nomor HP tidak dikumpulkan sama sekali: permintaan ke Tripay hanya membawa nama dan email. Alamat IP disimpan terpotong di audit (/24 untuk IPv4, /48 untuk IPv6) karena IP termasuk data yang dapat dikombinasikan untuk mengidentifikasi (Pasal 4).

## Daftar kegiatan pemrosesan

Dasar pemrosesan merujuk Pasal 20 UU 27/2022: **P** = persetujuan subjek, **K** = pemenuhan perjanjian atau permintaan subjek (pendaftaran event yang ia minta), **H** = kewajiban hukum, **S** = kepentingan sah (keamanan dan integritas sistem).

| ID | Kegiatan | Tujuan | Dasar | Data | Lokasi simpan (tabel) | Penerima | Bukti kode |
|---|---|---|---|---|---|---|---|
| R1 | Registrasi dan login email + sandi | Membuat dan mengamankan akun | P, K | nama, email, hash sandi (argon2id), status verifikasi, penghitung gagal login | `users`, `auth_codes` (OTP ber-HMAC), `refresh_tokens` | SMTP (email OTP) | `backend/internal/auth/password_flow.go`, `session.go` |
| R2 | Login Google (OIDC) | Masuk tanpa sandi bila subjek memilihnya | P, K | `sub` Google, email, nama; klaim foto **tidak** disimpan | `identities`, `users` | Google (prosesor, luar negeri) | `backend/internal/auth/google.go` |
| R3 | Pemberitahuan privasi dan persetujuan | Bukti persetujuan per versi pemberitahuan | P | tujuan (`privacy_notice`, `promotion`), granted, versi pemberitahuan, waktu, event | `consents` (append-only), `privacy_notices` (versi + sha256) | Tidak ada | `backend/internal/auth/password_flow.go`, `backend/internal/registration/registration.go` |
| R4 | Pendaftaran event | Mengelola kepesertaan dan kuota | K | status pendaftaran, nama di sertifikat, NPM (bila `requires_npm`), konfirmasi dewasa | `registrations`, `users.npm`, `users.adult_confirmed_at` | Panitia org pemilik event | `backend/internal/registration/registration.go` |
| R5 | Pembayaran | Menagih biaya event lewat payment gateway | K | nama + email (dikirim ke Tripay, tidak disimpan ulang di `payments`), metode, nominal, status, instruksi bayar | `payments`, `payment_callbacks` (isi callback bertanda tangan valid), `ledger_entries` (tanpa PII) | Tripay (prosesor) | `backend/internal/payment/attempt.go`, `provider.go`, `handlers.go` |
| R6 | Tiket dan pass mitra | Menerbitkan tiket QR dan mendaftarkannya ke sistem absensi | K | kode tiket (rahasia, tidak di-log), referensi tiket dan event | `tickets`; di mitra: `passes` (hash kode, tanpa nama/email) | Sistem absensi mitra | `backend/internal/ticketing`, `backend/internal/absensisync`, `backend/internal/absensiclient` |
| R7 | Pemindaian dan kehadiran | Mencatat kehadiran di gerbang | K | referensi tiket, waktu pindai, hasil, perangkat | mitra: `scans`, `devices`, `webhook_deliveries`; core: `attendances`, `attendance_rejections` | Panitia org pemilik event | `absensi/internal/service`, `backend/internal/webhooks/absensi.go`, `backend/internal/attendance` |
| R8 | Sertifikat dan verifikasi publik | Menerbitkan sertifikat PDF dan memungkinkan pihak ketiga memeriksa keasliannya | K | nama penerima, judul event, nomor seri, kode verifikasi | `certificates`, `certificate_files` (PDF) | Publik yang memegang kode verifikasi (`/verify/{kode}` menampilkan nama dan event) | `backend/internal/certificate` |
| R9 | Notifikasi email | OTP, konfirmasi pendaftaran, tiket, sertifikat, pemberitahuan keamanan | K, S | alamat email, isi email sesuai templat | `email_log` (alamat dimasking + hash, tanpa isi) | SMTP `mail.dandi.biz.id` (prosesor) | `backend/internal/mailer`, `backend/internal/notify` |
| R10 | Panel panitia dan view 360 | Membantu panitia menangani masalah peserta event miliknya | K, S | gabungan pendaftaran, pembayaran, tiket, kehadiran, sertifikat, timeline audit; email dan NPM dimasking | dihitung per permintaan dari tabel di atas (tidak disimpan terpisah); pembukaan diaudit `participant360.viewed` | Anggota org pemilik event; admin (diaudit) | `backend/internal/registration/panel.go`; penilaian dampak di [DPIA.md](DPIA.md) |
| R11 | Jejak audit dan keamanan | Akuntabilitas, deteksi penyalahgunaan, bukti pemrosesan untuk subjek | S, H | aktor, aksi, ID entitas, `subject_user_id`, org/event, `ip_trunc`, detail berupa ID dan nama field saja | `audit_log`, `audit_checkpoints`, `audit_head` | Admin; subjek (via ekspor dan `/me/activity`) | `backend/internal/audit`, `backend/internal/db` |
| R12 | Pemenuhan hak subjek | Akses, salinan, perbaikan, hapus, tarik persetujuan | H, K | seluruh data subjek di core | sama dengan R1 sampai R11 | Subjek sendiri | `backend/internal/registration/pdp.go`, `backend/internal/auth/me.go` |
| R13 | Operasional | Log kontainer, backup basis data, edge proxy | S | log aplikasi (PII dimasking), dump DB lengkap, metadata koneksi di edge | Docker json-file (10 MB x 3 per service), berkas `pg_dump` di luar repo, Cloudflare | Cloudflare (prosesor, luar negeri); penyedia VPS (bila dipakai) | `docker-compose.yml`, [../ops/deploy.md](../ops/deploy.md) |
| R14 | Data demo | Demonstrasi dan pengujian | Tidak memproses data pribadi nyata | akun dan event sintetis | sama dengan di atas, akun `is_demo` | Tidak ada | `backend/cmd/seed` |

## Minimisasi yang ditegakkan kode

- Ke Tripay hanya `customer_name` (dipotong 100 karakter) dan `customer_email`; field `customer_phone` tidak pernah diisi.
- Ke sistem absensi mitra hanya `ticket_ref`, kode tiket, dan `event_ref`. Mitra menyimpan **hash** kode, bukan kodenya.
- Body callback yang tanda tangannya tidak valid tidak disimpan isinya (hanya sha256 dan penghitung).
- Log memasking alamat email (`b***@domain`), rahasia konfigurasi tercetak sebagai `[REDACTED]`, dan kode tiket, kunci perangkat, serta token tidak pernah di-log atau ditaruh di query URL.
- Payload DLQ yang ditampilkan di panel admin hanya memuat field `*_id` bernilai UUID.
- UI pemindai tidak menyimpan gambar kamera. Yang tersimpan di peramban perangkat gerbang hanya antrean pindai yang belum terkirim (localStorage) dan kunci perangkat (sessionStorage).
- Event secara default tidak menerima peserta di bawah umur (`allow_minors = false`); peserta wajib mencentang konfirmasi usia dewasa.

## Riwayat perubahan

| Tanggal | Perubahan |
|---|---|
| 17-10-2026 | Versi awal dari kode Gelombang 1 (irisan vertikal lulus) |
