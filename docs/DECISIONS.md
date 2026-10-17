# DECISIONS — Eventbemhim

Keputusan yang diambil selama eksekusi (keputusan besar ada di docs/PLAN.md §2 dan ADR di docs/adr/).

## M0a — hasil gerbang pra-tidur (2026-10-17 04:10–04:30 WIB)

| Cek | Hasil | Catatan |
|---|---|---|
| Mode izin bypass | PASS | Write/Edit/Bash tanpa prompt; deny `docker volume prune` ditolak |
| `.env` + backup | PASS | ditulis dari jawaban asli di transkrip; 6 kredensial konsisten (1 nilai per kunci); mode 600 |
| Tripay sandbox `payment-channel` | PASS | 21 kanal, semua aktif |
| Tripay `transaction/create` (FALLBACK) | PASS | PERMATAVA Rp10.000 → ref `DEV-T38300411992NQGRU`, UNPAID; `customer_email @example.com` diterima |
| Tripay `transaction/detail` | PASS | status UNPAID, `paid_at` null |
| SMTP AUTH | PASS | 465 SSL dan 587 STARTTLS keduanya berhasil (tanpa kirim email) |
| Google discovery + format client_id | PASS | issuer `https://accounts.google.com` |
| Docker | PASS | Engine 29.8.2, VM 16,7 GB / 10 CPU |
| Git/GitHub | PASS | repo privat & kosong; gh scope repo+workflow; hooks via `core.hooksPath` |
| gitleaks | PASS | 8.30.1 |
| draw.io CLI | PASS | 32.4.1 |
| Toolchain Go 1.27.2 | PASS | diunduh via GOTOOLCHAIN |
| ffmpeg Playwright rev 1013 | PASS | |
| Word otomasi (FALLBACK) | FALLBACK | 2× AppleEvent timeout (-1712), kemungkinan Word tertahan dialog; render PDF dialihkan (lihat di bawah) |
| Overhead hook | dilewati | tidak bisa diukur akurat dari dalam perintah; tidak terlihat lambat |

## Temuan keamanan yang dilacak

- **SEC-ABS-DB (MEDIUM, review otomatis 04:5x):** service `absensi` memakai kredensial superuser `absensi-db`. Rencana perbaikan (setelah B1 selesai, paling lambat M9): one-shot `absensi-db-init` membuat role `absensi_owner` (NOSUPERUSER, pemilik DB) dan `absensi_app` (LOGIN; SELECT/INSERT/UPDATE); biner absensi memakai `ABSENSI_MIGRATE_DATABASE_URL` (owner) untuk migrasi dan `ABSENSI_DATABASE_URL` (app, `ABSENSI_DB_APP_PASSWORD`) untuk runtime; kredensial superuser hanya di `absensi-db` dan one-shot init. Status: **FIXED 05:33** (deploy/absensi-db-init.sh, ABSENSI_MIGRATE_DATABASE_URL, ABSENSI_DB_OWNER_PASSWORD; diverifikasi live: init Exited(0), absensi healthy dengan role app).
- **SEC-ABS-IP (MEDIUM, review otomatis 05:1x):** `absensi/internal/httpapi` memakai `X-Real-IP` dari klien mana pun sebagai kunci rate limit (enroll gagal). Tidak bisa dieksploitasi dari internet (gateway menimpa header, port absensi tidak dipublish), tetapi service internal di jaringan `partner` bisa memalsukannya. Perbaikan (bersama SEC-ABS-DB, setelah B1 selesai): percayai `X-Real-IP` hanya bila `RemoteAddr` ∈ `EDGE_SUBNET` (sama seperti backend), dan tambah batas global percobaan enroll gagal (mis. 30/mnt) selain per-IP. Status: **FIXED 05:33**, direvisi 05:40: clientIP(r, trusted); penghitung global 30/mnt TIDAK memblokir (review lanjutan: unauthenticated lockout) — hanya tarpit 1 dtk pada respons gagal + log peringatan; batas per-IP 10/mnt tetap. Kode enroll 8 char Crockford (~10^12) + TTL 15 mnt membuat tebakan tidak praktis.

