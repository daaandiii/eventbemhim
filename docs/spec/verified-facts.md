# Fakta terverifikasi (riset 2026-10-16/17)

## Identitas akademik (jawaban pertanyaan user)

Universitas Insan Pembangunan Indonesia (UNIPI), Fakultas Ilmu Komputer, Program Studi Teknologi Informasi. Kelas TI5, Semester 2026/2027. MK Arsitektur dan Integrasi Sistem, dosen Nana Supiana, S.Kom., M.Kom. Kelompok 3, studi kasus 'Event BEM/HIM - Pendaftaran, Tiket, dan Absensi QR'. NPM Muhamad Dandi Aulia: [NPM ketua]. Header PDF tugas berbunyi 'ARSITEKTUR DAN INTEGRASI SISTEM - Semester 2026/2027 (TI5)'. Nama kampus dan prodi tidak ada di PDF tugas; sumbernya plan §2 dan dokumen kampus user ('NPM: [NPM ketua]', 'Program Studi: Teknologi Informasi', 'FAKULTAS ILMU KOMPUTER').

Sumber: file:///Users/dandi/.claude/plans/pasted-content-id-7cce-kelompok-matkul-synthetic-turing.md ; file:///Users/dandi/Library/Containers/net.whatsapp.WhatsApp/Data/tmp/documents/C8259EEB-8E05-4E12-A53F-2C2506F9B873/Tugas_Kelompok_Arsitektur_Integrasi_Sistem_v2.pdf ; file:///Users/dandi/Downloads/Aku%20dan%20UNIPI%20-%20Muhamad%20Dandi%20Aulia.docx

## Ketentuan dosen: output wajib & Kelompok 3

Wajib 1: 1 layanan utama (API+DB); 1–2 sistem mitra (mock) 'bukan sekadar data seed di DB yang sama'; 1 dashboard web; kode di repo Git dengan link di laporan. Wajib 2: REST API berautentikasi (API key, OAuth2, atau JWT); event/webhook antarlayanan via queue (Redis/RabbitMQ) atau async setara; audit trail lintas sistem (siapa, kapan, apa, dari sistem mana). Wajib 3: laporan ≤20 halaman, slide ≤15, demo ≤5 menit. Teknologi bebas, 'Hosting lokal/campus laptop cukup', 'Payment sandbox: Midtrans/Xendit mode sandbox (Kelompok 1 dan 3)'. Tugas K3: layanan event (pendaftaran + tiket); integrasi payment gateway sandbox dan sistem absensi QR via event/webhook; alur otomatis bayar → tiket → scan QR → hadir → sertifikat; 360-degree view peserta; audit trail pendanaan. Pola Integrasi Kunci K3: Event/webhook chain, 360-degree view peserta, otomatisasi sertifikat.

Sumber: file:///Users/dandi/Library/Containers/net.whatsapp.WhatsApp/Data/tmp/documents/C8259EEB-8E05-4E12-A53F-2C2506F9B873/Tugas_Kelompok_Arsitektur_Integrasi_Sistem_v2.pdf

## Ketentuan dosen: format laporan, kriteria, jadwal, presentasi

Format laporan: Cover (nama kelompok, anggota + NIM, studi kasus, tanggal); Daftar Isi; Bab 1 (latar belakang, tujuan); Bab 2 (current state, pain points); Bab 3 (3.1 High-Level Diagram, 3.2 Component Design, 3.3 Technology Stack, 3.4 Integration Patterns, 3.5 Security Framework, 3.6 Monitoring and Observability); Bab 4 (4.1 Roadmap, 4.2 Bukti Implementasi berisi screenshot demo, skema API, hasil uji; 4.3 Risk Assessment); Bab 5 Kesimpulan dan Rekomendasi; Daftar Pustaka (APA/IEEE); Lampiran (link repositori kode, diagram detail). Kertas A4; margin kiri 4, kanan 3, atas 3, bawah 3 cm; TNR 12; spasi 1,5; diagram dari draw.io/Lucidchart/Visio; kumpulkan PDF+PPTX dengan nama Tugas_Kelompok[N]_[NamaKelompok]. Bobot: Analisis 15 (kedalaman current state); Arsitektur 20 (pemilihan pola API, event, SSO, CQRS, MDM, dsb. dan justifikasinya); Aplikasi & Demo 25 (prototype berjalan, ≥2 sistem terintegrasi, audit trail berfungsi); Security 10 (autentikasi, proteksi data, prinsip UU PDP); Presentasi 15 (kejelasan, pembagian topik, kualitas jawaban); Dokumentasi 15 (kerapian, link repositori); nilai tambah +3 test suite, +2 inovasi. Jadwal: laporan Minggu ke-9 via email; presentasi K3 Minggu ke-11–12, 20 menit termasuk demo. Presentasi: 15 menit + 5 menit tanya jawab, demo ≤5 menit sudah termasuk; topik dibagi merata; slide ≤15; semua anggota hadir. Catatan: plagiarisme bernilai 0; keterlambatan dikurangi; ada peer evaluation; konsultasi boleh sebelum tenggat. Kelompok 4–5 orang.

