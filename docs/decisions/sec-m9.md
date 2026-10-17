# sec-m9: hardening keamanan (PLAN §8, §3.2, M9)

Ditulis oleh agen sec-m9. Wilayah: `gateway/**`; `backend/**` dan `absensi/**` untuk perbaikan keamanan (kecuali
`backend/cmd/seed/**`); tes keamanan baru. Tanpa commit. Compose tidak disentuh (tanpa up/down/build).

## 1. Gateway: CSP enforce

`gateway/templates/default.conf.template`: header `Content-Security-Policy` (bukan lagi `-Report-Only`) lewat
`map $uri $gw_csp`, tetap ditulis sekali di level server dengan `always`.

| Path | Kebijakan |
|---|---|
| SPA (default) | `default-src 'self'; script-src 'self' 'nonce-N'; style-src 'self' 'nonce-N'; img-src 'self' data: blob: https://tripay.co.id https://assets.tripay.co.id; font-src 'self'; connect-src 'self'; frame-src blob:; object-src blob:; base-uri 'self'; form-action 'self'; frame-ancestors 'none'` |
| `/api/` | `default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'` (JSON, tidak pernah dirender) |
| `/absensi/` | tetap seperti versi Report-Only: `'wasm-unsafe-eval'` + `require-trusted-types-for 'script'`, `worker-src`/`media-src` blob: |

Keputusan:
1. **Nonce, bukan `'unsafe-inline'`.** `index.html` Vite tidak punya skrip/gaya inline, tetapi Radix (react-remove-scroll
   lewat react-style-singleton) menyisipkan `<style>` saat runtime dengan konten dinamis (lebar scrollbar), jadi hash tidak
   mungkin. Pustaka itu membaca nonce dari global `__webpack_nonce__` (dicek di bundle: `ds()` mengembalikan
   `__webpack_nonce__`). Gateway menyuntikkan `<script nonce="$request_id">window.__webpack_nonce__=document.currentScript.nonce</script>`
   tepat setelah `<head>` lewat `sub_filter` di `location /`.
2. **Nonce = `$request_id`** (16 byte acak buatan nginx per permintaan). `$req_id` sengaja tidak dipakai karena bisa berasal
   dari header `X-Request-ID` klien.
3. **Cache dokumen.** Di `location /` gateway mengirim `Accept-Encoding ""` (sub_filter butuh badan tanpa kompresi; gzip
   gateway tetap mengompresi ke klien) dan membuang `If-None-Match`/`If-Modified-Since` agar badan HTML lama (nonce lama)
   tidak dipakai ulang lewat 304. sub_filter juga membuang ETag/Last-Modified dokumen. `location /assets/` baru meneruskan
   aset ber-hash apa adanya (gzip dan ETag dari web tetap).
4. **img-src Tripay**: `icon_url` kanal dan `qr_url` ditampilkan langsung oleh `Pendaftaran.tsx` (`<img src>`).
5. **frame-src/object-src blob:**: pratinjau PDF sertifikat di panel memakai `<iframe src=blob:>`; dokumen blob mewarisi CSP
   induk sehingga plugin PDF butuh `object-src blob:`. Risiko kecil (blob hanya bisa dibuat skrip same-origin yang sudah
   lolos CSP).
6. **Callback Tripay** kini memakai zona `gw_api` (50r/s, burst 100 per IP). IP Tripay tidak pernah mendekati batas itu,
   tetapi banjir callback palsu dari satu IP tertahan (lihat temuan F1).
7. **HSTS** tetap hanya dikirim bila `X-Forwarded-Proto: https` dari proxy tepercaya. Untuk nginx existing (terminator TLS)
   di host: tambahkan `add_header Strict-Transport-Security "max-age=31536000" always;` di server block HTTPS; jangan
   `preload`, dan `includeSubDomains` hanya bila semua subdomain sudah HTTPS.

Verifikasi:
- `nginx -t` dengan image `eventbemhim/gateway:local` terpin + template hasil envsubst: OK.
- Kontainer sekali jalan (`docker run --rm`, jaringan `eventbemhim_edge`, tanpa port publish) yang mem-proxy ke kontainer
  live: SPA 200 + CSP ber-nonce, HTML memuat skrip nonce, tanpa ETag/Last-Modified, gzip ke klien; `/assets/` gzip + ETag
  utuh; `/absensi/` dan `/api/` mendapat kebijakan masing-masing; 130 POST callback beruntun: 105 diteruskan, 25 dibalas 429.
