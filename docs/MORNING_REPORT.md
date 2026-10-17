# MORNING REPORT — Eventbemhim

> Laporan bergulir, diperbarui orkestrator di setiap milestone/gate. Pembaruan terakhir: **2026-10-17 08:03 WIB** (FINAL).

## Status

**Ringkasan:** prototipe tiga sistem (core, mitra absensi, Tripay sandbox) berjalan di `docker compose`, hanya port `127.0.0.1:3017` yang terbuka. Alur penuh **daftar → bayar (Tripay sandbox nyata) → tiket → scan QR → hadir → tutup event → sertifikat PDF → verifikasi publik** lulus otomatis lewat API (20/20) maupun UI (Playwright 20/20). Semua commit ada di `main` atas nama Anda, tanpa trailer atribusi.

| Gate | Target | Status |
|---|---|---|
| G1 04:55 | M0 hijau + push | TERCAPAI 04:48 |
| G2 06:30 | Irisan vertikal API + CLI | TERCAPAI 05:49, diverifikasi ulang 06:31 (20 PASS) |
| G3 07:30 | Feature freeze | TERCAPAI 07:30 (`91e3993`) |
| G4 08:30 | Dokumen final | TERCAPAI 07:40: PDF 19 halaman (2,71 MB), PPTX 15 slide (830 detik), semua pemeriksaan lulus |
| G5 08:50 | Tag `demo-ready` | TERCAPAI 07:46 (tag `demo-ready` di `42fb0f9`) |

| Definition of Done (`make dod`) | Status 07:44 (semua PASS) |
|---|---|
| D1 compose sehat, satu port 127.0.0.1:3017 | PASS |
| D2 endpoint publik 200, internal & /metrics 404 | PASS |
| D3a E2E lokal + semua templat email | PASS (vertical-slice 20/20, email-flows 16/16, 9 templat email) |
| D3b Tripay sandbox nyata + mailtest ≤2 email | PASS: transaksi Tripay sandbox nyata di tiap run e2e; mailtest 2 email ke admin (07:28 dan ±08:03; cek kotak masuk Anda) |
| D4 `make test` & `make e2e` + CI | PASS (335 tes lulus, CI `main` hijau, Playwright 20/20) |
| D5 keamanan | PASS (gitleaks 0, PII bersih, TestSecurity 10/10, 0 temuan high terbuka) |
| D6 dokumen | PASS: laporan 19 hlm + slide 15 final dari metrik nyata (399/399 uji lulus); berkas di `docs/laporan/final/` (tidak di-commit) |
| D7 atribusi + laporan pagi | PASS: semua commit atas nama Anda tanpa trailer, `main` terdorong |

Yang sudah dibangun:
- **Core (Go):**
  - auth: email + sandi dengan OTP, Google OIDC, refresh token rotasi + deteksi reuse;
  - multi-organisasi (BEM UNIPI, HIMA Teknologi Informasi);
  - event dan pendaftaran dengan kursi terkunci serta consent PDP;
  - pembayaran Tripay: state machine, callback HMAC, sweeper, rekonsiliasi, ledger, refund manual;
  - RabbitMQ dengan outbox, retry bertingkat, dan DLQ;
  - tiket QR dan kode pendek;
  - email SMTP dengan allowlist dan batas kirim;
  - SSE;
  - audit trail rantai HMAC (tamper-evident) dengan verifikasi;
  - sertifikat PDF dengan nomor seri dan QR verifikasi;
  - view 360, ekspor dan hapus data (UU PDP);
  - metrik dan panel integrasi.
- **Mitra absensi (Go, DB sendiri):**
  - pass berversi;
  - perangkat gerbang dengan enroll;
  - scan idempoten (VALID/DUPLIKAT/…);
  - webhook Standard Webhooks dengan retry 24 jam;
  - UI pemindai HP (kamera + input kode pendek, antrean offline).
- **Web (React):**
  - publik: beranda, event, verifikasi, privasi;
  - peserta: pendaftaran, checkout, tiket, sertifikat, aktivitas, profil + hak data;
  - panel panitia: dashboard, event, peserta + 360, gerbang, kehadiran, tutup event, dana & sponsor, refund, audit;
  - admin: pengguna, organisasi, integrasi/DLQ, verifikasi audit.
- **Dokumen:**
  - diagram draw.io (G2.1, G3.1–G3.4, G4.1, ERD);
  - laporan Bab I–V;
  - slide 15;
  - ADR, docs PDP (ROPA, DPIA, dll.), runbook, README.