Sumber: file:///Users/dandi/Library/Containers/net.whatsapp.WhatsApp/Data/tmp/documents/C8259EEB-8E05-4E12-A53F-2C2506F9B873/Tugas_Kelompok_Arsitektur_Integrasi_Sistem_v2.pdf

## Salinan permanen materi dosen & logo

Salinan permanen dengan md5 identik ada di ~/Library/Group Containers/group.net.whatsapp.WhatsApp.shared/Message/Media/[grup-whatsapp]/:
- f/0/f05b5341-6cb9-408b-875c-c441e62dc38a.pdf (Tugas v2, a431636a757cd71f5eed56fdba0360db; author Nana Supiana; 8 halaman; 12-10-2026)
- e/6/e6307d1a-e02f-4d10-82d1-b25384cba5cb.pdf (P1, 0a360d6046e5675c924f9e5c8dbb50d8)
- 2/1/21680b82-16cb-4251-91f5-deb1c9655fd1.pdf (P2, 9ec71216d82d527f78016f8e6745184c)
- 1/e/1ee93ee5-bccd-4e04-b217-026aacf256f6.pdf (P3, dc701358df1703dad75da856444a9b28)
- a/d/ad9d748f-7ede-48ea-b9d3-13112fa9d922.pdf (P4, 5901e0116f720dd366a3ee2067e99431)
- 3/2/32f2e9ae-5e79-4ebb-adf0-0f92c10529d6.pdf (P5, c38de910338d07ced0046142ba055b7b)
Logo: ~/Downloads/unipi.png, PNG 825×825 px dengan alpha.

Sumber: local-cmd: md5, pdfinfo, sips (2026-10-17 01:30 WIB)

## Tripay: base URL, autentikasi, galat

Base URL sandbox https://tripay.co.id/api-sandbox/ dan produksi https://tripay.co.id/api/, dengan kredensial terpisah. Jangan pakai payment.tripay.co.id (302). Semua endpoint memakai header 'Authorization: Bearer {api_key}'. Galat tetap berupa JSON walau HTTP non-2xx, misalnya HTTP 400 {success:false, message:'Undefined Authorization token…'}, 'Invalid API Key', atau 'You are trying to use Production API but with Sandbox credential'.

Sumber: https://tripay.co.id/developer

## Tripay: endpoint

Endpoint relatif terhadap base URL:
- GET merchant/payment-channel
- GET merchant/fee-calculator?amount=&code=
- POST transaction/create
- GET transaction/detail?reference= (dipakai untuk status dan rekonsiliasi)
- GET transaction/check-status?reference= (hanya mengembalikan string message; jangan dipakai)
- GET payment/instruction?code=&pay_code=&amount=&allow_html=0|1
- GET merchant/transactions?merchant_ref=&per_page≤50 (rekonsiliasi saat create timeout)
Tidak ada endpoint cancel atau refund. Status: UNPAID (awal), lalu PAID/FAILED/EXPIRED/REFUND.

Sumber: https://tripay.co.id/developer

## Tripay: rumus signature create

Signature (closed payment) = hex lowercase dari HMAC-SHA256 dengan key = private_key atas merchant_code + merchant_ref + amount, digabung tanpa pemisah; amount ditulis sebagai integer desimal. Di Go pakai strconv.FormatInt, jangan float64/%v karena menghasilkan '1e+06'. Vektor uji resmi: key ytf6ooi2gmlNPfpchd94jDOk8hRWOu dengan 'T0001'+'INV55567'+'1500000' menghasilkan 9f167eba844d1fcb369404e2bda53702e2f78f7aa12e91da6715414e65b8c86a (dihitung ulang dengan openssl, 2026-10-17). Jangan tertukar dengan rumus Open Payment (merchant_code+channel+merchant_ref).

Sumber: https://tripay.co.id/developer?tab=transaction-signature-create

## Tripay: body transaction/create & respons

Field wajib: method, merchant_ref (string, dikembalikan lagi di callback), amount (int), customer_name, customer_email, order_items [{name, price, quantity}], signature. Field opsional: customer_phone (wajib di sebagian kanal), callback_url (menimpa default dashboard), return_url, expired_time. amount harus sama dengan Σ price×quantity (SDK resmi menghitungnya begitu; confidence medium). Body JSON aman dipakai. Respons memuat reference, checkout_url, pay_code (VA), pay_url (redirect), qr_string/qr_url (QRIS), status UNPAID, expired_time, dan instructions[].steps yang berisi HTML <b>.

Sumber: https://tripay.co.id/developer?tab=transaction-create

## Tripay: expired_time per kanal

expired_time berupa unix timestamp ABSOLUT dalam detik; bila kosong, default 24 jam. Rentang per kanal (menit):
- QRIS (by ShopeePay) / QRIS_SHOPEEPAY: 10–60
- DANA / SHOPEEPAY: 15–60
- QRISC / QRIS2: 10–1.440
- BRIVA / MANDIRIVA / PERMATAVA: 60–4.320
- BNIVA / OTHERBANKVA: 15–1.440
- BCAVA / CIMBVA / OCBCVA / DANAMONVA: 15–4.320
- MUAMALATVA / BSIVA: 60–180
- ALFAMART / ALFAMIDI: 60–1.440
- INDOMARET / OVO: 15–4.320
API payment-channel tidak mengembalikan rentang ini, jadi simpan sebagai tabel statis.