- Browser: Playwright (Node, chromium headless shell 1243) dengan route yang meniru transformasi gateway persis (header CSP
  enforce + suntikan nonce) terhadap stack live 3017, memakai build web terbaru dari `web/dist` (image web live masih lama;
  `/login` di image lama belum jadi). Login panitia demo lalu `/`, `/events`, `/login`, `/privasi`, `/app`, `/app/tiket`,
  `/panel`, halaman event panel, `/absensi/`: **nol pelanggaran CSP, nol galat konsol** (selain 401 refresh sebelum login).
  Uji mekanisme: `<style>` ber-nonce diterapkan, `<style>` tanpa nonce diblokir. Scanner memuat, status decoder "Bawaan
  peramban". Skrip uji: di scratchpad sesi (bukan repo). Komponen Radix yang memakai RemoveScroll tidak ditemukan pemicunya
  secara otomatis, jadi jalur itu terbukti lewat kode bundle + uji mekanisme (lihat followup W1).

## 2. Tes keamanan baru

`backend/internal/securitytest/` (build tag `integration`, satu Postgres testcontainers untuk semua tes lewat `TestMain`;
router lengkap `app.Routes` + `authn.Authenticate` + `authn.Guards`, JWT asli dari `authn.Issuer`):

| Tes | Isi |
|---|---|
| `TestSecurity_BOLA_IDORLintasUser` | Alice ke pendaftaran (GET/PATCH/cancel), tiket QR, PDF sertifikat, pembayaran (GET/check/buat) milik Bob: 404; anonim 401; daftar `/me/*` tidak bocor; tanpa efek samping; kontrol positif Bob 200 |
| `TestSecurity_PanelLintasOrg404` | panitia A dan peserta ke 8 rute org B dan 9 rute objek org B lewat path org A (PATCH event, peserta, close, gates, attendance-summary, preview sertifikat, 360, reissue): 404, event B tidak berubah |
| `TestSecurity_BFLAAdmin` | 13 rute `/admin/*`: anonim 401, peserta 403, panitia 403; tidak ada org/anggota berubah; admin efektif 200 |
| `TestSecurity_MassAssignmentDitolak` | `PATCH /me` dengan `role`/`is_admin` dan `POST event` dengan `org_id` lain: 400 tanpa efek |
| `TestSecurity_TripayCallbackSignatureDanReplay` | signature kunci lain, tanpa signature, body diubah: 401 tanpa efek (3 baris ditolak, 1 audit tersampel); callback sah 3x: tepat 1 ledger `ticket_income`, 1 audit `payment.paid`, 1 outbox `ticket.requested` |
| `TestSecurity_WebhookAbsensiSignatureTimestampReplay` | secret salah, tanpa signature, timestamp -10/+10 mnt, signature untuk webhook-id lain: 401, tidak tercatat, penolakan diaudit; sah: `recorded`; replay id sama dan scan sama lewat id lain: `duplicate`, 1 kehadiran |
| `TestSecurity_RoleApp42501AuditDanLedger` | role app: UPDATE/DELETE/TRUNCATE `audit_log` dan `ledger_entries` = 42501; role app bukan superuser |
| `TestSecurity_RantaiAuditRusakTerdeteksi` | superuser `session_replication_role=replica` lalu ubah 1 baris: `audit.Verify` menunjuk seq itu, `/admin/audit/verify` melaporkan `valid=false` + `first_broken_seq`; baris dipulihkan |

Jalankan: `bash scripts/agent/heavy.sh go test -tags integration ./internal/securitytest/` (dari `backend/`): 8/8 PASS (2,6
dtk). Tambahan unit `internal/payment/channels_security_test.go`: `TestSecurity_ChannelsPublikDicache` (20 permintaan
anonim ke `GET /payments/channels` = 1 panggilan Tripay) dan `TestSecurity_AuditCallbackDitolakDisampel`. `go vet ./...`,
`go test ./...` backend (36 paket) dan integrasi `internal/payment` hijau.

## 3. Review OWASP API Security Top 10 2023 (backend + absensi)

- **API1 BOLA**: query panel/peserta memfilter `org_id`/`user_id` di SQL; dibuktikan tes di atas. Tidak ada temuan.
- **API2 autentikasi**: JWT HS256 + kid, refresh rotasi, OTP HMAC, throttle login (tes integrasi auth yang ada). Absensi: API
  key dan device key dibandingkan `subtle.ConstantTimeCompare`, webhook `hmac.Equal`. Tidak ada temuan.