## Cara menjalankan

```bash
cd ~/dev/eventbemhim
docker compose up -d --build        # stack sudah berjalan sejak semalam; perintah ini aman diulang
docker compose ps -a                # 8 service healthy, one-shot Exited (0)
open http://localhost:3017          # web; pemindai gerbang: http://localhost:3017/absensi/
make demo-accounts                  # daftar akun demo (sandi = DEMO_PASSWORD di .env, tidak dicetak)
make e2e                            # uji irisan vertikal + email + Playwright terhadap stack
make dod                            # tabel Definition of Done
```

Simulasi bayar lokal (callback bertanda tangan): `docker compose --profile tools run --rm -T tripaysim -reference <REFERENSI> -fetch -scenario paid` (butuh `TRIPAY_CALLBACK_VERIFY=off`, sudah diset di `.env` lokal).

Data demo di-reset bersih oleh orkestrator sesudah `make dod` final (±08:05, `make demo-reset` + self-check OK), jadi sisa event uji `e2e-*` sudah hilang. Catatan: reset menghapus `email_log`, sehingga `make dod` berikutnya menampilkan D3b BLOCKED-EXTERNAL (`mailtest:0`) sampai mailtest dijalankan lagi (`docker compose --profile tools run --rm mailtest` = 1 email uji ke admin). Selain itu, `make dod` menjalankan uji e2e yang membuat event `e2e-*` baru; jalankan `make demo-reset` sesudahnya bila ingin data bersih lagi. Email nyata semalam: 2 email mailtest ke admin (batas 2). Jadwal Event A dihitung relatif dari waktu reset dan berlangsung ±8 jam. Sebelum demo di kelas nanti, jalankan lagi `make demo-reset DEMO_MODE=true CONFIRM=1` agar jadwalnya segar. Perintah ini menghapus data demo, jadi hanya untuk mesin demo.

## Langkah manual

Rincian lengkap ada di `docs/ops/manual-steps.md`.

**Server dan jaringan**
1. **Server produksi (nginx existing):** ikuti `docs/ops/deploy.md`: clone repo privat, isi `.env`, lalu `docker compose up -d`. Alternatif demo dari Mac ini: Cloudflare Tunnel (`docs/ops/cloudflare.md`).
2. **Cloudflare:**
   - SSL Full (strict) + sertifikat origin;
   - izinkan IP callback Tripay (95.111.200.230, 2a04:3543:1000:2310:ac92:4cff:fe87:63f9) atau matikan Bot Fight Mode;
   - Cache Rule bypass `/api/*`;
   - Rocket Loader, Email Obfuscation, dan RUM dimatikan untuk host ini.
3. **nginx existing:** salin `docs/ops/nginx-existing.conf.example` (real IP Cloudflare, SSE, upstream `127.0.0.1:3017`).

**Integrasi pihak ketiga**

4. **Google Cloud Console:**
   - Authorized domain `dandi.biz.id`;
   - redirect URI `https://bemhim.dandi.biz.id/api/v1/auth/google/callback` dan `http://localhost:3017/api/v1/auth/google/callback`;
   - Publish;
   - lalu uji login Google live (belum bisa diuji otomatis semalam).
5. **Tripay:**
   - demo pembayaran di dashboard: Simulator → Transaksi → Ubah Status → Dibayar (Kirim Callback: Ya);
   - produksi: set `TRIPAY_CALLBACK_VERIFY=detail` + kredensial produksi.
6. **Email:**
   - SPF/DKIM untuk `mail.dandi.biz.id`;
   - setelah review, kosongkan `MAIL_SMTP_RECIPIENT_ALLOWLIST` dan `MAIL_SMTP_MAX_SENDS` di `.env`, karena saat ini email nyata hanya boleh ke admin dan maksimal 2.

**Laporan dan pengumpulan**

7. **Identitas laporan:** salin `docs/laporan/identitas.example.json` ke `identitas.local.json`, isi nama kelompok, nama dan NPM anggota, serta tanggal, lalu jalankan `make laporan slides`.
8. **Pengumpulan Minggu ke-9** (`docs/ops/pengumpulan.md`):
   - akses repo untuk dosen;
   - tag `v1.0-pengumpulan`;
   - PDF/PPTX lewat email.

**Keamanan dan tim**

9. **Rotasi kredensial** Tripay, Google client secret, dan sandi SMTP sebelum URL dibagikan ke peserta nyata, karena nilainya ada di transkrip chat.
10. **Tim:**
    - review hasil;
    - gladi (slide berisi pembagian pembicara usulan);
    - uji pemindai di 2 HP fisik (iPhone Safari + Android Chrome) lewat domain ber-HTTPS.