Sumber: https://tripay.co.id/developer?tab=channels

## Tripay: callback (header, verifikasi, balasan, retry, IP)

Callback dikirim sebagai POST JSON. Header X-Callback-Signature = hex HMAC-SHA256(raw body persis seperti diterima, private_key); header X-Callback-Event = payment_status. Tidak ada header timestamp/nonce, jadi anti-replay mengandalkan idempotensi dan state machine. Verifikasi harus atas byte mentah dengan perbandingan konstan-waktu (contoh Node resmi yang JSON.stringify ulang itu salah). Balasan yang diharapkan JSON {success: true}; bila tidak, Tripay mengulang 'dengan jeda waktu 2 menit hingga maksimal 3 kali' (dicek ulang 2026-10-17). Callback dikirim setiap kali status berubah. Whitelist IP resmi: 95.111.200.230 dan 2a04:3543:1000:2310:ac92:4cff:fe87:63f9 (tidak dibedakan sandbox/produksi).

Sumber: https://tripay.co.id/developer?tab=callback

## Tripay: isi body callback & tipe

Field: reference, merchant_ref (string|null), payment_method, payment_method_code, total_amount (dibayar pelanggan), fee_merchant, fee_customer, total_fee, amount_received (= total_amount − total_fee), is_closed_payment (int 0/1), status, paid_at (int|null; contoh di endpoint detail berupa string), note (string|null). Tipe di contoh dokumentasi tidak konsisten (pay_code string vs number; percent '0.70' vs number), jadi decoder harus toleran. Cek nominal: total_amount − fee_customer = amount pesanan (inferensi, confidence medium).

Sumber: https://tripay.co.id/developer?tab=callback

## Tripay: nominal, biaya, operasi sandbox

Nominal standar: VA Rp10.000–Rp10.000.000; ALFAMART/INDOMARET Rp10.000–Rp2.500.000; QRIS Rp1.000–Rp5.000.000; e-wallet Rp1.000–Rp10.000.000. Biaya standar: VA Rp4.250 (BCAVA Rp5.500); retail Rp3.500 (+Rp3.000 dibayar pelanggan di kasir); QRIS Rp750+0,7%; e-wallet 3%. Nilai live per merchant diambil dari payment-channel. Di sandbox, kanal diaktifkan lewat 'API & Integrasi > Simulator > Merchant > Channel Pembayaran'. URL /simulator dan /member kini 302 ke https://dashboard.tripay.co.id. Simulasi bayar: Simulator → Transaksi → Ubah Status → Dibayar, Kirim Callback: Ya (sumber pihak ketiga; confidence medium).

Sumber: https://tripay.co.id/developer?tab=channels ; https://tripay.co.id/docs/3/cara-install-setting-plugin-untuk-amember

## Image Docker dipin (tag + digest)

Diperiksa di Docker Hub 2026-10-17, kecuali distroless (riset 2026-10-16):
- golang:1.27.2-alpine3.24@sha256:f92b6ef800e499660581efdabdf25d9d817a9d124eaf900924f0504e7e27e12d (GOTOOLCHAIN=local)
- node:24.22.0-bookworm-slim@sha256:a5f4366e834695d5f363b920c104953a535d3a9864d1bdf74566a0ebe01daee5
- node:24.22.0-alpine3.24@sha256:44fce696f38ba8c987c4db89954051000bbd05ffd8d8659ba15ed4a8602e937f
- nginxinc/nginx-unprivileged:1.30.6-alpine3.24@sha256:782bb89768cc87b7f95c18b95baa1af250e5d451f26794f59363540161147c01
- postgres:18.6-alpine3.24@sha256:77f585114c32fbca283dc835b0596f4e52b51b4c6662d7810b2f4084f60a1873
- rabbitmq:4.3.6-management-alpine@sha256:3505b6096cdbc083bcc363e74366f575ecd0c1a55be4dadcbc60fa08e34647e1
- axllent/mailpit:v1.31.6@sha256:23fe39e81bde596a918000b3135c0f85dc8bb4c9ea6be274b051143f3e300387
- gcr.io/distroless/static-debian13:nonroot@sha256:e2e927ec666bae08560abb3c55d0659eceabb657f56b6782ab500a9fc7f555e3
Semua image multi-arch. Digest bisa bergeser (nginx-unprivileged dibangun ulang tiap Senin), jadi perbarui saat M0 dengan docker buildx imagetools inspect.

Sumber: https://hub.docker.com/v2/repositories/library/golang/tags/1.27.2-alpine3.24 ; https://raw.githubusercontent.com/GoogleContainerTools/distroless/main/README.md

## PostgreSQL 18 & privilege

