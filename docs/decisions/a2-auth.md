# A2-auth: identitas dan akses (keputusan default)

Ditulis oleh agen A2-auth. Wilayah: `backend/internal/{auth,org,admin}`. Sumber: PLAN.md §8.1, §6, plan-delta §8, api/openapi.yaml.

## Wiring

- `auth.Register(r, d)` membaca `AUTH_CODE_KEY`, `OAUTH_COOKIE_KEY`, `GOOGLE_CLIENT_ID/SECRET`, `GOOGLE_ISSUER` lewat `auth.ConfigFromEnv(d.Cfg, os.Getenv)`. Bila DB/JWT/AUTH_CODE_KEY belum ada, semua rute tetap didaftarkan dengan policy yang benar tetapi menjawab 503 (fail-closed, tes router cmd/api tetap jalan).
- Login Google aktif hanya bila client id, secret, dan OAUTH_COOKIE_KEY (>= 32 byte) terisi; selain itu `/auth/google/*` menjawab 503.
- `auth.Hooks(d)` mengembalikan `(PrincipalLoader, OrgMembership)`. `cmd/api/main.go` (wilayah A1b) BELUM diubah: `authHooks` harus `return auth.Hooks(d)`.
- Pola rute memakai `{orgID}` (nama param `authn.OrgParam`), bukan `{orgId}` seperti di OpenAPI; tidak terlihat oleh klien.

## Kebijakan

- Admin efektif = email di ADMIN_EMAILS dan terverifikasi, dievaluasi per request. Kolom `users.role` diabaikan untuk otorisasi; `role` di respons adalah peran efektif.
- PrincipalLoader menolak (401) user yang tidak ada, sudah dihapus, belum terverifikasi, atau tv tidak cocok. Akun seed WAJIB punya `email_verified_at`.
- Admin efektif yang bukan anggota boleh mengakses rute OrgMember untuk org yang ada; setiap akses dicatat `admin.cross_org_access` (audit gagal = 503). Org tidak ada = 404.
- Register selalu 202. Validasi isian tetap 422 (email/sandi/nama/NPM, `adult_confirmed` wajib true, `privacy_notice_version` wajib ada di `privacy_notices`). Hash argon2 selalu dihitung agar waktu respons setara. Consent privacy_notice (+ promotion bila dicentang) dicatat saat register.
- OTP: kode baru menonaktifkan kode lama untuk purpose yang sama. Batas kirim 3 per jam per akun per purpose (register ikut dihitung). Melebihi batas tetap 202 (diam) + audit `auth.otp.throttled`. Percobaan ke-5 yang salah mengunci kode (429 CODE_LOCKED).
- verify-email untuk email tidak dikenal atau sudah terverifikasi = 422 generik yang sama dengan kode salah.
- Reset sandi juga memverifikasi email (OTP membuktikan kepemilikan kotak surat), mengosongkan throttle, mencabut semua family, dan menaikkan tv. Akun Google tanpa sandi boleh memakai reset untuk membuat sandi.
- Login: akun tidak ada, tanpa sandi, atau dihapus mendapat 401 generik + DummyVerify. Throttle 10 gagal / 15 menit menjawab 429 (sandi benar pun ditolak selama jendela). Akun belum terverifikasi baru ditolak (403 EMAIL_NOT_VERIFIED) setelah sandi terbukti benar.
- Refresh token: umur 14 hari, bergeser saat rotasi. Token yang sudah dirotasi dipakai lagi dalam 20 dtk = refresh paralel: dibalas access token baru TANPA Set-Cookie (cookie pemenang tetap berlaku, tidak ada cabang family). Di luar 20 dtk = reuse: seluruh family dicabut + audit `auth.refresh.reuse_detected`. Rotasi normal tidak diaudit (terlalu sering), reuse/login/logout diaudit.
- Waktu kebijakan (OTP, throttle, refresh) memakai `deps.Clock` agar bisa diuji; kolom waktu ditulis dari Go.

## Google OIDC

- Cookie `__Host-ebh_oauth` (http: `ebh_oauth`) berisi state, nonce, PKCE verifier, return_to, kedaluwarsa; AES-GCM via `authn.Sealer`; sekali pakai (dihapus di callback).
- Galat callback diarahkan ke `/login?error=<kode>`: google_state, google_cancelled, google_failed, google_email_unverified, google_link_requires_password, google_not_authoritative, google_other_account, account_unavailable. SPA perlu menerjemahkannya.
- return_to tidak aman = 400 di `/auth/google/login` (bukan diam-diam diganti). `//` di mana pun ditolak.
- Otoritatif = email @gmail.com, atau email_verified + hd terisi dan sama dengan domain email.
- Penautan ke akun berpassword: "sudah login dengan password" dibuktikan dengan cookie refresh aktif milik akun dengan email yang sama (cookie Lax ikut terkirim pada navigasi callback). Tanpa itu: google_link_requires_password.
- Akun terverifikasi tanpa sandi (seed/admin) ditautkan bila Google otoritatif.
- Ambil alih akun belum terverifikasi (Google otoritatif): sandi dihapus, sesi + OTP dicabut, tv naik, nama diganti dari Google, NPM dikosongkan, consent yang masih granted ditarik (baris granted=false), audit `auth.google.takeover` + `auth.google.linked`.
- Setiap penautan ke akun yang sudah ada menulis outbox `auth.google_linked{user_id}`. User baru dari Google tidak mendapat consent otomatis (consent dikumpulkan saat pendaftaran event).
- `POST /auth/google/unlink` (SHOULD) diimplementasi: hanya bila akun punya sandi, 409 bila tidak. Hanya diaudit; tidak ada event email karena belum ada routing key untuk itu.

## Admin

- `/admin/users` (q, role efektif, cursor keyset created_at+id, limit 1..200), `/admin/orgs` GET/POST, `/admin/orgs/{orgID}/members` GET/POST, `DELETE .../members/{userID}`. Setiap akses termasuk baca diaudit (actor admin, source panel). Anggota baru harus sudah terdaftar dan terverifikasi (422 bila tidak).

## Worker

- `auth.RunCleanup`: tiap jam (advisory lock) menghapus akun `created_via=password`, bukan demo, belum terverifikasi > 7 hari (audit `auth.unverified_purged` per akun), serta refresh token dan OTP yang kedaluwarsa > 1 hari.
- Worker email (notify) membaca `auth_codes` by id, membuka `code_enc` dengan `authn.OpenCode(AUTH_CODE_KEY, id, enc)`, mengirim, lalu menyetel `code_enc = NULL, sent_at = now()`.