- **API3 BOPLA/mass assignment**: semua DTO lewat `httpx.Decode` (`DisallowUnknownFields`, `MaxBytesReader`). Tidak ada temuan.
- **API4 konsumsi sumber daya**: batas gateway + aplikasi sesuai PLAN; kanal Tripay di-cache di `tripay.Client` (dugaan
  awal "tanpa cache" ternyata keliru, jadi hanya ditambah tes regresi). Temuan F1 (diperbaiki).
- **API5 BFLA**: kebijakan per rute wajib (`CheckPolicies` panic bila kosong, juga di absensi). Tidak ada temuan.
- **API6 alur bisnis**: maks 2 pending, 5 attempt bayar, dedupe callback/webhook. Tidak ada temuan baru.
- **API7 SSRF**: semua URL keluar dari env (Tripay, absensi, RabbitMQ management, issuer Google); `qr_url`/`icon_url` tidak
  pernah diambil server. Tidak ada temuan.
- **API8 misconfig**: CSP kini enforce; header keamanan gateway; log gateway `$uri` dan log API `r.URL.Path` (tanpa query);
  tidak ditemukan atribut log berisi token/kode/kunci. Catatan F2.
- **API9 inventaris**: rute internal (`/metrics`, webhook absensi, rute mitra non-publik) 404 di gateway; absensi juga
  menegakkan kebijakan sendiri (defense in depth).
- **API10 konsumsi API pihak ketiga**: callback Tripay diverifikasi atas byte mentah; webhook absensi Standard Webhooks
  dengan toleransi 5 mnt + dedupe `inbound_webhooks` + `external_scan_id`.
- **Injeksi**: SQL berparameter (ORDER BY dari konstanta); CSV ledger memakai `NeutralizeCSV` pada kolom teks bebas.

## 4. Pemindai

- `govulncheck@v1.9.0` backend: 0 kerentanan terpanggil; 1 di modul yang diwajibkan tetapi tidak terpanggil:
  GO-2026-5932 (`golang.org/x/crypto@v0.58.0`, belum ada versi perbaikan). absensi: tidak ada.
- `npm audit --audit-level=high --omit=dev` (web): 0 kerentanan.
- `gitleaks git --redact`: 5 commit, tidak ada kebocoran.

## 5. Catatan uji di stack bersama

Uji burst callback (butir 1) melewati kontainer gateway sementara ke api live: 105 callback palsu (body `{}`, tanpa
signature) tercatat sebagai `payment_callbacks` ditolak + audit `payment.callback_rejected` di DB demo (06:38 WIB). Tidak
merusak rantai audit dan tidak mengubah data bisnis.

## 6. Temuan dan followup

- **F1 (sedang, API4) DIPERBAIKI**: setiap callback Tripay bersignature salah dulu menulis 1 baris `payment_callbacks` +
  1 entri audit berantai (semua append audit diserialisasi lewat `audit_head`), sehingga banjir callback palsu dari banyak IP
  membebani rantai audit. Perbaikan: (a) gateway membatasi per IP (zona `gw_api`); (b) `backend/internal/payment/handlers.go`
  menyampel audit `payment.callback_rejected` maksimal 1 entri per menit per proses dengan `suppressed_since_last` (PLAN
  §8.5 "counter + sampel"); baris `payment_callbacks` (tanpa payload, hanya sha256) tetap per permintaan. Diuji
  `TestSecurity_AuditCallbackDitolakDisampel` (unit) dan `TestSecurity_TripayCallbackSignatureDanReplay` (3 penolakan = 3
  baris, 1 audit). Sisa (rendah): counter Prometheus `payment_callback_rejected_total` belum ada; `docs/decisions/a2-payment.md`
  (milik agen lain) masih menyebut audit per penolakan.
- **F2 (rendah)**: gateway meneruskan `Host $host` (tanpa port). Untuk klien tanpa `Sec-Fetch-Site`, fallback
  CrossOriginProtection membandingkan `Origin` (ber-port) dengan Host sehingga POST same-origin di port non-standar
  (127.0.0.1:3017) ditolak 403 (fail-closed, bukan celah). Browser modern tidak terdampak.
- **W1 (rendah, web)**: tambah e2e Playwright yang membuka Dialog/Select Radix di bawah CSP enforce dan menegaskan nol
  `securitypolicyviolation`.
- **O1 (orkestrator)**: rebuild + redeploy image gateway (dan web terbaru), lalu cek header `Content-Security-Policy` di
  3017 dan jalankan ulang `scripts/e2e/vertical-slice.sh`.