Mulai PG 18, PGDATA=/var/lib/postgresql/18/docker dan VOLUME=/var/lib/postgresql. Mount ke /var/lib/postgresql/data membuat entrypoint exit 1. Skrip /docker-entrypoint-initdb.d hanya jalan bila data dir kosong. POSTGRES_USER adalah superuser. PUBLIC secara default punya CONNECT/TEMPORARY. TRUNCATE tidak memicu trigger ON DELETE. Pemilik tabel bisa DISABLE TRIGGER. jsonb tidak mempertahankan urutan key maupun spasi. timestamptz beresolusi 1 µs (Go ns). Di READ COMMITTED, SELECT…FOR UPDATE atas baris ekor tetap bisa membuat rantai bercabang; UPDATE…RETURNING memakai versi terbaru setelah lock didapat.

Sumber: https://raw.githubusercontent.com/docker-library/postgres/master/18/alpine3.24/docker-entrypoint.sh ; https://www.postgresql.org/docs/current/ddl-priv.html ; https://www.postgresql.org/docs/current/sql-truncate.html ; https://www.postgresql.org/docs/current/datatype-json.html ; https://www.postgresql.org/docs/current/transaction-iso.html

## RabbitMQ 4.3

4.3.6 (16 Sep 2026) satu-satunya seri dengan dukungan komunitas, sampai 31 Jan 2027. Yang ditolak di 4.3: queue durable=false + exclusive=false, x-queue-mode, dan global QoS. Quorum queue: delivery-limit default 20; basic.nack(requeue) tidak menaikkan delivery-count (bisa loop), sedangkan basic.reject dan putus koneksi menaikkannya; x-death tidak diinterpretasi saat republish; TTL per pesan menyebabkan head-of-line blocking, jadi pakai TTL per queue. WAL default 512 MiB. Di kontainer gunakan vm_memory_high_watermark.absolute. Data disimpan per node name, jadi hostname harus tetap. Plugin delayed-message sudah diarsipkan. Image default mengizinkan guest dari jaringan.

Sumber: https://www.rabbitmq.com/release-information ; https://github.com/rabbitmq/rabbitmq-server/blob/main/release-notes/4.3.0.md ; https://www.rabbitmq.com/docs/quorum-queues ; https://github.com/rabbitmq/rabbitmq-delayed-message-exchange

## nginx & image unprivileged

Stable 1.30.6 (14-10-2026). Sejak 1.29.7 proxy_http_version default 1.1; nginx distro lama masih 1.0, jadi tulis eksplisit. Parameter upstream 'resolve' (open source sejak 1.27.3) butuh 'zone'. DNS Docker 127.0.0.11 memakai TTL 600, jadi set valid=10s. Header X-Accel-* disembunyikan secara default, perlu proxy_pass_header. add_header dan proxy_set_header hanya diwarisi bila level saat ini tidak punya direktif sejenis. absolute_redirect off. limit_req_status default 503. Image unprivileged: listen 8080, USER 101; bila envsubst gagal menulis output, nginx tetap jalan dengan default.conf.

Sumber: https://nginx.org/en/CHANGES ; https://nginx.org/en/docs/http/ngx_http_upstream_module.html#resolve ; https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_hide_header ; https://raw.githubusercontent.com/nginx/docker-nginx-unprivileged/main/entrypoint/20-envsubst-on-templates.sh

## Distroless, Docker publish, Compose

static-debian13:nonroot (UID 65532) tidak punya shell, curl, maupun wget, jadi healthcheck harus exec form ke biner sendiri. Port yang dipublish melewati ufw; bind ke 127.0.0.1 baru aman di Engine ≥28. Koneksi lewat loopback masuk dari IP gateway bridge (docker-proxy). depends_on mendukung service_healthy, service_completed_successfully, dan required:false. Key 'version:' sudah obsolete. Log json-file default tanpa batas ukuran. Lokal: Docker 29.8.2 arm64, Compose v5.6.0.

Sumber: https://raw.githubusercontent.com/GoogleContainerTools/distroless/main/README.md ; https://docs.docker.com/engine/network/packet-filtering-firewalls/ ; https://docs.docker.com/engine/network/port-publishing/ ; https://docs.docker.com/reference/compose-file/services/ ; https://docs.docker.com/engine/logging/drivers/json-file/

## Go: toolchain & versi pustaka

Rilis stabil: go1.27.2 dan go1.26.9. Versi terbaru di proxy.golang.org (2026-10-17): chi/v5 v5.5.0, pgx/v5 v5.11.0, goose/v3 v3.29.0 (butuh Go 1.26), amqp091-go v1.15.0, go-oidc/v3 v3.21.0, x/oauth2 v0.37.0, go-mail v0.8.1, gopdf v0.38.2, boombuler/barcode v1.1.0, jwt/v5 v5.3.1, x/crypto v0.58.0, client_golang v1.25.0, testcontainers-go v0.44.0, x/vuln v1.9.0. Dari riset: validator/v10 v10.30.5, x/time v0.16.0, httprate v0.16.1. Lokal: go1.26.4 dengan GOFLAGS=-mod=mod dan GOTOOLCHAIN=auto.

Sumber: https://proxy.golang.org ; https://go.dev/dl/?mode=json

## Go: peringatan API

