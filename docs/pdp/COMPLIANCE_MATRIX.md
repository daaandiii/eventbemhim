# Matriks kepatuhan UU 27/2022 → fitur dan bukti di kode

Matriks ini memetakan pasal kunci UU 27/2022 tentang Pelindungan Data Pribadi ke kontrol yang benar-benar ada di repo, lengkap dengan lokasi kode dan tes. Statusnya jujur: prototipe ini tidak mengklaim "patuh UU PDP"; yang diklaim hanya kontrol yang tercantum di bawah dengan buktinya.

Konteks hukum per 17-10-2026: UU 27/2022 berlaku sejak 17-10-2022 dengan masa penyesuaian sampai 17-10-2024 (Pasal 74). PP 33/2026 berlaku 16-01-2027 dan naskahnya belum ada di JDIH resmi, jadi matriks ini hanya merujuk pasal UU. Lembaga PDP belum terbentuk. Sumber naskah: JDIH BPK (https://peraturan.bpk.go.id/Details/229798/uu-no-27-tahun-2022).

Status: **Ada** = kontrol berjalan dan teruji; **Sebagian** = ada, dengan celah yang dicatat; **Proses** = dipenuhi lewat prosedur dokumen, bukan kode; **Belum** = celah terbuka.

Semua rute API di bawah berprefiks `/api/v1`.

## 1. Matriks

| Pasal | Kewajiban (ringkas) | Kontrol di EventBEMHIM | Bukti kode | Tes / bukti uji | Status |
|---|---|---|---|---|---|
| 4 | Data yang dapat dikombinasikan (mis. IP, nomor HP) adalah data pribadi | Nomor HP tidak dikumpulkan; IP di audit dipotong /24 (IPv4) dan /48 (IPv6) | `backend/migrations/00002_platform.sql` (`ip_trunc`), `backend/internal/audit` | Kolom `ip_trunc` diverifikasi rantai audit (`TestVerifyIntactChain`) | Ada |
| 5 | Hak mendapat informasi pemrosesan | Halaman `/privasi` ditautkan dari beranda dan `/login`: pengendali, data, tujuan, dasar, retensi, prosesor, hak | `web/src/pages/Privasi.tsx`, `web/src/copy/privasi.ts` | Rute `/privasi` 200 di stack compose; `web/src/pages/pages.test.tsx` ("privasi memuat daftar prosesor termasuk Cloudflare dan transfer lintas negara") | Ada |
| 6 | Hak melengkapi, memperbarui, memperbaiki | `PATCH /me` (nama, NPM); `PATCH /me/registrations/{id}` untuk nama di sertifikat sampai event ditutup | `backend/internal/auth/me.go` (`handlePatchMe`), `backend/internal/registration/registration.go` (`updateMine`) | Tes integrasi registrasi subtes "nama sertifikat" | Ada |
| 7, 13 | Hak akses, salinan, dan portabilitas | `GET /me/export`: JSON (akun, persetujuan, pendaftaran, pembayaran, sertifikat, seluruh riwayat audit subjek), `attachment`, `no-store`, diaudit `user.data_exported`; tombol "Unduh data saya" di Profil | `backend/internal/registration/pdp.go` (`export`) | Tes integrasi registrasi subtes "ekspor dan hapus akun" | Ada |
| 8 | Hak mengakhiri pemrosesan, menghapus, memusnahkan | `POST /me/erase` (lihat Pasal 42 sampai 45) | `backend/internal/registration/pdp.go` (`erase`) | Subtes "ekspor dan hapus akun" | Ada |
| 9 | Hak menarik persetujuan | `POST /me/consents/{purpose}/withdraw` menambah baris `granted=false` + audit `consent.withdrawn`; bagian Persetujuan di Profil | `backend/internal/auth/me.go` (`handleWithdrawConsent`) | `TestFoldConsents` (status persetujuan terbaru per tujuan) | Ada |
| 10 sampai 12 | Keberatan atas keputusan otomatis, penundaan/pembatasan, gugatan ganti rugi | Tidak ada keputusan otomatis berakibat hukum. Pembatasan pemrosesan (`me/restrict`) belum ada; permintaan diterima lewat kontak PDP dan ditangani manual | `/privasi` menyebut kanal kontak | - | Sebagian |
| 20 | Dasar pemrosesan yang sah | Persetujuan (akun, promosi) dan pelaksanaan pendaftaran yang diminta subjek; kepentingan sah untuk keamanan dan audit. Dipetakan per kegiatan di [ROPA.md](ROPA.md) | `web/src/copy/privasi.ts` (bagian tujuan) | Review dokumen | Ada |
| 21 | Isi pemberitahuan saat meminta persetujuan | Pemberitahuan berversi (`privacy_notices.version` + sha256 teks); checkbox menyebut data, tujuan, versi, dan tanggal | `backend/migrations/00010_identity.sql`, `backend/cmd/seed` (versi 1.0), `web/src/config.ts`, `web/src/copy/id.ts` (`consent.body`, `consent.required`) | Seed menulis versi 1.0 dengan sha256; registrasi menolak versi usang (`NOTICE_OUTDATED`) | Ada |
| 22 | Persetujuan tertulis atau terekam, Bahasa Indonesia, terpisah | Checkbox wajib, tidak tercentang, terpisah dari S&K, berbahasa Indonesia; persetujuan promosi opsional dan terpisah | `backend/internal/auth/password_flow.go` (`privacy_notice_version`, `promotion_consent`), `backend/internal/registration/registration.go`, `web/src/copy/id.ts` (`consent.required`, `consent.age`, `consent.promo`) | Registrasi akun ditolak tanpa versi pemberitahuan yang dikenal | Ada |
| 24 | Pengendali wajib dapat menunjukkan bukti persetujuan | Tabel `consents` append-only (penarikan = baris baru), terhubung ke `privacy_notices` dengan sha256 teks; tetap ada setelah akun dianonimkan | `backend/migrations/00010_identity.sql` | `TestFoldConsents` | Ada |
| 25 | Pemrosesan data anak | `allow_minors` default `false`; peserta wajib mengonfirmasi usia dewasa atau sudah menikah (`adult_confirmed_at`) | `backend/migrations/00020_events_registrations.sql`, `registration.go` | Subtes "validasi daftar" | Ada (berbasis pernyataan, tanpa verifikasi usia) |
| 27, 28 | Tujuan terbatas, spesifik, sah, transparan | Data wajib hanya nama dan email; NPM hanya bila event mewajibkan; tidak mengumpulkan agama, kesehatan, foto, tanggal lahir; ke Tripay hanya nama + email; ke mitra hanya referensi tiket | `backend/internal/payment/provider.go`, `backend/internal/absensiclient` | `TestPutPassErasedSendsNullCodes`; review skema | Ada |
| 30 | Perbaikan data paling lambat 3 x 24 jam | Perbaikan mandiri seketika (`PATCH /me`); nama sertifikat setelah event ditutup belum punya alur permohonan (`dsr_requests` belum ada) | `me.go`, `registration.go` | - | Sebagian |
| 31 | Rekaman kegiatan pemrosesan | [ROPA.md](ROPA.md) + jejak audit per tindakan (aktor, aksi, entitas, subjek) | `backend/internal/audit`, `backend/internal/db` | `TestAuditChainConcurrentTwoPools`, `TestAuditTruncatedTailAndRollback` | Ada |
| 32 | Akses dan salinan paling lambat 3 x 24 jam | Ekspor mandiri seketika (Pasal 7) | `pdp.go` | Subtes "ekspor dan hapus akun" | Ada |
| 34 | Penilaian dampak untuk pemrosesan berisiko tinggi (antara lain penggabungan data) | [DPIA.md](DPIA.md) untuk view 360; pembukaan view 360 diaudit; email dan NPM dimasking | `backend/internal/registration/panel.go` | Subtes "panel peserta, 360, dashboard" (audit tepat satu baris, org lain 404); `TestMasking` | Ada (persetujuan pengendali belum diisi) |
| 35 sampai 39 | Keamanan, kerahasiaan, pengawasan, pencegahan akses tidak sah | argon2id; OTP ber-HMAC; JWT 15 menit; refresh token rotasi + deteksi reuse; `CrossOriginProtection`; otorisasi org di DB (404 lintas org); role DB least-privilege; rahasia per service; kontainer `read_only` + `cap_drop: ALL`; satu port loopback; rate limit gateway; audit tamper-evident; CI govulncheck, `npm audit`, gitleaks | `backend/internal/authn`, `backend/internal/auth`, `docker-compose.yml`, `gateway/templates/default.conf.template`, `.github/workflows/ci.yml` | `TestAuthzMatrixAdminAndOrg`, `TestSecretNeverLeaks`, `TestMaskPayload`, irisan vertikal 20/20 | Ada |
| 40 | Penarikan persetujuan diproses paling lambat 3 x 24 jam | Penarikan seketika lewat API (Pasal 9) | `me.go` | `TestFoldConsents` | Ada |
| 42 sampai 45 | Mengakhiri pemrosesan, menghapus, memusnahkan; notifikasi ke subjek | `POST /me/erase`: konfirmasi `HAPUS` + re-auth (sandi atau login < 5 menit; gagal diaudit); dalam satu transaksi: pendaftaran menunggu bayar dibatalkan, kode tiket NULL + void, `certificate_files` dihapus, `recipient_name` NULL, token dan identitas dihapus, `users` dianonimkan; outbox `user.erased` → pass mitra di-tombstone (`PUT pass erased`) dan email konfirmasi terenkripsi; `/verify` menampilkan "tidak tersedia"; ledger dan audit utuh tanpa PII. Akun belum terverifikasi dihapus otomatis setelah 7 hari | `pdp.go`, `backend/internal/absensisync`, `backend/internal/notify`, `backend/internal/auth/cleanup.go` | Subtes "ekspor dan hapus akun"; `TestErasedEmailRoundTrip`; `TestPutPassErasedSendsNullCodes`; `TestCleanupUnverified` | Ada (lihat catatan 1) |
| 46 | Notifikasi kegagalan pelindungan paling lambat 3 x 24 jam | [../ops/pdp-incident.md](../ops/pdp-incident.md): linimasa, playbook penahanan, templat ke subjek, lembaga, publik; sumber deteksi (audit verify, kegagalan tanda tangan, gitleaks) | `GET /admin/audit/verify` (`backend/internal/auditapi`) | Prosedur dokumen; tabel `pdp_incidents` belum ada | Proses |
| 51, 52 | Prosesor bertindak atas perintah pengendali | [PROSESOR.md](PROSESOR.md): data per prosesor dan kontrol teknis; perjanjian pemrosesan khusus belum ada | `provider.go`, `absensiclient`, `mailer` | Review dokumen | Sebagian |
| 56 | Transfer ke luar wilayah hukum Indonesia | Google dan Cloudflare diungkapkan di `/privasi` dan [PROSESOR.md](PROSESOR.md) beserta jenjang pemenuhannya (kesetaraan, pelindungan mengikat seperti DPA Cloudflare, atau persetujuan) | `web/src/copy/privasi.ts` | Review dokumen | Sebagian (lokasi VPS belum diketahui) |
| 57, 65 sampai 70 | Sanksi administratif (hingga 2% pendapatan tahunan) dan pidana | Tidak ada kontrol khusus; menjadi alasan seluruh kontrol di atas | - | - | Tidak berlaku sebagai fitur |

## 2. Catatan

1. **Urutan hapus akun.** PLAN §8.4 menulis "mitra diperintah lebih dulu". Implementasi menganonimkan core dan menulis outbox `user.erased` dalam **satu transaksi**, lalu tombstone pass mitra dikirim asinkron oleh worker (at-least-once, dengan retry dan DLQ). Akibatnya ada jeda singkat ketika mitra masih menyimpan hash kode tiket, tetapi tiket di core sudah void dan kodenya NULL, sehingga webhook pemindaian untuk tiket itu ditolak core dengan alasan `TICKET_VOID` (`backend/internal/webhooks/absensi.go`). Pilihan ini menjamin penghapusan di core tidak pernah gagal karena mitra sedang mati.
2. **Halaman `/privasi` menyebut nomor HP "hanya bila metode pembayaran mewajibkan".** Kode saat ini tidak pernah mengirim atau menyimpan nomor HP, jadi pemberitahuan lebih luas daripada praktik. Ini aman bagi subjek; bila kelak ada kanal yang mewajibkan HP, kodenya perlu ditambah tanpa mengubah pemberitahuan.
3. **Bukti tes.** Tes integrasi (tag `integration`) dijalankan dengan Docker: `cd backend && go test -tags integration ./internal/registration/... ./internal/auth/... ./internal/db/...`. Tes unit (`TestFoldConsents`, `TestMasking`, `TestMaskPayload`, `TestSecretNeverLeaks`, `TestVerifyIntactChain`, `TestErasedEmailRoundTrip`, `TestPutPassErasedSendsNullCodes`) berjalan dengan `make test-go`.
4. **Fitur SHOULD yang belum ada:** `me/restrict`, `dsr_requests` (tenggat 72 jam di panel), `pdp_incidents`. Ketiganya dipenuhi lewat prosedur manual sampai diimplementasikan.

## 3. Ringkasan untuk laporan (Bab 3.5)

| Kelompok kewajiban | Pasal | Status |
|---|---|---|
| Transparansi dan persetujuan | 5, 20 sampai 22, 24, 25 | Ada |
| Hak subjek (akses, perbaikan, hapus, tarik persetujuan) | 6 sampai 9, 13, 30, 32, 40, 42 sampai 45 | Ada; pembatasan pemrosesan (11) dan permohonan perbaikan setelah event ditutup masih manual |
| Minimisasi dan pembatasan tujuan | 4, 27, 28 | Ada |
| Akuntabilitas dan keamanan | 31, 34 sampai 39 | Ada |
| Insiden | 46 | Proses dokumen |
| Prosesor dan transfer | 51, 52, 56 | Sebagian (perjanjian dan lokasi server belum lengkap) |