- **SEC-SEED-ADMIN (HIGH, review otomatis 05:5x):** `backend/cmd/seed` meng-upsert akun ADMIN_EMAILS dengan `ON CONFLICT (email) DO UPDATE` yang memverifikasi email dan mempertahankan `password_hash` baris lama. Bila penyerang mendaftar lebih dulu dengan email admin (belum terverifikasi), seed menjadikannya admin efektif dengan sandi penyerang (account pre-hijacking). Perbaikan wajib (setelah A3 selesai, sebelum G5): seed hanya memperbarui baris `created_via = 'seed'`; baris non-seed yang belum terverifikasi TIDAK diverifikasi/dipromosikan, seed gagal dengan pesan jelas agar operator membereskan manual; baris non-seed terverifikasi dibiarkan (admin efektif dari ADMIN_EMAILS + verified); aturan sama untuk `org_members`. Tambah tes. Status: **FIXED 05:56** (upsert `WHERE users.created_via = 'seed'`; akun non-seed belum terverifikasi dilewati, admin konflik -> seed exit galat; tes integrasi TestSeedDoesNotHijackPreRegisteredAdmin PASS).

## Keputusan teknis

- **Kanal pembayaran mengikuti dasbor Tripay (permintaan user, 17-10-2026):** `PAYMENT_CHANNELS_ALLOWLIST=*` menampilkan semua kanal yang aktif di Tripay (enable/disable di dasbor berlaku ≤5 menit karena cache kanal), kecuali kanal yang wajib nomor HP (OVO) karena aplikasi belum meminta nomor HP; urutan QRIS, virtual account, e-wallet, gerai ritel. Kosong tetap memakai 7 kanal bawaan; daftar kode tetap membatasi ke kanal itu saja. Diterapkan di produksi.
- **Biaya Tripay ditanggung pelanggan** pada konfigurasi merchant sandbox T38300: respons create `amount` = harga + `fee_customer` (contoh 10.000 + 4.250 = 14.250; `fee_merchant` = 0). UI wajib menampilkan "Total bayar" = `amount` respons; ledger mencatat `ticket_income` = harga tiket, biaya pelanggan tidak menjadi pemasukan panitia. Cek nominal callback: `total_amount − fee_customer == harga tiket`.
- **`--effort` CLI** hanya menerima low|medium|high|xhigh|max (bukan "ultracode"); sesi headless dead-man switch memakai `--effort max` dan meminta workflow secara eksplisit di prompt.
- **Biner `claude`** adalah symlink berversi (auto-update ke 2.1.302 pukul 04:10; sesi berjalan tetap 2.1.301). Deteksi sesi hidup memakai PID + lstart, bukan `pgrep -x`.
- **Render PDF laporan**: karena otomasi Word timeout, PDF final dirender lewat Chrome/Playwright (channel chrome) dari HTML ber-CSS cetak A4 (margin 4/3/3/3 cm, Times New Roman 12, spasi 1,5) yang isinya sama dengan DOCX (docx-js). DOCX tetap dihasilkan sebagai sumber editable. Bila pagi hari Word sudah bisa diotomasi, `make laporan WORD=1` boleh dipakai untuk render ulang. Jumlah halaman dicek pada PDF final.
- **Disk** 13 GiB bebas saat T0 (snapshot TM bertambah ke 11). Tidak ada yang dihapus (keputusan user); disk-guard aktif.

## Keputusan user siap produksi (2026-10-17 ±11:55 WIB)