- chi ≥5.3: RealIP deprecated (GHSA-3fxj-6jh8-hvhx); pakai ClientIPFromHeader + GetClientIP.
- pgx 5.11: DSN diparse seketat libpq; timestamptz teks di-scan ke time.Local.
- goose: locking mati secara default (WithSessionLocker).
- amqp091-go: minimal 1.13.0 (10 advisory); Recovery masih eksperimental; Channel tidak thread-safe.
- go-mail: wajib ≥0.7.1 (CVE-2025-59937); WithSSLPort(true)/TLSOpportunistic bisa jatuh ke port 25 tanpa enkripsi.
- gopdf: hanya TrueType (sfnt 0x00010000); github.com/go-pdf/fpdf sudah diarsipkan.
- boombuler/barcode: tanpa quiet zone.
- Go 1.27 menyediakan stdlib uuid (NewV7).
- go-oidc Verify tidak memeriksa nonce.
- x/oauth2 menyediakan helper PKCE.
- testcontainers postgres wajib memakai BasicWaitStrategies.
- OWASP argon2id minimal m=19MiB, t=2, p=1.

Sumber: https://raw.githubusercontent.com/go-chi/chi/v5.5.0/middleware/client_ip.go ; https://raw.githubusercontent.com/jackc/pgx/master/CHANGELOG.md ; https://github.com/wneessen/go-mail/releases ; https://raw.githubusercontent.com/coreos/go-oidc/v3.21.0/oidc/verify.go ; https://pkg.go.dev/uuid ; https://raw.githubusercontent.com/OWASP/CheatSheetSeries/master/cheatsheets/Password_Storage_Cheat_Sheet.md

## Frontend: versi npm

Dist-tag latest di registry (2026-10-17): react/react-dom 19.3.1, vite 8.3.4 (engines ^20.19.0 || >=22.12.0), @vitejs/plugin-react 6.1.2, react-router 8.4.0, @tanstack/react-query 5.104.3, tailwindcss + @tailwindcss/vite 4.3.3, shadcn 4.22.0, react-hook-form 7.90.0, @hookform/resolvers 5.9.1, zod 4.6.7, recharts 3.10.1, qrcode.react 4.2.0, vitest 5.0.5, jsdom 30.1.3, msw 3.0.3, @playwright/test 1.64.1, @biomejs/biome 2.5.15, openapi-fetch 0.17.0, barcode-detector 3.2.2 (mengunci zxing-wasm 3.1.3), docx 9.11.0, pptxgenjs 4.0.1. Lokal Node 26.5.0.

Sumber: https://registry.npmjs.org

## Frontend: jebakan versi

- typescript@latest = 7.0.2 tanpa JS API (exports '.' hanya lib/version.cjs); typescript-eslint latest butuh peer typescript >=4.8.4 <6.1.0; openapi-typescript 7.13.0 butuh peer ^5.x. Karena itu pin ~6.0.3 dan jalankan codegen terisolasi.
- react-router-dom latest = 7.18.4, padahal v8 menghapus paket ini.
- TS 6: baseUrl deprecated (TS5101); strict default true.
- ESLint 9 sudah EOL.
- lucide v1 tanpa ikon merek.
- MSW 3 mengimpor dari 'msw/http'.
- Vitest 5 tidak mendukung Node 23/25.
- Playwright 1.64.1 butuh ffmpeg revisi 1013 untuk recordVideo (cache lokal hanya 1011).
- ffmpeg Homebrew lokal tanpa filter drawtext.

Sumber: https://registry.npmjs.org/typescript ; https://registry.npmjs.org/typescript-eslint/latest ; https://registry.npmjs.org/openapi-typescript/latest ; https://devblogs.microsoft.com/typescript/announcing-typescript-7-0/ ; https://remix.run/blog/react-router-v8 ; https://raw.githubusercontent.com/microsoft/playwright/v1.64.1/packages/playwright-core/browsers.json

## Google OAuth: aturan konsol & protokol

- Redirect URI harus sama persis (skema, huruf besar/kecil, trailing slash); HTTPS kecuali localhost; perubahan berlaku 5 menit sampai beberapa jam.
- biz.id ada di Public Suffix List, jadi Authorized domain = dandi.biz.id, didaftarkan lebih dulu.
- User type Internal hanya untuk org Workspace; pakai External.
- Mode Testing dengan scope openid/email/profile saja tidak membatasi login ke test user.
- Client secret hanya tampil sekali.
- Client yang tidak dipakai 6 bulan dihapus otomatis.
- Embedded webview diblokir.
- Web client tetap wajib memakai client_secret walau sudah PKCE S256 (RFC 9700).
- Endpoint: issuer https://accounts.google.com; auth https://accounts.google.com/o/oauth2/v2/auth; token https://oauth2.googleapis.com/token; jwks https://www.googleapis.com/oauth2/v3/certs.

Sumber: https://developers.google.com/identity/openid-connect/openid-connect ; https://support.google.com/cloud/answer/15549257 ; https://support.google.com/cloud/answer/15549945 ; https://developers.google.com/identity/protocols/oauth2/policies ; https://www.rfc-editor.org/rfc/rfc9700 ; https://accounts.google.com/.well-known/openid-configuration