## Keputusan yang perlu Anda ambil

1. **Konsultasi ke dosen:**
   - Tripay vs anjuran Midtrans/Xendit (dijustifikasi di ADR-0002 dan Bab 3.3);
   - kebijakan penggunaan alat bantu AI;
   - kelompok 7 orang (aturan 4–5);
   - cara menghitung batas 20 halaman.
2. **Pernyataan AI di laporan:** sesuai keputusan Anda, tidak dicantumkan.
3. **Akses repo untuk dosen:** kolaborator di repo personal selalu mendapat akses tulis. Akses baca saja butuh organisasi GitHub.
4. **Kapan email ke semua peserta boleh aktif** (lihat Langkah manual nomor 6).
5. **Kapan menjalankan `make demo-reset`** lagi menjelang demo di kelas, agar jadwal Event A segar.

## Placeholder tersisa

- Nama kelompok masih **"Gate3 Integrators"**, dan NPM keenam anggota lain masih `[NPM]`. Diisi lewat `docs/laporan/identitas.local.json`, lalu render ulang.
- Tanggal pengumpulan `[[ISI]]` di cover laporan.
- Isian `[[ISI: …]]` lain di naskah laporan, bila ada; daftarnya dicetak `npm --prefix docs/tools run check:claims`.
- Login Google live: klaim di laporan berlabel "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi".

## BLOCKED / DEFERRED

| Item | Status | Alasan / tindak lanjut |
|---|---|---|
| Login Google live + email `google_linked` | BLOCKED-EXTERNAL | Butuh konfigurasi Google Console oleh Anda (Langkah manual 4); semua cabang sudah diuji dengan fake OIDC |
| Callback Tripay asli ke domain | BLOCKED-EXTERNAL | Origin `bemhim.dandi.biz.id` belum dikonfigurasi (Langkah manual 1–3); lokal memakai tripaysim bertanda tangan |
| Video demo | DEFERRED | Storyboard + naskah siap di `docs/demo/`; rekaman dibuat setelah dokumen final bila waktu cukup |
| Impor CSV Google Form | DEFERRED | SHOULD prioritas rendah; tidak dibutuhkan alur demo |
| Teks /privasi menyebut view 360 + pencatatan pembukaannya | DEFERRED | Butuh kenaikan versi pemberitahuan privasi (tabel `privacy_notices` + konfigurasi); dicatat di DPIA |
| Teks lisensi OFL font di THIRD_PARTY_NOTICES | DEFERRED | Lisensi sudah ada di folder aset font; salin teks lengkap nanti |
| Render Word | FALLBACK | Otomasi Word timeout semalam; PDF dirender lewat Chrome (format A4, TNR 12, spasi 1,5). Bisa dirender ulang dengan Word di pagi hari |
| Uji pemindai di HP fisik | MANUAL | Butuh perangkat sungguhan + HTTPS |

## Keamanan

Temuan review otomatis yang sudah diperbaiki:
- **SEC-ABS-DB:** absensi kini memakai role owner/app terpisah, tanpa superuser.
- **SEC-ABS-IP:** `X-Real-IP` hanya dipercaya dari gateway.
- **Lockout enroll:** batas global berubah menjadi tarpit, tidak lagi memblokir.
- **SEC-SEED-ADMIN (HIGH):** seed tidak lagi memverifikasi atau mempromosikan akun pra-ada.
- **URL SSE panel:** hanya menerima URL same-origin.

Hardening lain:
- CSP enforce ber-nonce;
- gateway memblokir endpoint internal dari publik;
- gitleaks bersih di seluruh riwayat.

Rincian ada di `docs/DECISIONS.md`.

## Otomasi semalam (untuk dibereskan)

- **Dead-man switch** `com.eventbemhim.resume` berlaku sampai 12:00. Matikan: `launchctl bootout gui/$(id -u)/com.eventbemhim.resume && rm ~/Library/LaunchAgents/com.eventbemhim.resume.plist`.
- **Deny `AskUserQuestion`/`EnterPlanMode`** di `.claude/settings.local.json` akan dihapus orkestrator saat DONE. Bila belum, hapus manual.
- **Watchdog cron** ada di sesi Claude Code ini dan hilang sendiri saat sesi ditutup. Hentikan loop lebih awal dengan `/goal clear`.
- Panduan lengkap: `docs/RESUME.md`.