- **Kebijakan refund: tiket tidak dapat di-refund** atas permintaan peserta. Tidak ada pembatalan oleh peserta untuk registrasi lunas (BL-76 dibatalkan) dan tidak ada formulir rekening peserta. Default orkestrator yang dicatat ke user: tiga pengecualian tetap dicatat sistem untuk diputuskan manual oleh panitia (dikembalikan di luar sistem atau tidak dikembalikan, dengan alasan, diaudit): pembayaran ganda, pembayaran terlambat saat kuota penuh, dan event dibatalkan penyelenggara. Alasannya, Tripay tidak punya API refund, kasus itu bukan kesalahan peserta, dan klausula baku yang menolak pengembalian uang dibatasi UU 8/1999 Pasal 18. Checkout akan meminta persetujuan "tiket tidak dapat di-refund" (dicatat di consents, purpose terms).
- **Cloudflare tetap SSL Flexible.** Risiko diterima user: lalu lintas Cloudflare → origin tidak terenkripsi. Konsekuensi teknis: origin/gateway tidak boleh me-redirect http→https atau bergantung pada `X-Forwarded-Proto=https` (risiko redirect loop); flag Secure cookie tetap dari skema `PUBLIC_BASE_URL`.
- **Rotasi kredensial dikerjakan user sendiri** (BL-20).
- **Tanpa tujuan backup di luar host**: backup terenkripsi lokal di server dengan retensi; tujuan remote opsional.
- **URL belum dibagikan ke peserta.** Pembukaan email untuk semua penerima dan `DEMO_MODE=false` di server menunggu konfirmasi user.
- **Tugas kuliah tetap wajib tuntas**, termasuk laporan, slide, demo, dan cara pengumpulannya (`docs/ops/pengumpulan.md`). Dokumen dirender ulang setelah fitur siap produksi masuk.

## Hasil konsultasi dosen (user, 2026-10-17 sore)

- Dosen menyetujui semua penyesuaian ("menyesuaikan saja"): Tripay sebagai pengganti anjuran Midtrans/Xendit, kelompok 7 orang, cara hitung batas 20 halaman, dan kebijakan AI. Laporan dan ADR cukup menyebut penyesuaian ini tanpa butir "menunggu konsultasi".
- Wawancara panitia tidak diwajibkan ketentuan dosen (Bab 2 hanya meminta analisis current state dan pain points). Placeholder wawancara dihapus; Bab 2 memakai uraian studi kasus pada dokumen tugas, dengan langkah yang tidak disebut dokumen ditandai "asumsi".

## Identitas laporan dan privasi (user, 2026-10-17 malam)

- Tanpa nama kelompok: cover menulis "Kelompok 3", nama berkas `Tugas_Kelompok3.pdf/.pptx` (identitas `kelompok.nama` = "").
- Tanggal pengumpulan belum pasti (setelah UTS): cover memakai "Oktober 2026"; render ulang bila tanggal pasti diketahui.
- Data tujuh anggota + NPM lengkap di `docs/laporan/identitas.local.json` (gitignored).
- Pemberitahuan privasi: pengendali tetap "Panitia penyelenggara (contoh: BEM UNIPI / HIMA Teknologi Informasi)" seperti versi saat ini (pilihan a); BL-12 hanya memperbarui sisi faktual bila perlu.

## Go-live produksi (user, 2026-10-17 18:15 WIB)

- User mengizinkan mode produksi. Server: DEMO_MODE=false, TRIPAY_BASE_URL produksi (kredensial produksi diisi user), MAIL_SMTP_RECIPIENT_ALLOWLIST=*, MAIL_SMTP_MAX_SENDS=0, TRIPAY_CALLBACK_VERIFY=detail. Cadangan .env sebelum perubahan: ~/eventbemhim-backups/env.pra-produksi-*.
- Tripay produksi menolak IP server (Unauthorized IP 160.191.232.187): user perlu menambahkan IP ini di whitelist dasbor Tripay sebelum transaksi bisa dibuat.
- Cloudflare: callback POST terbukti sampai ke aplikasi (401 dari aplikasi, bukan challenge Cloudflare).
- Video demo diunggah user ke YouTube (unlisted).
- CERT_OFFICIAL masih false (sertifikat ber-watermark SPESIMEN) sampai user memutuskan.