## Google: kunci identitas & penautan akun

Kunci identitas adalah sub, bukan email (email bisa berubah). Google hanya authoritative untuk @gmail.com, atau bila email_verified dan hd terisi. Untuk email pihak ketiga tanpa hd, email_verified saja tidak cukup untuk auto-link. Akar masalah pre-hijacking adalah kepemilikan identifier yang tidak diverifikasi; saat menggabungkan akun, minta password akun klasik.

Sumber: https://developers.google.com/identity/gsi/web/guides/verify-google-id-token ; https://www.usenix.org/system/files/sec22-sudhodanan.pdf

## UU PDP: status & pasal kunci

UU 27/2022 berlaku sejak 17-10-2022; masa penyesuaian berakhir 17-10-2024 (Pasal 74). Pasal kunci:
- 4: IP dan nomor HP termasuk data kombinasi
- 20: dasar pemrosesan
- 21: isi pemberitahuan
- 22: persetujuan tertulis/terekam dalam Bahasa Indonesia
- 24: bukti persetujuan
- 25: anak
- 27–28: tujuan terbatas
- 30: perbaikan 3×24 jam
- 31: rekaman pemrosesan
- 32: akses 3×24 jam
- 34: DPIA (pemicu antara lain penggabungan data)
- 35–39: keamanan
- 40: penarikan persetujuan 3×24 jam
- 42–45: hapus/musnah
- 46: notifikasi kegagalan 3×24 jam
- 51–52: prosesor
- 56: transfer ke luar negeri
- 57: sanksi administratif ≤2% pendapatan
- 65–70: pidana
Putusan MK 151/PUU-XXII/2024 memaknai Pasal 53(1)b sebagai 'dan/atau'. PP 33/2026 diundangkan 16-07-2026 dan berlaku 16-01-2027, tetapi belum ada di JDIH resmi. Lembaga PDP belum terbentuk.

Sumber: https://peraturan.bpk.go.id/Details/229798/uu-no-27-tahun-2022 ; https://jdih.kemenkeu.go.id/api/download/46c17b53-4a45-411c-9b76-c6799e5769fc/UU_Nomor_27_Tahun_2022%20Perlindungan%20Data%20Pribadi.pdf ; https://www.mkri.id/berita/mk:-data-pribadi-warga-wajib-dilindungi-negara-secara-maksimal-23553

## UU PDP: prosesor & halaman privasi

Prosesor yang harus disebut: Tripay (kebijakan privasinya tidak merujuk UU 27/2022), Google, SMTP mail.dandi.biz.id, dan Cloudflare (TLS diterminasi di edge, sehingga ada transfer lintas negara menurut Pasal 56). Google mensyaratkan halaman privasi di domain sendiri, ditautkan dari homepage dan UI, dengan URL yang berbeda dari homepage. Permenkominfo 20/2016 masih tercatat berlaku.

Sumber: https://tripay.co.id/page/privacy-policy ; https://support.google.com/cloud/answer/13806988 ; https://www.cloudflare.com/cloudflare-customer-dpa/ ; https://peraturan.bpk.go.id/Details/150543/permenkominfo-no-20-tahun-2016

## Cloudflare di depan bemhim.dandi.biz.id

Record A 104.21.74.224 dan 172.67.164.12 (proxied). Per 2026-10-17 domain mengembalikan 302 ke http://[situs lain milik user]/ (origin belum dikonfigurasi). IP asli pengunjung ada di header CF-Connecting-IP; set_real_ip_from harus diisi rentang Cloudflare dan diperbarui berkala. Mode Flexible + redirect di origin menyebabkan loop, jadi pakai Full (strict). Always Use HTTPS ikut me-redirect acme-challenge. Universal SSL hanya mencakup subdomain satu tingkat. Bot Fight Mode bisa men-challenge trafik API (bisa dilewati dengan IP Access rule). Proxy Read Timeout 125 dtk. Cache ditentukan dari ekstensi file (termasuk .pdf). no-transform mencegah kompresi. Rocket Loader, Email Obfuscation, dan RUM menyuntik skrip.

Sumber: https://developers.cloudflare.com/support/troubleshooting/restoring-visitor-ips/restoring-original-visitor-ips/ ; https://developers.cloudflare.com/ssl/origin-configuration/ssl-modes/flexible/ ; https://developers.cloudflare.com/ssl/edge-certificates/universal-ssl/limitations/ ; https://developers.cloudflare.com/bots/get-started/bot-fight-mode/ ; https://developers.cloudflare.com/fundamentals/reference/connection-limits/ ; https://developers.cloudflare.com/cache/concepts/default-cache-behavior/

## TLS origin & HSTS

Let's Encrypt sudah menghapus URL OCSP, jadi jangan pakai ssl_stapling. Email pengingat kedaluwarsa sudah dihentikan, jadi pastikan timer renew aktif. Masa berlaku sertifikat turun ke 64 hari pada 10-02-2027, lalu 45 hari pada 16-02-2028. HSTS dinaikkan bertahap, tanpa preload untuk subdomain.

Sumber: https://letsencrypt.org/2024/12/05/ending-ocsp ; https://letsencrypt.org/2025/12/02/from-90-to-45.html ; https://hstspreload.org/

## Tooling dokumen: docx & Word

docx 9.11.0 menyediakan docx/layout: estimatePageNumbers mengisi nomor halaman TOC, dan layoutDocument(doc).pages bisa dipakai sebagai gerbang cepat. LibreOffice tidak mengisi nomor halaman TOC. Heading bawaan docx-js: 2E74B5, size 32/26, jadi wajib di-override. Ukuran: A4 = 11906×16838 twip; margin 4 cm = 2268, 3 cm = 1701; TNR 12 = size 24; spasi 1,5 = line 360. sdef Word 16.114 lokal mendukung 'save as … format PDF', 'update field', update TOC, 'compute statistics … statistic pages', dan 'display alerts'. Path di luar container Word memicu dialog Grant File Access; run pertama memicu izin Automation; 'get version' tidak mengirim Apple Event. Chrome page.pdf hanya mencetak HTML.

Sumber: https://github.com/dolanmiu/docx/blob/9.11.0/docs/usage/layout.md ; https://raw.githubusercontent.com/dolanmiu/docx/9.11.0/src/file/styles/factory.ts ; file:///Applications/Microsoft%20Word.app/Contents/Resources/Word.sdef ; https://github.com/kklimuk/docx-cli/blob/main/src/core/render/engines/word-mac.ts ; https://developer.apple.com/library/archive/documentation/AppleScript/Conceptual/AppleScriptLangGuide/reference/ASLR_classes.html

## Tooling dokumen: pptx, draw.io

pptxgenjs 4.0.1 tidak bisa menanam font (PR #1302 belum di-merge), jadi pakai Calibri/Arial. Slide yang di-hidden tetap tersimpan sebagai berkas slide dengan show='0'. draw.io cask 32.4.1 menyediakan CLI drawio -x -f png -s -b -e -o yang tetap jalan walau GUI terbuka. Validasi XML dengan mxfile.xsd + xmllint (sudah ada di mesin). soffice, drawio, gitleaks, dan pandoc belum terpasang.

Sumber: https://github.com/gitbrent/PptxGenJS/pull/1302 ; https://github.com/jgraph/drawio-desktop/blob/v32.4.1/src/main/args.js ; https://www.drawio.com/docs/reference/diagram-generation/ ; https://formulae.brew.sh/cask/drawio

## Token desain utama

CSS situs UNIPI memuat --unipi-bg: #0a6370 dan --unipi-bg-secondary: #058a9e (dicek 2026-10-17). Dari situ: primary #0A6370 (teks putih 6,93:1) dan ring #058A9E. Palet terang: background #F4F6F6, card #FCFDFD, foreground #0E1B1D, muted-foreground #4B5B5E (6,55:1), border #DCE3E4, input #7A8B8F (≥3:1; nilai default shadcn ±1,26:1 tidak lolos), destructive #B42318, success #3A7A0C, warning #8A5300, radius .625rem. Font OFL: Bricolage Grotesque, Atkinson Hyperlegible Next, Atkinson Hyperlegible Mono. Ambang WCAG 2.2: teks 4,5:1, non-teks 3:1, target sentuh minimal 24 px.

Sumber: https://unipem.ac.id/public-assets/style/main.css?v=150 ; https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html ; https://www.w3.org/WAI/WCAG22/Understanding/non-text-contrast.html ; https://ui.shadcn.com/docs/theming ; https://api.fontsource.org/v1/fonts/bricolage-grotesque

## Font sertifikat (TTF statis)

Fontsource CDN menyediakan TTF statis per bobot dan subset, sudah dicek HTTP 200 dan sfnt 00010000 (TrueType, cocok untuk gopdf): bricolage-grotesque latin-700/800 (±48 KB) dan latin-ext; atkinson-hyperlegible-next latin-400/700 (±33 KB); atkinson-hyperlegible-mono latin-400 (±21 KB). Subset latin tidak memuat glyph latin-ext. Lisensi OFL membolehkan embed/subset asalkan teks lisensi disertakan.

Sumber: https://cdn.jsdelivr.net/fontsource/fonts/bricolage-grotesque@latest/latin-800-normal.ttf ; https://openfontlicense.org/ofl-faq/

## Claude Code: fakta protokol loop

Dicek di dokumentasi 2026-10-17:
- /goal berhenti bila kondisinya terpenuhi, bila model menilainya impossible (goal dihapus), atau bila terjadi galat yang menghapus goal, termasuk overflow konteks yang tidak teratasi.
- API rate limit, usage limit, atau hook yang mengakhiri giliran membuat goal berstatus 'Goal paused'.
- Deny rules berlaku di semua mode, termasuk bypass. AskUserQuestion tetap meminta interaksi.
- Workflow: Date.now() melempar galat; run hanya berhenti sendiri untuk prompt izin agen atau usage limit, dengan menunggu maksimal 2× dan reset ≤24 jam; berkas yang sudah diubah attempt yang stall tetap berubah.
- Tugas cron dipulihkan saat --resume/--continue. Perintah bawaan tidak dijalankan dari jadwal.
- attribution.commit/pr/sessionUrl bisa menyembunyikan trailer.

Sumber: https://code.claude.com/docs/en/goal.md ; https://code.claude.com/docs/en/permission-modes.md ; https://code.claude.com/docs/en/workflows.md ; https://code.claude.com/docs/en/scheduled-tasks.md ; https://code.claude.com/docs/en/settings-reference.md

## Kondisi mesin saat ini

Per Sabtu 17-10-2026 01:29 WIB:
- Disk 11 GiB bebas (98%); swap 6.380/7.168 MB; 11 snapshot TM lokal.
- SleepDisabled=1; AutomaticallyInstallMacOSUpdates=1.
- Stack uji-zetset (8 kontainer) sudah Up 9 jam.
- Word dan PowerPoint 16.114.
- Folder proyek hanya berisi .claude-flow/, agentdb.rvf(.lock), dan ruvector.db.
- api.github.com/repos/daaandiii/eventbemhim mengembalikan 404 untuk akses anonim (repo privat atau belum dibuat); daaandiii adalah akun bertipe User.

Sumber: local-cmd: date, df, sysctl, tmutil, pmset, defaults, docker ps, ls, curl api.github.com (2026-10-17)

## Standard Webhooks & Crockford base32

Standard Webhooks: header webhook-id, webhook-timestamp (unix detik), dan webhook-signature 'v1,<base64>' (rotasi kunci = beberapa tanda tangan dipisah spasi). Yang ditandatangani: 'msg_id.timestamp.payload'. Wajib cek toleransi timestamp dan memakai webhook-id sebagai kunci idempotensi. Crockford base32: tanpa huruf I, L, O, U; decode tidak peka huruf besar/kecil (i/l→1, o→0); encode selalu huruf besar; tanda hubung diabaikan.

Sumber: https://raw.githubusercontent.com/standard-webhooks/standard-webhooks/main/spec/standard-webhooks.md ; https://www.crockford.com/base32.html

## Akses repo, berkas besar, lampiran email

Kolaborator di repo privat milik akun personal hanya bisa diberi akses tulis; peran Read hanya tersedia di organisasi. Undangan kedaluwarsa dalam 7 hari. Berkas di atas 100 MiB diblokir; gunakan Releases. Pengguna dengan akses tulis bisa membaca Actions secrets. Lampiran Gmail dibatasi 25 MB.

Sumber: https://docs.github.com/en/account-and-profile/reference/permission-levels-for-a-personal-account-repository ; https://docs.github.com/en/repositories/working-with-files/managing-large-files/about-large-files-on-github ; https://docs.github.com/en/actions/reference/security/secure-use ; https://support.google.com/mail/answer/6584

## Rujukan kerangka untuk laporan

- TOGAF terbaru adalah 10th Edition (slide P2 masih menyebut 9.2).
- NIST CSF 2.0 punya 6 fungsi: Govern, Identify, Protect, Detect, Respond, Recover.
- NIST SP 800-30 Rev.1: likelihood di Appendix G, impact di Appendix H, penentuan risiko di Appendix I.
- OWASP API Top 10 2023: API1 BOLA, API5 BFLA.
- EYD V: istilah asing dicetak miring kecuali nama diri/merek; imbuhan + kata asing memakai tanda hubung.

Sumber: https://www.opengroup.org/togaf ; https://nvlpubs.nist.gov/nistpubs/CSWP/NIST.CSWP.29.pdf ; https://csrc.nist.gov/pubs/sp/800/30/r1/final ; https://owasp.org/API-Security/editions/2023/en/0x11-t10/ ; https://ejaan.kemendikdasmen.go.id/eyd/penggunaan-huruf/huruf-miring/ ; https://ejaan.kemendikdasmen.go.id/eyd/penggunaan-tanda-baca/tanda-hubung/

## Platform web: cookie, CSRF, SSE, kamera, wasm

- Cookie SameSite=Lax tetap terkirim pada navigasi top-level GET lintas situs (balikan OAuth); Strict tidak.
- Prefix __Host- mewajibkan Secure, Path=/, tanpa Domain. Path cookie bukan batas keamanan.
- CrossOriginProtection selalu meloloskan GET/HEAD/OPTIONS.
- EventSource di HTTP/1.1 dibatasi 6 koneksi per domain.
- getUserMedia hanya jalan di secure context (bukan http://IP-LAN).
- WebAssembly butuh 'wasm-unsafe-eval' di CSP.
- BarcodeDetector tidak tersedia secara default di Safari/iOS maupun Firefox.

Sumber: https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Set-Cookie ; https://developer.mozilla.org/en-US/docs/Web/API/Document/cookie ; https://go.googlesource.com/go/+/refs/heads/master/src/net/http/csrf.go ; https://developer.mozilla.org/en-US/docs/Web/API/EventSource ; https://developer.mozilla.org/en-US/docs/Web/API/MediaDevices/getUserMedia ; https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy/script-src ; https://caniuse.com/mdn-api_barcodedetector

