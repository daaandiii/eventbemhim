# Spesifikasi rinci hasil verifikasi (workflow wf_faff668d-843)

Sumber kebenaran ringkas: docs/PLAN.md. Berkas ini memuat rincian per bagian (plan_delta) untuk agen implementasi.

## §0 (baru) Gerbang pra-tidur M0a: dikerjakan INLINE oleh orkestrator, user masih di depan layar

Tambahkan langkah M0a yang dijalankan tepat setelah plan disetujui, sebelum /goal, Workflow, CronCreate, dan LaunchAgent. User tetap di depan layar sampai tercetak 'GERBANG PRA-TIDUR: LULUS'.
(1) Mode izin: pastikan opsi 'Yes, and switch to BYPASS PERMISSIONS' yang dipilih. Probe: tulis .claude/settings.local.json, satu Edit, dan satu Bash non-read-only. Kalau muncul prompt, user menekan Shift+Tab ke bypass.
(2) Tulis .claude/settings.local.json berisi daftar deny (§11), attribution {commit:'', pr:'', sessionUrl:false}, dan env GOFLAGS=-mod=readonly. Probe 'docker volume prune --help' harus ditolak.
(3) Rahasia: umask 077; tulis .gitignore lebih dulu, baru .env dan ~/.eventbemhim/env.backup (chmod 600) dari nilai di chat. Jangan merekonstruksi nilai dari ringkasan setelah kompaksi; kalau ragu, user mengisi langsung lewat `open -e .env`. scripts/agent/env-check.sh hanya mencetak nama kunci dan panjang nilainya. Bangkitkan acak: DEMO_PASSWORD, JWT_SIGNING_KEYS, AUDIT_HMAC_KEY, AUTH_CODE_KEY, OAUTH_COOKIE_KEY, ABSENSI_API_KEY, ABSENSI_WEBHOOK_SECRET, password role DB (hex).
(4) Salin 6 PDF dosen dari salinan permanen WhatsApp (lihat verified_facts) ke ~/.eventbemhim/dosen (chmod 700), lengkap dengan SHA256SUMS dan tugas.txt (pdftotext -layout). Salin ~/Downloads/unipi.png ke aset web, sertifikat, dan docs.
(5) Sistem (atas izin user): thinning snapshot TM, jeda stack uji-zetset, matikan auto-install macOS. Catat baseline df, swap, dan jumlah snapshot di PROGRESS.md.
(6) Smoke test berlabel BLOCKING atau FALLBACK; output disanitasi, tanpa curl -v.
  - Tripay (BLOCKING): GET /api-sandbox/merchant/payment-channel, kunci harus valid dan minimal 1 kanal aktif. Kalau 0 kanal, user mengaktifkannya di dashboard.tripay.co.id → Simulator → Merchant → Channel Pembayaran.
  - Tripay (FALLBACK): satu transaction/create Rp10.000 di kanal VA aktif.
  - SMTP (FALLBACK): AUTH tanpa mengirim email, SMTP_SSL 465 lalu 587 STARTTLS, kredensial dari env.
  - Docker (BLOCKING): docker info.
  - Git (BLOCKING): git init -b main; gh auth status (scope repo+workflow); gh repo view daaandiii/eventbemhim --json isPrivate,isEmpty, lalu gh repo create --private bila belum ada, dan BERHENTI bila isPrivate=false; set credential helper gh khusus repo ini; commit pertama, gitleaks, gerbang atribusi, push.
  - Alat: export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_INSTALL_UPGRADE=1 HOMEBREW_NO_INSTALL_CLEANUP=1 HOMEBREW_NO_AUTOREMOVE=1, lalu brew install gitleaks dan --cask drawio, lalu drawio --version (dialog Gatekeeper dijawab sekarang); npx playwright install ffmpeg; cd backend && go version (memicu unduh toolchain 1.27.2).
  - Office (FALLBACK = estimasi docx/layout, render ulang pagi): konversi uji DOCX→PDF dan PPTX→PDF di ~/Library/Containers/com.microsoft.Word/Data/Documents/ebh/ untuk memicu prompt Automation, Grant File Access, dan first-run.
  - Ukur overhead hook dengan mengukur durasi Bash 'true'.
(7) Dead-man switch hanya dengan OK user: dry-run via launchctl kickstart, lalu uji bahwa skrip keluar saat sesi masih hidup.
(8) Jalankan CronList lalu CronCreate watchdog. Tulis PROGRESS.md (T0, H, jam tiap gate), RESUME.md, CLAUDE.local.md, .agent/session-id, dan .agent/orchestrator.pid.
(9) Catat tabel PASS/FAIL/FALLBACK di DECISIONS.md. Setelah semua BLOCKING PASS, user mengetik /goal (teks di §11) lalu tidur.

_Alasan:_ Dari DEVOPS-01/-03/-05/-06/-08/-13/-14/-15 dan AKD-01/-03/-19. Satu prompt izin atau dialog sistem yang tidak terjawab menahan seluruh malam. Kompaksi otomatis sudah terjadi sebelum persetujuan plan. Perintah Word 'get version' tidak mengirim Apple Event, jadi tidak memicu izin Automation.

## §1 Context

(1) Ganti ringkasan 'Yang diminta dosen' dengan rujukan wajib ke docs/KETENTUAN_DOSEN.md. Isinya kutipan verbatim PDF tugas: Panduan Umum, Wajib 1–3, Teknologi, FORMAT LAPORAN, KRITERIA beserta deskripsinya, JADWAL, Ketentuan Presentasi, CATATAN PENTING, blok Kelompok 3, dan baris tabel K3 (Pola Integrasi Kunci: Event/webhook chain, 360-degree view peserta, otomatisasi sertifikat). File ini dibaca setiap kali orkestrator bangun dan oleh semua agen dokumen.
(2) Koreksi: demo live/video ≤5 menit TERMASUK dalam 15 menit presentasi, ditambah 5 menit tanya jawab; semua anggota tampil dengan topik merata; slide ≤15.
(3) Tambahkan:
  - Wajib 1 menyebut sistem mitra 'bukan sekadar data seed di DB yang sama'.
  - Kriteria Arsitektur menilai pemilihan pola (API, event, SSO, CQRS, MDM, dsb.) beserta justifikasinya.
  - Dosen menganjurkan Midtrans/Xendit untuk Kelompok 1 dan 3; plan memakai Tripay atas keputusan user, dijustifikasi lewat ADR.
  - 'Hosting lokal/campus laptop cukup'.
  - Laporan dikumpulkan Minggu ke-9 via email; Kelompok 3 presentasi Minggu ke-11–12 (20 menit termasuk demo).
  - Dosen menulis 4–5 orang per kelompok, sedangkan Kelompok 3 beranggotakan 7. Konfirmasi ke dosen menjadi langkah manual.
(4) Baris Penilaian ditulis lengkap dengan deskripsi tiap kriteria, tidak hanya bobot.
(5) Aturan prioritas: bila teks dosen berbeda dengan keputusan user (NPM vs NIM, Tripay vs Midtrans/Xendit), pakai keputusan user dan jelaskan perbedaannya di laporan.
(6) Identitas akademik sudah terkonfirmasi (lihat verified_facts), tidak perlu ditanyakan lagi.

_Alasan:_ Dari AKD-01, RD02, RD10, RD13. Teks diverifikasi ulang dengan pdftotext pada 2026-10-17. Ketentuan dosen hanya tersimpan di folder tmp WhatsApp yang dikosongkan saat WhatsApp diluncurkan ulang.

## §2 Keputusan (revisi dan tambahan)

(1) Payment: tambahkan ADR docs/adr/0002-payment-gateway-tripay.md. Isinya: dosen mencontohkan Midtrans/Xendit; Tripay dipilih user karena merchant sandbox sudah ada; dibuat interface netral payment.Provider (Channels opsional, Create, Status, ParseCallback) dengan satu adapter, tripay. Jalur ganti vendor = Branch by Abstraction (P4). Adapter Midtrans tidak dibangun malam ini.
(2) Gateway bind default 127.0.0.1. GATEWAY_BIND=0.0.0.0 hanya bila nginx berada di host lain dan ada firewall. Docker Engine ≥28.
(3) Sistem mitra menjadi modul Go top-level absensi/ (go.mod, Dockerfile, migrations, openapi, README 'Sistem Absensi QR (mitra)'), ditambah kontainer absensi-db sendiri dari image postgres yang sama (tanpa unduhan tambahan) di jaringan privat. Core dan mitra hanya berkomunikasi lewat REST dan webhook.
(4) Tenant: tabel organizations dan org_members. Peran global hanya participant dan admin; panitia = anggota org. Data org lain tidak terlihat; akses admin lintas org diaudit.
(5) Istilah NPM di semua tempat (kolom users.npm). PDF dosen menulis NIM.
(6) Kode tiket: 20 byte acak menjadi 32 karakter Crockford base32 (isi QR), ditambah short_code 8 karakter Crockford base32 yang unik global untuk input manual.
(7) Waktu: semua kolom timestamptz UTC, TZ=UTC di kontainer, events.timezone default Asia/Jakarta, tampilan WIB dengan nama hari/bulan Indonesia.
(8) Email: MAIL_DELIVERY=log|sink|smtp (default log semalaman) + MAIL_SMTP_MAX_SENDS=0. SMTP_MODE=auto|ssl|starttls tetap ada.
(9) Sesi: cookie __Host-ebh_rt (refresh) dan __Host-ebh_oauth (alur OAuth); access token hanya di memori SPA.
(10) Verifikasi email dan reset kata sandi memakai kode OTP 6 digit, bukan tautan.
(11) Branding: logo dari ~/Downloads/unipi.png. Banner 'Prototipe tugas kuliah, pembayaran mode sandbox' dan watermark sertifikat 'SPESIMEN, PROTOTIPE TUGAS KULIAH AIS' aktif selama CERT_OFFICIAL=false.

_Alasan:_ Dari RD02, RD10/ARS-07/AKD-21, SEC-01, UX-04, ARS-09/UX-16, UX-08, SEC-05/SEC-07, UX-11, AKD-19, RD18, DEVOPS-09. Kontainer DB terpisah adalah bukti termurah untuk syarat 'bukan DB yang sama' dan database-per-service (P4).

## §3 Arsitektur: diagram, level integrasi, justifikasi pola

(1) Diagram: Internet → Cloudflare (proxied, TLS edge) → nginx existing (TLS origin) → 127.0.0.1:3017 gateway → web/api/absensi. Dua DB terpisah: postgres untuk core, absensi-db untuk mitra.
(2) Ganti baris 'Level integrasi' dengan matriks per titik integrasi, memakai kriteria P5: konsistensi data, isolation, UX, proses lintas, volume, latency.
  - core→Tripay: L2 REST create/detail + callback webhook HMAC (async).
  - worker→absensi: L2 REST PUT passes, idempoten per ticket_ref+version.
  - absensi→core: L2 webhook Standard Webhooks, async + retry.
  - api↔worker: L1 shared DB HANYA di dalam sistem inti, ditambah L2 MQ (outbox→RabbitMQ). Antarsistem tidak berbagi DB karena tight coupling/SPOF (P5).
  - core↔Google: L2 OIDC.
  - Panel: L3 bergaya portlet, yaitu widget 'Pemindaian terbaru, sumber: Absensi' lewat proxy core plus provisioning perangkat dari panel. UI scanner adalah milik mitra dan tidak diklaim sebagai L3.
  - Alur bayar→sertifikat: L4 dengan BPMN to-be.
  Hapus 'ledger' dari L1.
(3) Bounded context diturunkan dari Functional Decomposition 5 langkah (P3) di docs/architecture/decomposition.md. Tabel BC→paket Go menyelaraskan §3 dan §9: Registration & Ticketing = registration+ticket, Notification = mailer, ACL = payment/tripay + absensiclient.
(4) Justifikasi orkestrasi vs koreografi memakai tabel P5. Event internal dikoreografikan; terhadap Tripay dan absensi, core bertindak sebagai koordinator lewat ACL. Kelemahan 'sulit dilacak' ditutup dengan:
  - VIEW v_registration_lifecycle (pending_payment→paid→ticket_issued→pass_synced→attended→certified | expired | refunded);
  - deteksi alur macet per transisi (ambang dari env);
  - correlation_id = registration_id;
  - audit berantai.
  Tidak memakai engine orkestrasi (Temporal/Camunda) karena SPOF dan terlalu berat.
(5) Penolakan ESB merujuk P4 (SPOF, overhead governance, biaya). Siapkan jawaban untuk 'RabbitMQ juga terpusat?': broker hanya merutekan, dan dengan outbox + quorum queue, broker mati hanya menunda.

_Alasan:_ Dari RD07, RD08 (dua vote), ARS-10, dan riset nginx-gateway (domain terbukti di belakang Cloudflare). Konflik antara 'audit trail penting' dan pilihan koreografi wajib dijawab di Bab 3.4.

## §3 Compose & jaringan

(1) Gunakan `name: eventbemhim`. Service: gateway, web, api, worker, absensi, postgres, absensi-db, rabbitmq, plus dua one-shot tanpa profile dan restart:'no':
  - db-init: image postgres, bootstrap role idempoten via psql -v ON_ERROR_STOP=1 dengan password hex dari env;
  - migrate: biner core subcommand migrate dengan DSN owner; ErrNoMigrations dianggap sukses.
(2) depends_on:
  - migrate ← db-init (completed) ← postgres (healthy);
  - api ← postgres + migrate (TIDAK bergantung rabbitmq);
  - worker ← postgres + rabbitmq + migrate;
  - absensi ← absensi-db healthy;
  - gateway tanpa depends_on healthy ke upstream (pakai upstream resolve).
(3) Jaringan:
  - edge: gateway, web, api, absensi; subnet tetap EDGE_SUBNET (default 172.30.17.0/24, gateway .1);
  - core (internal): api, worker, postgres, rabbitmq, migrate, db-init;
  - partner (internal): api, worker, absensi;
  - absensi_db (internal): absensi, absensi-db;
  - egress: api, worker (keluar ke Tripay/SMTP/Google).
(4) Satu-satunya port yang dipublish: ${GATEWAY_BIND:-127.0.0.1}:3017:8080. RabbitMQ 5672/15672/15692 dan Postgres tidak dipublish.
(5) Semua service long-running memakai restart: unless-stopped dan logging json-file max-size 10m, max-file 3. Image buatan sendiri: cap_drop ALL, no-new-privileges, read_only + tmpfs (/tmp; untuk nginx juga /var/cache/nginx dan /etc/nginx/conf.d), pids_limit 256.
(6) Postgres 18.6: volume pgdata:/var/lib/postgresql (BUKAN /data); healthcheck pg_isready -h 127.0.0.1.
(7) RabbitMQ: hostname rabbitmq; conf vm_memory_high_watermark.absolute=384MiB dan quorum_queue.wal_max_size_bytes=64000000; batas memori ±768M; user dari env (bukan guest); healthcheck rabbitmq-diagnostics -q check_port_connectivity.
(8) Profil opsional: observability (Prometheus/Grafana) dan tools (seed, tripaysim).
(9) docker-compose.test.yml memakai `name: ebh-test`, tanpa publish port, ditambah Mailpit (mode sink).
(10) DoD memeriksa `docker compose ps -a`: kedua one-shot harus Exited(0).

_Alasan:_ Dari SEC-03, DEVOPS-09, ARS-12, SEC-15, riset docker-images/rabbitmq-outbox, UX-08. Port yang dipublish Docker melewati ufw. Skrip initdb hanya jalan pada volume kosong. Postgres 18 exit 1 bila volume dipasang di /data.

## §3 Gateway nginx (template)

(1) Base image nginxinc/nginx-unprivileged:1.30.6-alpine3.24 dipin dengan digest. Template di /etc/nginx/templates/default.conf.template, default.conf dihapus, NGINX_ENVSUBST_FILTER=^GW_. Healthcheck memanggil /gw-healthz, yang hanya ada di config hasil render; kegagalan envsubst tidak menghentikan nginx.
(2) resolver 127.0.0.11 valid=10s ipv6=off; tiap upstream api/web/absensi memakai zone dan `server x:8080 resolve`.
(3) Real IP: set_real_ip_from ${GW_TRUSTED_PROXY} (IP gateway jaringan edge) dengan real_ip_header X-Real-IP. X-Forwarded-Proto hanya dipercaya dari proxy tepercaya (map $fwd_proto). X-Request-ID diteruskan bila ada, dibuat bila belum. Semua proxy_set_header di level server.
(4) Rate limit per IP dibuat longgar (Wi-Fi kampus/CGNAT):
  - api 50r/s burst 100;
  - grup auth (login|register|forgot|reset|verify|google) 60r/m burst 30;
  - refresh 120r/m;
  - callback Tripay dari IP whitelist dikecualikan (log-only);
  - scans tidak dibatasi di gateway (dibatasi per device di aplikasi);
  - limit_conn SSE 100/IP;
  - limit_req_status 429 dengan body JSON.
(5) SSE /api/v1/stream: proxy_buffering off, proxy_cache off, gzip off, timeout 1h, proxy_pass_header X-Accel-Buffering.
(6) Header keamanan sekali saja di level server dengan `always`. Permissions-Policy lewat map $uri, camera=(self) hanya untuk /absensi/. CSP berjalan Report-Only dulu dan wajib enforce paling lambat M9. CSP /absensi/ menambahkan 'wasm-unsafe-eval' dan require-trusted-types-for 'script'. gzip_types ditambah application/wasm.
(7) absolute_redirect off; log JSON memakai $uri (tanpa query string).
(8) Diblokir dari publik (return 404): /metrics, /api/v1/webhooks/absensi, /absensi/api/v1/passes, /absensi/api/v1/devices (kecuali /devices/enroll), /absensi/api/v1/webhook-deliveries, /absensi/api/v1/status. Panggilan internal lewat http://api:8080 dan http://absensi:8080.
(9) location /absensi/: proxy_set_header Cookie "" dan proxy_hide_header Set-Cookie.
(10) client_max_body_size 10m, khusus callback 64k.
(11) COULD: host-mode absensi (bila user setuju) dan auth_request untuk /api/v1/admin. Defaultnya trade-off validasi JWT di API dijustifikasi di laporan.

_Alasan:_ Dari riset nginx-gateway, ARS-13/UX-18, SEC-05, SEC-09, UX-05, RD12. Fakta nginx terkait (resolve, proxy_http_version, X-Accel, pewarisan header) ada di verified_facts.

## §3 Dockerfile & image

(1) Pin `name:tag@sha256` untuk semua image (daftar di verified_facts) dan perbarui saat M0 dengan `docker buildx imagetools inspect`. Build web memakai node:24.22.0-bookworm-slim (glibc), bukan alpine.
(2) Build context per layanan (backend/, absensi/, web/, gateway/), masing-masing dengan .dockerignore deny-by-default: .env*, node_modules, .git, *.db, *.rvf*, .claude*, .swarm, graphify-out, .agent, coverage, docs.
(3) Build Go: CGO_ENABLED=0, -trimpath, -ldflags='-s -w', dengan `--mount=type=cache` untuk /go/pkg/mod dan /root/.cache/go-build. Tes integrasi diberi build tag `integration`.
(4) Setiap biner Go punya subcommand healthcheck (GET 127.0.0.1:<port>/healthz). Healthcheck memakai exec form ['CMD','/app/<svc>','healthcheck'] karena distroless tidak punya shell. Worker membuka listener internal :8081 untuk /healthz dan /metrics.
(5) LABEL org.opencontainers.image.vendor=eventbemhim di setiap image, supaya prune bisa difilter.
(6) go.mod `go 1.27.0`. Jangan di atas 1.27.2 karena image builder memakai GOTOOLCHAIN=local.

_Alasan:_ Dari riset docker-images/go-libs/frontend-libs, DEVOPS-10/-11. Tag dan digest dicek ulang di Docker Hub pada 2026-10-17.

## §3 Platform Go (internal/platform)

(1) PUBLIC_BASE_URL wajib di produksi (lokal http://localhost:3017). Semua URL absolut lewat helper Abs(): redirect_uri Google, callback_url dan return_url Tripay, isi email, QR /verify. Flag Secure cookie ditentukan dari skema PUBLIC_BASE_URL, tidak pernah dari r.TLS, Host, atau X-Forwarded-*.
(2) IP klien: chi v5.5.0 middleware.ClientIPFromHeader('X-Real-IP', EDGE_SUBNET) + GetClientIP. middleware.RealIP deprecated. Rate limit aplikasi memakai httprate.LimitBy dengan kunci akun, email, atau device.
(3) http.Server{ReadHeaderTimeout:5s, IdleTimeout:120s}.
(4) Clock interface disuntikkan (untuk sweeper, auto-close, seed). TZ=UTC, pgx ScanLocation UTC, password DSN hex (parser pgx 5.11 ketat seperti libpq).
(5) Paket idfmt (Rupiah 'Rp25.000', 'Sabtu, 24 Oktober 2026, 09.00 WIB'), type Secret dengan LogValue [REDACTED], slog JSON berisi request_id dan correlation_id.
(6) UUID memakai paket stdlib uuid Go 1.27 (NewV7), menggantikan google/uuid. Tambahkan tes round-trip dengan pgx.
(7) Migrasi: goose v3.29 dengan embed FS dan WithSessionLocker, hanya dijalankan service migrate.
(8) Klien HTTP keluar (Tripay, absensi): timeout 10–15 dtk, User-Agent eksplisit, body JSON dibaca pada semua status.

_Alasan:_ Dari bagian (d) riset nginx-gateway, go-libs, ARS-09, SEC-06. Header Host yang bisa dipalsukan membuka celah password-reset poisoning. r.TLS selalu nil di belakang proxy TLS.

## §4a (baru) Adapter Tripay (internal/payment/tripay)

(1) Env: TRIPAY_BASE_URL (default https://tripay.co.id/api-sandbox; produksi https://tripay.co.id/api; jangan payment.tripay.co.id yang 302), TRIPAY_MERCHANT_CODE, TRIPAY_API_KEY, TRIPAY_PRIVATE_KEY, TRIPAY_CALLBACK_URL=${PUBLIC_BASE_URL}/api/v1/payments/callback/tripay, TRIPAY_CALLBACK_IP_ALLOWLIST (kosong = log-only), TRIPAY_CALLBACK_VERIFY=off|detail (default off), PAYMENT_CHANNELS_ALLOWLIST.
(2) Sign(merchantCode, merchantRef string, amount int64) = hex(HMAC-SHA256(privateKey, merchantCode+merchantRef+strconv.FormatInt(amount,10))). Unit test wajib memakai vektor resmi. Verifikasi callback adalah fungsi terpisah.
(3) Body create dalam JSON:
  - method, merchant_ref (ASCII), amount = Σ price×quantity (satu item tiket, qty 1, sku = slug event);
  - customer_name, customer_email, customer_phone (hanya bila kanal mewajibkan), order_items;
  - callback_url per transaksi, return_url, expired_time absolut, signature.
  Simpan raw_create yang sudah diredaksi, plus reference, checkout_url, pay_code, pay_url, qr_string, qr_url, expired_time, fee_*.
(4) Kanal: GET merchant/payment-channel di-cache 5 mnt, lalu difilter active, minimum/maximum, dan allowlist. Harga tiket seed ≥ Rp10.000 agar kanal VA/retail ikut muncul. Status selalu lewat transaction/detail; check-status tidak dipakai.
(5) Decoder toleran tipe: paid_at int|string|null, pay_code string|number, percent number|string, min/max boleh null, merchant_ref/note nullable, is_closed_payment int.
(6) Handler callback:
  - POST saja; MaxBytesReader 64 KiB; io.ReadAll;
  - X-Callback-Signature di-trim, lowercase, hex-decode, lalu hmac.Equal dengan HMAC dari byte mentah;
  - X-Callback-Event harus payment_status;
  - json.Unmarshal dari byte yang sama; tidak boleh ada middleware yang membaca body lebih dulu;
  - payment_callbacks menyimpan raw body bytea, header, IP, signature_valid, UNIQUE(reference,status), dan sha256 body.
(7) Fake Tripay (M8) meniru quirk tipe dan galat HTTP 400 JSON.
(8) cmd/tripaysim mengirim POST dengan Content-Type application/json, X-Callback-Event: payment_status, dan X-Callback-Signature = hex HMAC(body). Body mengikuti struktur resmi, note=SIMULATED-tripaysim. Tersedia flag skenario EXPIRED/FAILED/REFUND, nominal salah, dan replay 3×.

_Alasan:_ Dari riset tripay-docs dan tripay-crosscheck. Vektor signature dihitung ulang dengan openssl pada 2026-10-17. Contoh Node resmi Tripay yang meng-encode ulang JSON terbukti salah.

## §4b (baru) Mesin status pendaftaran, pembayaran & kursi

(1) registrations.status: pending_payment → confirmed | expired | cancelled; confirmed → refunded. Kolom tambahan: hold_until, confirmed_payment_id, amount_idr (snapshot), certificate_name. Kursi terpakai = pending_payment ∪ confirmed. Unik parsial (event_id, user_id) untuk status aktif; POST ulang mengembalikan registrasi yang sudah ada.
(2) seats.Acquire(tx, eventID): events FOR UPDATE → cek status published dan jendela daftar → COUNT < capacity. Dipakai saat:
  - daftar baru;
  - daftar ulang (mengaktifkan kembali baris expired/cancelled milik user yang sama);
  - event gratis (langsung confirmed + outbox ticket.requested, tanpa payments maupun ledger);
  - PAID yang datang terlambat.
(3) payments.status: CREATING → UNPAID → PAID | EXPIRED | FAILED; CREATING → CREATE_FAILED; PAID → REFUND. Kolom: superseded_at, refund_state, simulated, expires_at, paid_at, provider_ref UNIQUE nullable. Unik parsial (registration_id) WHERE status IN ('CREATING','UNPAID') AND superseded_at IS NULL.
(4) Buat transaksi tanpa memegang lock DB selama HTTP:
  - tx1: kunci registrasi, validasi, INSERT CREATING (merchant_ref 'EBH-'+32 hex UUIDv7), perpanjang hold, audit.
  - HTTP create: timeout 15 dtk; expired_time 45 mnt untuk QRIS/QRIS_SHOPEEPAY/DANA/SHOPEEPAY, 120 mnt untuk kanal lain (env); return_url ${PUBLIC_BASE_URL}/app/pendaftaran/{id}.
  - tx2: UPDATE … SET status = CASE WHEN status='CREATING' THEN 'UNPAID' ELSE status END.
  - 4xx atau success:false → CREATE_FAILED.
  - Timeout, 5xx, atau galat parse → status tetap CREATING; job rekonsiliasi memanggil GET merchant/transactions?merchant_ref=; tidak ditemukan dalam 10 mnt → CREATE_FAILED.
  - Header Idempotency-Key: double-click mengembalikan attempt yang aktif.
(5) Hold: now()+15 mnt saat daftar; setelah attempt dibuat, max(expires_at attempt yang masih bisa dibayar)+15 mnt.
(6) Satu fungsi ApplyProviderStatus dipakai callback, sweeper, dan tombol 'Cek status' (pemilik; throttle 30 dtk). Urutan kunci baku: registrations → payments → tickets → events. Lock tidak pernah dipegang selama I/O jaringan.
(7) Callback PAID (urutan pengecekan):
  - event batal → refunds(event_cancelled);
  - registrasi pending → confirmed + ledger (ticket_income = amount pesanan, fee = fee_merchant) + outbox ticket.requested;
  - registrasi expired/cancelled → seats.Acquire; berhasil → confirmed + audit payment.late_accepted; penuh → refunds(late_payment_full);
  - sudah confirmed lewat payment lain → refunds(duplicate_payment).
  Setiap PAID terverifikasi dicatat di ledger.
(8) EXPIRED/FAILED hanya mengubah payment terkait. REFUND: payment→REFUND, refunds completed, reversal ledger; bila payment ini confirmed_payment_id dan tiket belum dipakai → registrasi refunded + tiket void + outbox ticket.revoked.
(9) Cek nominal: total_amount − fee_customer == amount, dan amount_received == total_amount − total_fee. Fee sandbox ditanggung merchant (catat di DECISIONS.md).
(10) Balasan callback:
  - 200 success:true untuk diproses, duplikat, transisi usang, dan merchant_ref tak dikenal (disimpan sebagai orphan);
  - 401 success:false bila signature salah;
  - 5xx success:false untuk galat transien.
(11) Sweeper worker (tiap 1 mnt, pg_try_advisory_lock):
  - tx pendek: SKIP LOCKED LIMIT 50;
  - transaction/detail dipanggil di luar tx (≤10 dtk);
  - masih UNPAID → perpanjang 5 mnt, batas keras expires_at+60 mnt → EXPIRED + needs_review;
  - registrasi expired hanya bila tidak ada attempt CREATING/UNPAID;
  - provider seed dan payments.simulated dilewati.
(12) Refund minimal (MUST): aksi panel 'Tandai sudah dikembalikan' dengan catatan wajib, menghasilkan reversal ledger dan audit.
(13) Pembatalan oleh peserta hanya untuk pending_payment tanpa attempt aktif, atau registrasi gratis sebelum event mulai. Pembatalan event oleh panitia (MUST) hanya bila 0 confirmed.
(14) SHOULD: 'Ganti metode' (superseded_at + peringatan bahwa kode lama masih aktif).
(15) Tes wajib: PAID setelah expired (kursi masih ada/penuh), dua PAID, create timeout lalu PAID untuk attempt CREATING, tx2 terlambat tidak menurunkan status, REFUND sebelum/sesudah hadir, replay 3× = 1 efek, sweeper saat Tripay down, paralel tanpa deadlock.

_Alasan:_ Dari ARS-01, ARS-02, UX-02 (masing-masing dua vote), UX-10, ARS-15. Tripay tidak punya API cancel/refund, dan callback diulang tiap 2 menit maksimal 3×.

## §4c (baru) Tiket → pass mitra (sinkron berbasis state)

(1) Kolom tickets: registration_id UNIQUE, code (isi QR, tidak pernah di-log), short_code char(8) UNIQUE global, status issued|used|void, version (naik saat terbit, void, erase, atau jadwal event berubah), absensi_synced_version. 'Siap dipindai' diturunkan dari absensi_synced_version ≥ version.
(2) Kontrak mitra: PUT /absensi/api/v1/passes/{ticket_ref} dengan body {event_ref, pass_code, short_code, valid_from, valid_until, status active|revoked|erased, version}.
  - Upsert hanya bila version lebih besar; versi ≤ yang tersimpan → 200 berisi versi tersimpan.
  - revoked/erased disimpan sebagai tombstone (erased mengosongkan kode).
  - PUT tidak pernah mereset used_at.
  - DELETE dihapus dari kontrak.
  - GET passes?event_ref=&after= dipakai untuk melihat drift.
  - Mitra hanya menyimpan sha256(pass_code) dan short_code.
(3) Consumer absensi-sync (bind ticket.issued, ticket.revoked, registration.cancelled, user.erased) memanggil syncTicket(id): baca state terkini lalu PUT. Bila sukses, satu tx: absensi_synced_version = GREATEST(...); pada sinkron pertama, outbox pass.registered dikirim sekali. Requeue DLQ menjadi aman.
(4) Sweeper tiap 30–60 dtk menyinkronkan tiket yang tertinggal, tanpa bergantung pada DLQ. Tombol 'Sinkronkan ulang gerbang' di panel (diaudit) dan re-PUT otomatis saat gate dibuat.
(5) Email 'tiket siap' diikat ke pass.registered dengan dedupe_key <ticket_id>:ticket_ready. Sebelum itu UI menampilkan 'Tiket terbit, sedang didaftarkan ke gerbang'.
(6) Korelasi lintas sistem memakai ticket_ref; kolom tickets.absensi_pass_id dihapus.
(7) Tes: revoke lalu create basi tidak menghidupkan pass; absensi mati lalu sweeper memulihkan; PUT versi lebih tinggi tidak mereset used_at; erase menghasilkan tombstone tanpa PII.

_Alasan:_ Dari ARS-03 (dua vote). Antrean retry dan redelivery RabbitMQ bisa membalik urutan pesan; dengan DELETE, pass yang sudah dicabut bisa hidup lagi.

## §4d (baru) Gerbang & pemindaian

(1) Perangkat terikat ke event. Panel → core → POST /absensi/api/v1/devices {event_ref, label, valid_from, valid_until}, membalas {device_id, enroll_token} (sekali pakai, TTL 15 mnt). Panel menampilkan QR, tautan /absensi/pasang#t=<token>, dan kode 8 karakter. HP menukarnya lewat POST /devices/enroll dan menerima token perangkat 32 byte (disimpan hash di server; di HP di sessionStorage). GET/DELETE devices mencabut seketika. Saat event.closed, perangkat event itu dicabut.
(2) POST /absensi/api/v1/scans {client_scan_id (UUID), code | short_code, scanned_at}. Server menentukan entry_method (kamera/manual). Urutan dalam tx:
  - cek (device_id, client_scan_id); bila ada, kembalikan hasil tersimpan dengan replayed:true;
  - bila baru: UPDATE passes SET status='used' … WHERE code_hash=$h AND event_ref=<event perangkat> AND status='active' AND now() di jendela RETURNING;
  - 0 baris → klasifikasikan penyebabnya;
  - unik parsial scans(pass_id) WHERE result='valid'.
(3) Semua hasil dibalas HTTP 200 dengan field result; 4xx hanya untuk request rusak atau kunci tidak sah.
  - VALID;
  - ALREADY_RECORDED: perangkat sama ≤30 dtk, tampilan netral;
  - DUPLIKAT: 'Sudah dipakai pukul 09.12 WIB di {label}';
  - SALAH_EVENT; DICABUT;
  - BELUM_DIBUKA/KEDALUWARSA: pakai scanned_at bila selisih dengan received_at ≤6 jam dan maju ≤2 mnt;
  - TIDAK_DIKENAL: 'arahkan ke meja panitia';
  - INVALID_FORMAT.
(4) Normalisasi Crockford: huruf besar, buang spasi/strip, O→0, I/L→1, tolak U. Input manual yang gagal dibatasi 10/mnt/perangkat (lalu 429); input sukses tidak dibatasi. Rate limit per device key 3 r/s.
(5) UI scanner (vanilla JS via go:embed):
  - state machine: deteksi dijeda selama submit; kode sama ≤10 dtk → toast netral;
  - timeout 5–6 dtk → antrean localStorage, dikirim ulang dengan id yang sama (backoff + jitter, dan saat event online);
  - label 'MENUNGGU SINYAL, belum terverifikasi' berwarna netral, bukan kuning;
  - VALID kembali ke kamera setelah 1,5 dtk; galat harus diketuk; aria-live assertive;
  - Wake Lock diminta ulang saat halaman terlihat; getUserMedia ulang bila track ended; <video playsinline muted autoplay>; facingMode environment;
  - BarcodeDetector native hanya bila getSupportedFormats() memuat qr_code; selain itu ponyfill barcode-detector@3.2.2 (IIFE) + zxing-wasm@3.1.3 reader.wasm di-host sendiri (prepareZXingModule dengan fireImmediately + locateFile), tanpa CDN;
  - DOM hanya lewat textContent/createElement;
  - izin kamera ditolak → instruksi + input kode pendek.
(6) Tidak ada penerimaan offline: hasil offline tidak pernah ditampilkan sebagai VALID.
(7) Tes: replay id = 1 efek; dua scan paralel → satu VALID; kode pendek; normalisasi; gagal ke-11 = 429; antrean yang tersinkron setelah ends_at tetap VALID.

_Alasan:_ Dari UX-04, UX-05, UX-12, SEC-08, SEC-09, SEC-05, ARS-17, riset pdf-qr. Kode 32 karakter praktis tidak mungkin diketik di gerbang, dan respons yang hilang akan menghasilkan 'SUDAH DIPAKAI' palsu.

## §4e (baru) Webhook absensi → core

(1) Ikuti Standard Webhooks:
  - header webhook-id (tetap sama antar-retry), webhook-timestamp (diperbarui tiap percobaan), webhook-signature 'v1,<base64 HMAC-SHA256(secret, id.timestamp.body)>';
  - rotasi secret = kirim dua tanda tangan dipisah spasi;
  - core: toleransi ±5 mnt, hmac.Equal, dedupe lewat inbound_webhooks(source, webhook_id) PK.
(2) Event scan.accepted dan scan.rejected. Body: ticket_ref, scan_id, client_scan_id, event_ref, scanned_at, received_at, device_label, entry_method, result, reason.
(3) Core memproses secara sinkron dalam satu tx, tanpa hop inbox→antrean:
  - validasi invarian: tiket milik event itu, status issued, waktu dalam jendela;
  - attendances (UNIQUE ticket_id dan external_scan_id) + tiket used + audit + outbox attendance.recorded;
  - pelanggaran → attendance_rejections + audit, tetap dibalas 2xx;
  - scan.rejected hanya masuk timeline/audit.
(4) Retry di sisi absensi: 10 dtk, 30 dtk, 2 mnt, 10 mnt, 30 mnt, 1 jam, lalu per jam sampai 24 jam → failed. API mitra untuk panel Integrasi: GET webhook-deliveries?status=, POST webhook-deliveries/{id}/retry, GET status.
(5) Endpoint hanya internal (lewat jaringan partner); gateway membalas 404 dari publik.
(6) Tes: core mati (TTL dipadatkan) lalu kehadiran masuk setelah pulih; replay = 1 efek; tiket dari event lain ditolak.

_Alasan:_ Dari ARS-05 dan SEC-08. Bila tanda tangan dibuat saat masuk outbox, semua retry yang lewat 5 menit akan ditolak sebagai replay dan kehadiran hilang. Spesifikasi Standard Webhooks diverifikasi 2026-10-17.

## §4f (baru) Penutupan event & sertifikat

(1) events.status: draft|published|closed|cancelled. Penutupan:
  - manual lewat dialog informatif yang tidak memblokir: 'N hadir akan menerima sertifikat', 'M tidak hadir', 'K nama perlu dicek', 'tiket belum tersinkron', 'Lihat pratinjau'; atau
  - otomatis saat ends_at+close_grace (per event): worker UPDATE … WHERE status='published' … RETURNING + outbox dalam tx yang sama.
  Keduanya tetap menerbitkan sertifikat otomatis (syarat dosen).
(2) Consumer certificates bereaksi pada event.closed (fan-out certificate.requested per peserta hadir) DAN pada attendance.recorded bila event sudah closed. Idempoten lewat certificates UNIQUE(registration_id); hanya untuk registrasi confirmed.
(3) Nama di sertifikat: registrations.certificate_name diisi dari profil/klaim Google.
  - Validasi NFC, 3–80 karakter; peringatan lunak untuk huruf kecil semua, kapital semua, atau satu kata.
  - Bisa diubah sampai event closed; setelah itu 409 dan tombol 'Ajukan perbaikan nama' (Pasal 30 UU PDP, tenggat 72 jam di panel).
(4) Pengaturan per event: judul (default 'Sertifikat Peserta'), kode org, maksimal 2 penandatangan berupa teks. Pratinjau lewat POST /orgs/{org}/events/{id}/certificate/preview: watermark PRATINJAU, tanpa baris DB, tanpa menaikkan counter, no-store.
(5) Nomor seri `{seq:03}/SERT/{ORG}/{bulan_romawi}/{tahun}`, seq per (org, tahun) lewat INSERT … ON CONFLICT DO UPDATE … RETURNING di tx yang sama. Bulan/tahun dihitung dalam zona Asia/Jakarta. verify_code acak 128-bit (26 karakter base32), terpisah dari nomor seri.
(6) SHOULD: terbit ulang dengan reason_code wajib; nomor seri dan verify_code tetap; certificate_files berversi (bytea hanya untuk versi terbaru); outbox certificate.reissued → email; audit tanpa nilai nama.
(7) PDF: gopdf v0.38.2, A4 landscape 842×595 pt, TTF statis (§7). Nama diperkecil otomatis dengan MeasureTextWidth, maksimal 2 baris. OnGlyphNotFoundSubstitute '?'. QR memakai boombuler dengan quiet zone 4 modul, isi https://bemhim.dandi.biz.id/verify/{kode}. Watermark spesimen selama CERT_OFFICIAL bukan true.
(8) /verify/{code}: hanya nama, event, tanggal, status; X-Robots-Tag noindex; rate limit 30/mnt/IP; og generik.
(9) Tes: webhook 10 mnt setelah close tetap menghasilkan sertifikat; nama 80 karakter muat; replay certificate.requested tidak memakan nomor; dua event dari org sama di bulan sama mendapat nomor berbeda; event yang ditutup 1 Nov 00.30 WIB tercatat bulan XI.

_Alasan:_ Dari ARS-06, UX-03 (dua vote), UX-13, RD14, SEC-14, RD18. Konflik auto-close diputuskan: sertifikat tetap otomatis karena itu syarat dosen, sedangkan dialog hanya informatif.

## §4g (baru) Status perjalanan, view 360 & SSE

(1) Buat fungsi murni DeriveJourney(reg, payment, ticket, attendance, cert, event, now) yang menghasilkan:
  - journey.code: awaiting_payment | ticket_pending (dengan flag delayed bila >120 dtk) | ticket_issued (flag ready_to_scan) | checked_in | certificate_issued | absent | expired | cancelled (+reason) | refunded;
  - next_action {kind, deadline_at}.
  Dikirim lewat GET /api/v1/me/registrations[/{id}], dipakai juga di panel dan 360. Funnel dihitung kumulatif per milestone. Wajib ada tes tabel.
(2) Label UI dua baris (judul + teks bantu), tanpa pemisah '·'. Contoh varian delayed: 'Penerbitan tiket tertunda. Pembayaran Anda sudah tercatat aman, tidak perlu membayar lagi.' QR hanya dirender saat ticket_issued. Animasi kartu tiket dipicu transisi ke ticket_issued, bukan saat PAID.
(3) CTA halaman event menurut keadaan: Masuk untuk mendaftar / Daftar / Daftar gratis / Lanjutkan pembayaran (+tenggat) / Lihat status tiket / Lihat tiket / Unduh sertifikat / Daftar lagi / Kuota penuh / Pendaftaran ditutup.
(4) Polling sebagai jalur utama, hanya membaca DB lokal: refetchInterval berupa fungsi (5 dtk saat awaiting, 2 dtk saat ticket_pending, turun ke 15 dtk setelah ±3 mnt), staleTime 0, refetchOnWindowFocus 'always'.
(5) SSE sebagai akselerator:
  - api membuka satu koneksi AMQP consume-only dengan queue classic server-named exclusive (TTL 60 dtk, max-length 1000), terikat ke whitelist event;
  - payload hanya sinyal invalidasi {type, id, v}; hub merutekan per owner/org; buffer 16;
  - heartbeat ': ping' tiap 20 dtk; header Cache-Control 'no-cache, no-transform' dan X-Accel-Buffering: no; SetWriteDeadline(time.Time{});
  - autentikasi lewat tiket SSE sekali pakai 60 dtk (POST /api/v1/stream/ticket); maksimal 3 stream per user.
(6) Penghitung hadir me-refetch attendance-summary, bukan increment di klien.
(7) View 360 = read model di DB core: kartu status dari tabel sumber, timeline dari audit_log yang difilter subject/org/event dengan badge source_system dan request_id/correlation_id. Tidak ada panggilan ke mitra saat halaman dibuka. SHOULD: tombol 'Cek sinkron mitra' (GET passes/{ref} + transaction/detail, menampilkan selisih).

_Alasan:_ Dari UX-01 (dua vote), ARS-10, ARS-11. Saat worker mati, relay outbox ikut berhenti sehingga SSE diam. Karena itu polling yang menjamin UI tetap benar.

## §4h (baru) RabbitMQ, outbox & ketahanan

(1) Topologi vhost eventbem:
  - exchange eventbem.events (topic, alternate-exchange=eventbem.unroutable), eventbem.unroutable (fanout), eventbem.retry (topic, rk <tier>.<q>), eventbem.requeue (topic, rk *.<q>), eventbem.dlx (direct, rk <q>);
  - quorum queue: ticketing ← ticket.requested; absensi-sync ← ticket.issued/revoked, registration.cancelled, user.erased; certificates ← event.closed, certificate.requested, attendance.recorded; notifications ← pass.registered, certificate.issued/reissued, payment.expired;
  - argumen queue: x-delivery-limit=5, DLX ke eventbem.dlx dengan routing key <q>, x-dead-letter-strategy=at-least-once, x-overflow=reject-publish, x-max-length=100000, x-consumer-timeout 300000 (certificates 600000);
  - tier retry eventbem.retry.10s|1m|10m dengan x-message-ttl (bisa diubah lewat env untuk tes) dan DLX ke eventbem.requeue tanpa routing key; DLQ bernama eventbem.<q>.dlq.
(2) Consumer:
  - Ack setelah commit;
  - galat transien dan eb-attempt<3 → publish salinan ke tier retry (header eb-attempt, eb-origin-queue, eb-last-error tanpa PII; buang x-death) dengan confirm, lalu Ack;
  - galat permanen → publish ke dlx, lalu Ack;
  - JANGAN Nack(requeue) untuk kegagalan (di 4.3 tidak menaikkan delivery-count, jadi loop tanpa batas); Nack(requeue) hanya saat shutdown graceful;
  - processed_messages(consumer, message_id) PK dalam tx bisnis; consumer berbasis state.
(3) Outbox:
  - leader relay tunggal lewat pg_try_advisory_lock pada koneksi dedicated (konstanta tidak bentrok dengan goose 4097083626 dan audit);
  - ticker 1 dtk (NOTIFY opsional); FOR UPDATE SKIP LOCKED LIMIT 100;
  - publish mandatory + persistent, message_id=event_id, correlation_id=registration_id; confirm WaitContext 5 dtk;
  - tidak publish saat NotifyBlocked; baris >7 hari dibersihkan;
  - payload hanya berisi ID.
(4) Koneksi: worker 2 (publish, consume), api 1 (consume, untuk SSE). Satu channel per goroutine, Qos(n,0,false). Reconnect lewat supervisor manual; Config.Recovery (eksperimental) opsional. Prefetch: ticketing 10, absensi-sync 5, certificates 1, notifications 5.
(5) User broker eventbem_app dan eventbem_monitor (tag monitoring) dibuat oleh one-shot rabbitmq-init. Port management tidak dipublish.
(6) Panel DLQ (admin): intip lewat ch.Get + masking + Nack(requeue); requeue = salinan ke eventbem.requeue rk manual.<q> + Ack + audit. Jangan pakai reject_requeue_true.
(7) Circuit breaker per dependensi di worker: 5 gagal beruntun → Channel.Cancel consumer terkait, probe tiap 30 dtk.
(8) Check-in manual di panel (alasan wajib, source='panel', diaudit). SHOULD: sinkronkan ke mitra lewat POST passes/{ref}/checkin.
(9) Monitor invarian (metrik registrations_stuck{stage} + panel):
  - confirmed tanpa tiket >2 mnt;
  - tiket belum tersinkron >5 mnt;
  - CREATING >5 mnt;
  - UNPAID lewat expires_at+grace;
  - event closed, peserta hadir tapi tanpa sertifikat >10 mnt;
  - outbox pending >1 mnt;
  - DLQ >0;
  - webhook failed >0.
(10) scripts/demo/chaos.sh untuk skenario 'stop worker/rabbitmq/absensi lalu pulih' (opsional).

_Alasan:_ Dari riset rabbitmq-outbox (semantik 4.3), ARS-11, ARS-12, UX-13, RD08.

## §5 Model data

DB eventbem:
(1) organizations(id, slug citext, name, short_code, logo); org_members(org_id, user_id PK, added_by, added_at).
(2) users: email citext, full_name, npm (opsional), role participant|admin, email_verified_at, password_hash, token_version, created_via, erased_at, adult_confirmed_at, is_demo.
(3) identities UNIQUE(provider, subject); refresh_tokens(family, hash, replaced_by, rotated_at, revoked); auth_codes(user_id, purpose verify|reset, code_mac, expires_at, attempts, used_at).
(4) events: org_id NOT NULL + UNIQUE(id, org_id), status, starts_at, ends_at, timezone, capacity, price_idr bigint, close_grace, cert_title, cert_signatories jsonb, requires_npm, allow_minors default false, version.
(5) registrations dan payments seperti §4b; payment_callbacks; refunds(payment_id unique, amount, reason, status, method, note, decided_by, completed_at).
(6) tickets seperti §4c; attendances(ticket_id UNIQUE, external_scan_id UNIQUE, source, entry_method, scanned_at, received_at); attendance_rejections.
(7) certificates(registration_id UNIQUE, serial UNIQUE, verify_code UNIQUE, recipient_name, current_version, revoked_at); certificate_files(certificate_id, version, pdf bytea, sha256, reason_code); certificate_counters(org_id, year, last_seq).
(8) ledger_entries: org_id NOT NULL, event_id, amount bigint CHECK>0 + direction, kind, UNIQUE(kind, source_type, source_id), reverses_entry_id UNIQUE NULL; append-only.
(9) consents (append-only) dan privacy_notices.
(10) audit_log, audit_head, audit_checkpoints (§8).
(11) outbox; processed_messages; inbound_webhooks(source, webhook_id PK); email_log (dedupe_key unique, status sent|failed|suppressed, suppress_reason; tanpa body maupun token); VIEW v_registration_lifecycle.
(12) Uang selalu BIGINT rupiah. Waktu selalu timestamptz. FK ke ledger/audit memakai RESTRICT.

DB absensi (kontainer sendiri):
(13) clients(api_key_hash, webhook_url, webhook_secret).
(14) devices(event_ref, label, key_hash, valid_from, valid_until, revoked_at, last_seen_at); enroll_tokens.
(15) passes(ticket_ref PK, event_ref, code_hash UNIQUE, short_code UNIQUE, status, version, valid_from, valid_until, used_at, used_by_device).
(16) scans(UNIQUE(device_id, client_scan_id), pass_id, result, reason, entry_method, scanned_at, received_at; unik parsial (pass_id) WHERE result='valid'); webhook_deliveries.

Hapus: users.nim, tickets.absensi_pass_id, tabel notifikasi (pusat notifikasi berada di luar cakupan).

_Alasan:_ Dari ARS-14, SEC-01, SEC-02, ARS-03..06, UX-03/04/05, riset uu-pdp. Constraint DB adalah penjaga idempotensi terakhir saat aksi manual memicu ulang alur.

## §6 Kontrak API (dibekukan di M0/M1 sebelum track paralel)

Core /api/v1:
(1) auth: register (selalu 202), login, refresh, logout, logout-all, verify-email (POST {email, code}), resend-verification, forgot-password, reset-password (POST {email, code, new_password}), google/login, google/callback.
(2) me: GET/PATCH me, me/registrations[/{id}] (journey + next_action), PATCH me/registrations/{id} (certificate_name), me/tickets, me/certificates, me/export, me/erase, me/consents/{purpose}/withdraw.
(3) Publik: events, events/{slug}, verify/{code}, payments/channels.
(4) Peserta: POST events/{id}/registrations (idempoten), POST registrations/{id}/payments (wajib Idempotency-Key), POST payments/{id}/check, POST registrations/{id}/cancel.
(5) Panitia /orgs/{orgId}/…: dashboard, events[/{id}], events/{id}/{participants, gates, gates/scans, close, certificate/preview, attendance-summary, attendances/manual}, participants/{uid}/360, certificates/{id}/reissue, ledger, ledger/export, refunds, audit.
(6) Admin /admin/…: users, orgs, orgs/{id}/members, system/health, queues, queues/{q}/dlq, queues/{q}/requeue, audit, audit/verify, integrations/flows.
(7) Webhook: payments/callback/tripay (publik); webhooks/absensi (internal). SSE: stream dan stream/ticket.

Absensi /absensi/api/v1:
(8) PUT/GET passes, POST passes/{ref}/checkin (SHOULD), POST/GET/DELETE devices, POST devices/enroll, POST scans, GET scans/recent, GET webhook-deliveries, POST webhook-deliveries/{id}/retry, GET status.
(9) Istilah auth diganti dari 'API key org' menjadi 'API key klien core'. Perangkat memakai header X-Device-Key.

Aturan OpenAPI:
(10) Setiap operasi wajib punya security + x-authz (public | participant | org-member | admin | hmac-tripay | hmac-absensi | core-api-key | device-key). Operasi yang ditampilkan di laporan diberi x-report: true.
(11) Rute didaftarkan lewat helper reg.Handle(method, pattern, policy, h). Tes chi.Walk gagal bila ada rute tanpa policy. Matriks peran diuji untuk anon, participant, panitia-BEM, panitia-HIMA, admin (401/403/404/2xx).

_Alasan:_ Dari SEC-01 (dua vote), SEC-02, UX-01/02/03/12, ARS-03/05/11. Kontrak lama tidak punya pemulihan akun, scoping org, maupun versi pass.

## §7 Frontend: token desain, salinan, halaman, checkout

(1) Token (ditulis ke MASTER.md di M1): primary #0A6370 (warna resmi UNIPI), ring #058A9E, background #F4F6F6, card #FCFDFD, foreground #0E1B1D, muted #E9EEEE, muted-foreground #4B5B5E, border #DCE3E4, input #7A8B8F, destructive #B42318, success #3A7A0C/#EDF5E4, warning #8A5300/#FDF0D5, radius .625rem.
  - Info memakai keluarga primary + ikon.
  - Chart ramp #6FB9C3, #3C9DAA, #13808F, #0A6370, #07464F.
  - Scanner: chrome #0B1416, VALID #2F6B0A, SUDAH DIPAKAI #FFC21A dengan teks #141100, DITOLAK #A8201A, MENUNGGU SINYAL biru-abu netral.
(2) Font self-host via Fontsource:
  - Bricolage Grotesque untuk display (sumbu wght saja, atau statis 700/800);
  - Atkinson Hyperlegible Next untuk body (statis 400/700);
  - Atkinson Hyperlegible Mono hanya di halaman tiket/VA;
  - preload hanya Atkinson 400;
  - sertifikat memakai TTF statis keluarga yang sama + OFL.txt (cadangan: Instrument Serif/Plus Jakarta Sans/IBM Plex Mono);
  - slide memakai Calibri/Arial.
(3) Ikon Phosphor (`npx shadcn migrate icons`). Tombol Google memakai logo G resmi.
(4) Aturan antislop: satu aksen; tanpa em-dash, pemisah 'A · B', atau eyebrow kapital; status selalu ikon + label; data seed diberi label 'Data contoh'; tanpa dark mode (chrome gelap hanya untuk scanner).
(5) docs/design/MICROCOPY.md menjadi sumber tunggal, diturunkan ke web/src/copy/id.ts dan idfmt.
  - Istilah: Masuk, Buat akun, Daftar event, Daftar gratis, Peserta, Panitia, Penyelenggara, NPM.
  - Sapaan 'Anda'.
  - Rupiah 'Rp25.000' (spasi U+00A0 dari Intl dibuang).
  - Input datetime-local ditafsirkan sebagai Asia/Jakarta dan dikirim ISO +07:00.
(6) Halaman baru: /lupa-password, /reset-password, /verifikasi-email (input OTP), /app/pendaftaran/:id (return_url Tripay), /panel/:org/…, /admin/…. Menu Integrasi/health/queue/DLQ pindah ke Admin. Ada pemilih org.
(7) Checkout:
  - kanal = PAYMENT_CHANNELS_ALLOWLIST (default QRIS, BRIVA, BNIVA, MANDIRIVA, BCAVA, DANA, SHOPEEPAY) ∩ active ∩ rentang min/max;
  - urutan grup QRIS → VA → E-wallet; retail disembunyikan (ada biaya Rp3.000 di kasir);
  - tampilkan 'Total bayar Rp…'; dialog konfirmasi 'berlaku sampai {jam} WIB';
  - banner sandbox tetap tampil;
  - steps instruksi Tripay dirender sebagai teks (allow_html=0);
  - pindah ke Tripay lewat window.location.assign (bukan form POST); ikon kanal di-cache lokal.
(8) /login: deteksi in-app browser (Instagram, FBAN/FBAV, Line, TikTok, WhatsApp) → tombol Google dinonaktifkan, tampilkan 'Buka di Chrome/Safari' dan tombol salin tautan.
(9) Tiket: QRCodeSVG level M, marginSize 4, ≥240 px, kode pendek mono di bawahnya. COULD: simpan gambar tiket dan tambah ke kalender.
(10) Tag OG statis di index.html. Poster default berupa sampul tipografis CSS.
(11) Saat ganti rute: fokus ke h1 dan perbarui document.title. @axe-core/playwright di 6 layar kunci. React.lazy untuk /panel/*. JS awal rute publik ≤250 KiB gzip (dicek di CI).

_Alasan:_ Dari riset design-direction, UX-09/11/14/16/17/20, riset frontend-libs, google-oauth. Warna UNIPI dicek di CSS situs kampus 2026-10-17. TTF statis diverifikasi bertipe TrueType (sfnt 0x00010000).

## §7 Frontend: stack & pin versi

(1) web/package.json dipin eksplisit:
  - react/react-dom 19.3.1, vite 8.3.4, @vitejs/plugin-react 6.1.2;
  - typescript ~6.0.3 (BUKAN 7.0.2);
  - react-router 8.4.0 (react-router-dom dilarang);
  - @tanstack/react-query 5.104.3, tailwindcss dan @tailwindcss/vite 4.3.3;
  - react-hook-form 7.90.0 + @hookform/resolvers 5.9.1 + zod 4.6.7 (useForm tanpa generic z.infer);
  - recharts 3.10.1 + react-is 19.3.1, qrcode.react 4.2.0 (named export), openapi-fetch 0.17.0;
  - vitest 5.0.5, jsdom 30.1.3, @testing-library/react 16.3.3 + dom 10.4.2 + jest-dom 7.0.1;
  - msw 3.0.3 (impor dari msw/http);
  - @playwright/test 1.64.1 (project chrome + chromium cadangan);
  - @biomejs/biome 2.5.15 (css.parser.tailwindDirectives:true) sebagai linter dan formatter.
(2) tsconfig tanpa baseUrl; paths '@/*' → './src/*'; strict dan types ditulis eksplisit.
(3) Init shadcn: `npx shadcn@4.22.0 init -t vite --base radix`. Jangan pakai CLI global shadcn-ui.
(4) Codegen tipe dijalankan terisolasi: `npx -y -p typescript@5.9.3 -p openapi-typescript@7.13.0 openapi-typescript …`; hasilnya di-commit.
(5) .nvmrc 24; engines '^24.15.0 || >=26'; npm satu-satunya package manager. Selalu instal dengan versi eksplisit, jangan @latest.

_Alasan:_ Dari riset frontend-libs, diverifikasi ulang di registry npm 2026-10-17: typescript@latest = 7.0.2 tanpa API; typescript-eslint menerima TS <6.1.0; react-router-dom latest = 7.18.4.

## §8 AuthN & AuthZ

(1) Verifikasi email dan reset kata sandi memakai OTP 6 digit di tab yang sama (autocomplete one-time-code, inputmode numeric), TTL 10 mnt, maksimal 5 percobaan. Disimpan sebagai HMAC(AUTH_CODE_KEY, user|purpose|code). Kirim ulang dibatasi 3/jam/alamat. Tidak ada tautan yang terkonsumsi lewat GET. Verify dan reset tidak membuat sesi.
(2) Register selalu 202. Email yang sudah terdaftar mendapat email 'akun sudah ada' dan akunnya TIDAK diubah. Login gagal memakai pesan generik + hash argon2 dummy. Throttle per akun 10 gagal/15 mnt (sementara). Akun belum terverifikasi tidak bisa login; sweeper menghapusnya setelah 7 hari.
(3) Hash password: x/crypto argon2.IDKey format PHC, m=64MiB, t=1, p=2 (eksplisit), dibandingkan dengan ConstantTimeCompare.
(4) JWT HS256 dengan kid. JWT_SIGNING_KEYS berisi kunci ≥32 byte; kunci pertama menandatangani. Parser: WithValidMethods, WithIssuer, WithAudience, WithExpirationRequired, WithLeeway 30 dtk. Klaim hanya sub + tv; middleware memuat user per request untuk tv, status, admin efektif, dan keanggotaan org.
(5) Refresh token: __Host-ebh_rt (HttpOnly, Secure, SameSite=Lax, Path=/; nama bisa diubah untuk dev). Rotasi + deteksi reuse dengan jendela 20 dtk. Logout-all dan reset → semua family dicabut + tv dinaikkan. SPA: single-flight refresh lewat navigator.locks + BroadcastChannel.
(6) Google OIDC (go-oidc v3.21.0, x/oauth2 v0.37.0):
  - scope openid email profile, tanpa offline access;
  - state + nonce + PKCE S256 dalam cookie __Host-ebh_oauth terenkripsi AES-GCM, Max-Age 600, SameSite=Lax;
  - prompt=select_account; nonce dicek manual;
  - provider di-lazy-init; GOOGLE_ISSUER bisa di-override untuk tes;
  - redirect_uri diambil dari PUBLIC_BASE_URL.
(7) Kebijakan link akun:
  - sub sudah ada → login;
  - email belum ada dan email_verified → buat user baru;
  - akun dengan password tanpa identitas Google → wajib login dengan password dulu (atau reset OTP), baru ditautkan;
  - akun belum terverifikasi dengan email sama → diambil alih (password dihapus, sesi dicabut, audit);
  - email_verified=false → ditolak;
  - setiap penautan mengirim email notifikasi + audit auth.google.linked;
  - klaim picture tidak disimpan;
  - return_to hanya boleh diawali /app, /panel, atau /events (tolak '//', backslash, karakter kontrol, panjang >512).
(8) Admin efektif = email ada di ADMIN_EMAILS DAN sudah terverifikasi, dievaluasi per request, tidak bisa diberikan dari panel.
(9) AuthZ org: RequireOrgMember dicek ke DB; fungsi repository panel wajib menerima orgID; objek org lain → 404; akses admin lintas org diaudit. View 360 untuk panitia hanya untuk peserta event org itu, email dimasking, setiap pembukaan diaudit.
(10) http.CrossOriginProtection + AddTrustedOrigin(PUBLIC_BASE_URL), tanpa host absensi.
(11) Tes: IDOR, lintas org, BFLA, register dengan email yang sudah ada, refresh paralel, reuse lewat 20 dtk, admin dicabut dari ADMIN_EMAILS.

_Alasan:_ Dari SEC-01, SEC-02, SEC-07, UX-11, riset google-oauth/go-libs. OTP dipilih karena tidak bisa dikonsumsi pemindai tautan (Safe Links), tetap jalan di in-app browser, dan memenuhi syarat SEC-02 (tidak ada GET berefek, sekali pakai, hash, TTL).

## §8 Audit trail (rantai MAC)

(1) Kolom audit_log:
  - seq bigint PK tanpa celah, ts, kid;
  - actor_type, actor_id, source_system (core|tripay|absensi|google-oidc|smtp|panel|seed|worker:<nama>);
  - action, entity_type, entity_id, subject_user_id, org_id, event_id, request_id, correlation_id;
  - ip_trunc (/24 untuk IPv4, /48 untuk IPv6);
  - details_text (JSON kanonis berisi ID/nama field saja, tanpa PII);
  - details jsonb GENERATED ALWAYS AS (details_text::jsonb) STORED;
  - prev_mac UNIQUE, mac.
  Tanpa FK. Indeks per subject, org, event, dan entity.
(2) Serialisasi lewat tabel audit_head(id=1, seq, last_mac). Helper db.InTx mem-flush buffer audit sebagai pernyataan TERAKHIR sebelum COMMIT:
  - UPDATE audit_head SET seq=seq+$n RETURNING seq, last_mac;
  - hitung MAC berurutan di Go;
  - INSERT baris audit;
  - UPDATE audit_head SET last_mac.
  Hanya di READ COMMITTED; jangan pakai FOR UPDATE pada baris ekor. Event keamanan yang gagal (mis. login gagal, signature salah) ditulis di tx terpisah.
(3) mac = HMAC-SHA256(AUDIT_HMAC_KEY[kid], json.Marshal([seq, ts.UnixMicro(), actor_type, actor_id, source_system, action, entity_type, entity_id, subject_user_id, org_id, event_id, request_id, ip_trunc, details_text, hex(prev_mac)])), dengan ts = time.Now().UTC().Truncate(µs). Satu fungsi canonicalPayload dipakai saat append dan verify. Kunci hanya ada di env api/worker; proses menolak start bila kunci kosong.
(4) Trigger BEFORE UPDATE/DELETE (row) dan BEFORE TRUNCATE (statement) melempar RAISE. Role app hanya punya INSERT dan SELECT.
(5) Jangkar: log stdout per append; worker menulis audit_checkpoints tiap 1 mnt atau tiap 50 entri. /admin/audit/verify mengembalikan valid_until_seq, first_broken_seq, head, dan status checkpoint; gauge audit_chain_valid.
(6) Aktor diturunkan dari kredensial yang terautentikasi, tidak pernah dari body.
(7) Di laporan sebut 'tamper-evident'.
(8) Tes: 2 pool × 50 goroutine; role app kena 42501; superuser DISABLE TRIGGER lalu UPDATE terdeteksi tepat; ekor yang dipotong terdeteksi lewat checkpoint; round-trip di TZ=Asia/Jakarta; rollback tidak meninggalkan celah.

_Alasan:_ SEC-04 dan ARS-04 (masing-masing dua vote) digabung. Konflik 'hash dihitung di SQL' vs 'HMAC di Go' diputuskan ke HMAC di Go dengan kanonikalisasi ketat, karena kunci di luar DB membuat rantai tidak bisa dihitung ulang oleh pemilik DB. Membaca ekor lalu INSERT di READ COMMITTED menghasilkan fork.

## §8 DB least privilege & rahasia

(1) db-init membuat role eventbem_owner (NOSUPERUSER, pemilik DB eventbem) dan eventbem_app (LOGIN), menjalankan REVOKE ALL ON DATABASE FROM PUBLIC, dan GRANT CONNECT ke app.
(2) Migrasi 00001 (sebagai owner): ALTER DEFAULT PRIVILEGES untuk tabel dan sequence ke app; CREATE EXTENSION citext. Setelah tabel dibuat: REVOKE UPDATE, DELETE, TRUNCATE ON audit_log, ledger_entries FROM app. Di tabel append-only tidak memakai ON CONFLICT DO UPDATE atau FOR UPDATE.
(3) Superuser hanya dipakai di service postgres dan db-init. trust auth dilarang. api/worker memeriksa NOT rolsuper saat start. pool_max_conns: api 10, worker 6.
(4) Absensi memakai kontainer DB sendiri dan menjalankan goose saat start dengan DSN miliknya.
(5) Rahasia per service ditulis eksplisit di environment, tanpa env_file bersama:
  - api: TRIPAY_*, GOOGLE_*, JWT_SIGNING_KEYS, AUDIT_HMAC_KEY, AUTH_CODE_KEY, OAUTH_COOKIE_KEY, ABSENSI_API_KEY, DSN app;
  - worker: SMTP_*, DSN app, AMQP, ABSENSI_API_KEY, kunci Tripay untuk detail, AUDIT_HMAC_KEY;
  - absensi: DSN absensi, webhook secret, hash API key klien;
  - web dan gateway: tanpa rahasia.
(6) Kode tiket, device key, dan token tidak pernah di-log atau ditaruh di query URL. Validasi config hanya lewat `docker compose config -q` dan `/app/api config check` (mencetak nama variabel yang hilang saja).

_Alasan:_ Dari SEC-03 (dua vote) dan SEC-06. Pemilik tabel bisa DISABLE TRIGGER, dan TRUNCATE tidak memicu trigger DELETE.

## §8 UU PDP

(1) Dasar hukum: UU 27/2022 berlaku penuh sejak 17-10-2024. PP 33/2026 berlaku 16-01-2027 dan belum ada di JDIH resmi, jadi laporan merujuk pasal UU. Lembaga PDP belum terbentuk.
(2) Consent:
  - checkbox wajib tidak tercentang, terpisah dari S&K, berbahasa Indonesia;
  - menyebut data (nama, email, NPM bila diminta, nomor HP hanya bila kanal pembayaran mewajibkan), tujuan, dan versi+tanggal pemberitahuan;
  - consent promosi opsional dan terpisah; checkbox usia ≥18 atau sudah menikah;
  - disimpan di consents (append-only) + privacy_notices (versi + sha256).
(3) /privasi memuat:
  - pengendali: PDP_CONTROLLER_NAME dan PDP_CONTACT_EMAIL; penyelenggara contoh; operator prototipe;
  - data, tujuan, dasar pemrosesan, retensi, hak subjek;
  - prosesor: Tripay, Google, SMTP mail.dandi.biz.id, Cloudflare (transfer lintas negara, Pasal 56), mitra absensi.
  Ditautkan dari beranda dan /login.
(4) Hak subjek (MUST):
  - me/export: JSON + riwayat pemrosesan dari audit;
  - me/erase: login ulang; mitra diperintah dulu lewat PUT pass erased; users/registrations dianonimkan; certificate_files dihapus; ledger/audit tetap tanpa PII; /verify menampilkan 'tidak tersedia'; email notifikasi;
  - PATCH me; withdraw consent.
  SHOULD: me/restrict, dsr_requests (due_at = +72 jam), pdp_incidents.
(5) Minimisasi:
  - yang wajib hanya nama dan email; tanpa agama, kesehatan, foto, atau tanggal lahir;
  - ke Tripay hanya customer_name dan customer_email (+phone bila wajib); raw_create diredaksi;
  - ke mitra hanya ticket_ref, kode, event_ref;
  - masking di log; scanner tidak menyimpan gambar; allow_minors default false.
(6) Retensi: akun belum terverifikasi 7 hari (MUST). Sisanya didokumentasikan di RETENSI.md.
(7) Dokumen:
  - docs/ops/pdp-incident.md (MUST): templat notifikasi 3×24 jam, Pasal 46;
  - docs/pdp/ ringkas (SHOULD): ROPA, RETENSI, DPIA (pemicu: penggabungan data di view 360, Pasal 34), PROSESOR, COMPLIANCE_MATRIX.
(8) Data demo hanya sintetis.

_Alasan:_ Dari riset uu-pdp, PDP-01, UX-15. TLS bemhim diterminasi di Cloudflare, sehingga Cloudflare wajib tercantum sebagai prosesor.

## §8 Keamanan aplikasi lain & CI

(1) Injeksi:
  - ekspor CSV menetralkan sel yang diawali = + - @ tab CR;
  - sort/filter memakai allowlist kolom; semua nilai sebagai parameter pgx;
  - HTML server dan email memakai html/template;
  - deskripsi event berupa teks polos atau markdown tanpa HTML;
  - DTO per endpoint dengan DisallowUnknownFields (mencegah mass assignment role/org_id/harga);
  - nama dinormalisasi NFC, karakter Cc/Cf dibuang.
(2) Unggahan (logo/poster):
  - hanya PNG/JPEG ≤2 MB; DecodeConfig ≤4096×4096 dan ≤16 MP;
  - di-encode ulang (EXIF dibuang); disimpan bytea + sha256;
  - disajikan dengan nosniff dan CSP 'default-src none; sandbox'; diaudit.
(3) Penyalahgunaan alur:
  - maksimal 2 pending_payment per user; mendaftar wajib email terverifikasi;
  - attempt bayar maksimal 5 per registrasi, 3 request/mnt/user;
  - email per penerima ≤3 per 24 jam; kuota global worker 200/jam;
  - callback dengan signature tidak valid hanya dicatat sebagai counter + sampel 2 KB.
(4) CI:
  - govulncheck (x/vuln v1.9.0), npm audit --audit-level=high --omit=dev, gitleaks seluruh riwayat, go mod verify, npm ci;
  - workflow permissions: contents: read; action dipin ke SHA; paths-ignore docs; timeout 15 mnt; concurrency cancel-in-progress;
  - e2e compose hanya lewat workflow_dispatch.
(5) Dependensi baru di luar daftar pin harus dicatat di DECISIONS.md.

_Alasan:_ Dari SEC-11/12/13/16, DEVOPS-12. Kuota Actions repo privat dipakai bersama repo lain, dan pemakaian diblokir bila habis tanpa metode bayar.

## §8 Observability & panel Integrasi

(1) request_id per hop (gateway → api → outbox → header AMQP → worker → webhook mitra), ditambah correlation_id = registration_id (event_id untuk alur level event) di log, audit, dan AMQP.
(2) Metrik Prometheus di port internal (tidak dirutekan gateway): HTTP, outbox_pending, outbox_lag_seconds, queue depth, webhook_failures, payments per status, registrations_stuck{stage}, email_throttled_total, audit_chain_valid.
(3) readyz api hanya bergantung DB. Broker, absensi, SMTP, Tripay, dan Google ditampilkan sebagai 'degraded' di admin/system/health.
(4) Panel Integrasi (admin): queue/DLQ lewat management API dengan user monitor, intip/requeue, status webhook mitra, alur macet, health per sistem, mode MAIL_DELIVERY, flag TRIPAY_CALLBACK_VERIFY, status least-privilege DB.
(5) Bab 3.6 disusun per pilar logs, metrics, tracing-lite (bukan distributed tracing penuh).

_Alasan:_ Dari RD12, ARS-10/12, riset nginx-gateway dan rabbitmq-outbox.

## §9 Struktur repo & .gitignore

(1) Struktur:
  - backend/: cmd {api, worker, seed, tripaysim, mailtest}, subcommand migrate dan healthcheck;
  - absensi/: modul Go terpisah (cmd, internal, migrations, web/static/vendor berisi ponyfill + wasm + LICENSE, openapi.yaml);
  - web/;
  - gateway/templates/;
  - docs/: KETENTUAN_DOSEN.md, PLAN.md (tanpa email/NPM asli; tulis 'ADMIN_EMAILS (lihat .env)'), architecture/{decomposition, glossary, data-governance, integration-patterns}.md, adr/, api/, design/{MASTER, MICROCOPY}.md, diagrams/*.drawio + png/, laporan/{identitas.example.json, referensi.json, klaim.yaml, metrics.json, constants.json, RUBRIK.md, PEDOMAN_GAYA.md, instrumen-wawancara.md, img/}, slides/{outline.json, timing.md, QA.md, paket-anggota/}, demo/{STORYBOARD.md, naskah.md}, pdp/, ops/{nginx-existing.conf.example, manual-steps.md, runbook.md, watchdog.md, pdp-incident.md, pengumpulan.md}, tools/{package.json, build-laporan.mjs, build-slides.mjs, word2pdf.applescript, check-report.mjs, check-format.mjs, check-claims.mjs, check-refs.mjs}, PROGRESS.md, DECISIONS.md, MORNING_REPORT.md, RESUME.md, GOAL.txt, TEAM.md;
  - scripts/: agent/{env-check, disk-guard, heavy, status, resume-if-stalled}.sh + plist template + pre-push, demo/chaos.sh, verify-dod.sh;
  - THIRD_PARTY_NOTICES.md, .nvmrc.
(2) .gitignore ditambah: agentdb.rvf*, *.rvf, ruvector.db, .claude-flow/, .swarm/, graphify-out/ (wajib), .agent/, CLAUDE.local.md, .claude/*.local.*, .claude/worktrees/, .superpowers/, docs/laporan/identitas.local.json, docs/laporan/final/, artifacts/, *.mp4, *.webm.
(3) Materi dosen dan berkas final ber-NPM tidak di-commit.
(4) Pra-push wajib: grep PII (.agent/pii-patterns.txt) atas `git log --all -p` kosong, gitleaks lulus, gerbang atribusi lulus.

_Alasan:_ Dari ARS-07/RD10, AKD-01..21, RD03, DEVOPS-10, SEC-06. Folder proyek kini sudah berisi artefak plugin (agentdb.rvf, ruvector.db, .claude-flow) yang belum tercakup .gitignore.

## §10 Milestone & paralelisasi

(1) Urutan: M0a (gerbang) → M0 fondasi. M0 mencakup:
  - compose dengan db-init dan migrate;
  - OpenAPI v0 lengkap dengan x-authz;
  - ADR 0001 monolith-first, 0002 Tripay, 0003 waktu, 0004 audit;
  - semua dependensi pin di-front-load ke go.mod lewat file berbuild-tag tools;
  - CI skeleton.
(2) DoD diperketat per milestone sesuai §4 dan §8.
(3) M10 dipecah:
  - M10a draf, paralel sejak M0;
  - M10b final dari tag freeze.
(4) M11 dipecah:
  - M11a: clone bersih → compose → make test/e2e (JSON) → tag freeze;
  - M11b: gitleaks, PII, atribusi → push → MORNING_REPORT.
  DoD dokumen pindah ke M11b.
(5) Paralelisasi:
  - total ≤10 agen aktif (A=4, B=2, C=3, D=1), diatur lewat batching parallel() per potongan di skrip; JANGAN set CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS=16;
  - satu penulis per modul/direktori pada satu waktu; reviewer read-only boleh paralel;
  - berkas bersama hanya diubah orkestrator: compose*, Makefile, ci.yml, openapi.yaml, go.mod/go.sum kedua modul, gateway/**, .gitignore, .dockerignore, CLAUDE.local.md, .claude/**, PROGRESS.md, DECISIONS.md (track menulis ke docs/decisions/<track>.md);
  - agen hanya menguji paket miliknya; docker compose, e2e, dan port 3017 hanya dipakai orkestrator;
  - suite berat lewat scripts/agent/heavy.sh (lockf -k -t pada ~/.eventbemhim/locks/heavy.lock);
  - agen memulai dengan `git status --short`.
(6) Git: agen workflow tidak commit dan tidak push. Orkestrator commit per track dengan path eksplisit atas nama user setelah tes track hijau. Worktree per track hanya cadangan bila terjadi bentrok, dan diuji dulu.
(7) Sebelum meluncurkan run, cek: swap host <90%, memori VM Docker <80%, disk ≥8 GiB.

_Alasan:_ Dari DEVOPS-04 (dua vote), AKD-07, DEVOPS-10/11. Worktree diturunkan jadi cadangan karena modul absensi terpisah + satu penulis per modul + commit berpath oleh orkestrator sudah menghapus sumber bentrok utama (go.mod bersama, go test ./..., port 3017), dan EnterWorktree dari agen tanpa isolation berisiko memindahkan cwd orkestrator.

## §10a (baru) Prioritas & gerbang waktu

(1) T0 = output `date` saat plan disetujui (sekarang ±01:30 WIB, Sabtu 17-10-2026). H = batas pagi (default 07:00 WIB). Semua gate ditulis dalam jam absolut di PROGRESS.md dan tidak digeser; yang dipotong adalah item berprioritas terendah.
  - G1 = T0+0:45: M0 hijau + push.
  - G2 = H−2:30: irisan vertikal hijau lewat API+CLI (daftar+consent → Tripay create → tripaysim → outbox → tiket → PUT pass → scan manual → webhook → hadir → tutup → sertifikat → /verify, beserta audit dan ledger).
  - G3 = H−1:30: FEATURE FREEZE (UI minimal + panel 360/audit/ledger + tes inti).
  - G4 = H−0:30: M10b dokumen final dari kondisi nyata.
  - G5 = H−0:10: M11b + tag demo-ready. Setelah itu boleh lanjut, asalkan main selalu bisa didemokan.
  Bila H−T0 < 4,5 jam, beri tahu user saat persetujuan.
(2) Penegakan:
  - CronCreate one-shot per gate (menit tidak bulat);
  - agen menerima softDeadline/hardDeadline lewat args dan mengecek `date`;
  - run yang lewat gate dihentikan dengan TaskStop, sisanya ditandai DEFERRED;
  - setiap workflow 45–60 mnt.
(3) MUST: compose 1 port; auth password+OTP, JWT/RBAC, org, admin; events; registrasi+consent; Tripay + callback + sweeper + ledger; outbox→RabbitMQ→tiket; mitra absensi terpisah; hadir→sertifikat+/verify; 360; audit+verify; PDP dasar (consent, /privasi, masking, export/erase); tes inti; seed; e2e API; gitleaks; laporan, slide, diagram; MORNING_REPORT bergulir; Google OIDC happy-path + tes fake provider; mailer log/sink + mailtest.
(4) SHOULD: UI Integrasi/DLQ, Playwright penuh, CI, video, ganti metode, check-in manual, reissue/preview sertifikat, refund UI, SSE, docs/pdp lengkap, host-mode (bila disetujui), impor CSV Google Form.
(5) COULD: Lighthouse, observability, OG /e/{slug}, ringkasan LPJ, QR berputar, auth_request, DSR/insiden, kritik desain berulang.
(6) Saat terkena limit: gate tidak digeser. Cek /usage sebelum tahap besar.

_Alasan:_ Dari DEVOPS-07 (dua vote). Skrip workflow tidak bisa membaca jam, dan agen gagal bila limit mingguan baru reset lebih dari 24 jam lagi.

## §10b (baru) Kerangka laporan & anggaran halaman

(1) Aturan umum:
  - batas 20 halaman = seluruh PDF; target ≤19;
  - setiap BAB, Daftar Pustaka, dan Lampiran mulai di halaman baru;
  - judul bab dan subbab persis seperti dosen;
  - dilarang ada Kata Pengantar, Abstrak, maupun Daftar Gambar/Tabel/Singkatan;
  - TOC hanya level 1–2.
(2) Anggaran halaman:
  - Cover 1.
  - Daftar Isi 1.
  - BAB I = 1: 1.1 Latar Belakang (memuat kalimat 'BEM UNIPI dan HIMA Teknologi Informasi dipakai sebagai contoh penyelenggara dalam studi kasus; sistem belum diujicobakan pada kegiatan nyata'), 1.2 Tujuan T1–T5, opsional 1.3 Metodologi ≤⅓ hlm (peta TOGAF ADM ke bab).
  - BAB II = 3: 2.1 Current State (tabel 4 domain EA baseline/target/gap, BPMN as-is, stakeholder kategori P1, RACI ringkas); 2.2 Pain Points (pain → dampak (P3) → akar → ID kebutuhan); 2.3 Kebutuhan FR/NFR terukur.
  - BAB III = 6: 3.1 blueprint 4 domain + layer + L1–L4; 3.2 dekomposisi → BC, context map + ACL, ERD ringkas, coupling/cohesion, governance ≤9 baris; 3.3 tabel stack + alternatif termasuk anjuran dosen + justifikasi Tripay; 3.4 posisi evolusi (P1), ≤8 pola diawali 3 Pola Kunci K3, matriks level, tabel orkestrasi vs koreografi + keputusan, BPMN to-be; 3.5 enam fungsi NIST CSF 2.0 + tabel pasal UU PDP → fitur; 3.6 tiga pilar observability.
  - BAB IV = 4: 4.1 Roadmap (5 fase P3 + TOGAF Fase F + Strangler Fig/Parallel Run sebagai rencana adopsi, tanpa M0–M11); 4.2 Bukti (≤6 screenshot, tabel endpoint x-report, tabel uji dan uji keamanan dari metrics.json, tabel 'di luar kewajiban minimum'); 4.3 Risk Assessment (NIST SP 800-30 kualitatif, 6–8 risiko solusi, mitigasi berlabel Terimplementasi atau Rencana; bukan salinan §15).
  - BAB V = 1: 5.1 Kesimpulan K1–K5 yang menjawab T1–T5; 5.2 Rekomendasi.
  - Daftar Pustaka 1 (IEEE, ≤12 entri).
  - Lampiran 1: URL repo, video, 1 diagram detail, daftar .drawio, pernyataan alat bantu (bila disetujui), tabel peran bila diisi.
(3) Kapasitas teks ±280–310 kata per halaman penuh.
(4) Diagram draw.io bernomor: G2.1, G3.1, G3.2, G3.3, G3.4, G4.1, ditambah 1 di Lampiran. Ukuran font di kanvas × (397 / lebar kanvas px) ≥ 8 pt.
(5) Gerbang check-report:
  - gagal keras bila jumlah halaman >20 (atau >19 bila tidak dirender Word);
  - gagal bila struktur atau judul tidak lengkap/berurutan (deteksi baris pertama tiap halaman, lewati halaman TOC);
  - gagal bila ada bagian terlarang, cover kurang 4 unsur, atau URL repo tidak ada;
  - selisih anggaran per bab hanya memicu peringatan.

_Alasan:_ Dari AKD-01/02, RD05/06/07/09, AKD-11/12/13/16. Bab 2 diberi 3 halaman karena bobot Analisis 15% dinilai dari kedalaman current state.

## §10c (baru) Bukti, klaim, referensi & integritas

(1) metrics.json dibuat oleh `make report-metrics` dari artefak mesin: go test -json + coverprofile, vitest json, Playwright json, status TestSecurity_*, jumlah operasi OpenAPI, source_commit, measured_at.
(2) Angka di laporan hanya boleh berasal dari {{m.*}}, {{c.*}} (constants.json dari konfigurasi/ADR), atau [@id]. Placeholder untuk diisi user memakai [[ISI: …]].
(3) check-claims gagal bila ada klaim empiris tanpa sumber, atau ada perubahan kode setelah tag freeze.
(4) klaim.yaml memetakan klaim → status implemented|partial|simulated|pending_manual|not_implemented → bukti (tes lulus pada FREEZE_SHA). Klaim yang belum implemented dipindah ke 4.1/4.3/5.2 dengan label. Label wajib:
  - Google: 'diuji dengan fake OIDC';
  - Tripay: 'transaksi sandbox nyata + callback ditandatangani tripaysim'.
(5) referensi.json + check-refs:
  - naskah memakai [@id]; generator memberi nomor [n] sesuai urutan IEEE;
  - cek online mengikuti redirect: 2xx = OK, 404/410/DNS = ERROR, 401/403/429/5xx = WARNING;
  - kutipan_pendukung harus ditemukan di sumber; tumpang-tindih ≥10 kata di luar tanda kutip = ERROR;
  - kutipan verbatim maksimal 1 kalimat dan selalu bertanda kutip + [n];
  - peraturan hanya dari JDIH resmi;
  - TOGAF disebut 10th Edition;
  - daftar awal = URL kandidat terverifikasi + materi kuliah P1–P5.
(6) RUBRIK.md memetakan deskriptor kriteria dosen → bukti yang bisa dicek mesin; baris yang bergantung manusia diberi tanda 'celah: tim/user'.
(7) report-shots: project Playwright terpisah, deviceScaleFactor 2, locale id-ID, akun sintetis; huruf efektif ≥6 pt; maksimal 6 gambar.
(8) Integritas:
  - humanizer, stop-slop, dan pass anti-deteksi AI DILARANG untuk laporan, slide, dan naskah;
  - pakai PEDOMAN_GAYA.md (EYD V: istilah asing miring kecuali merek, imbuhan + kata asing bertanda hubung, tanpa 'saya/kami');
  - TEAM.md dan paket-anggota berstatus USULAN; dilarang mengklaim anggota menulis kode atau teks buatan agen;
  - jejak otomasi di repo tidak dihapus maupun disamarkan.

_Alasan:_ Dari AKD-06/07/08/10, RD01 (dua vote), RD04, RD11, RD15, RD16, AKD-15. Plagiarisme bernilai 0; angka yang tidak diukur akan runtuh saat sesi tanya jawab.

## §10d (baru) Slide, tanya jawab & video demo

(1) 15 slide (usulan): 1 Cover (Dandi) · 2 Latar & tujuan (Dandi) · 3–4 Current state & pain points (Rayhan) · 5–6 3.1/3.2 (Haykal) · 7–8 3.3/3.4 + Tripay vs Midtrans/Xendit (Eka) · 9–10 3.5/3.6 (Sobirin) · 11 Demo ≤4:00 + 12 Bukti (Tomi) · 13–14 Roadmap & risiko (Ihza) · 15 Kesimpulan + URL (Dandi). Total 13:50 + cadangan 1:10.
(2) build-slides.mjs (pptxgenjs 4.0.1): LAYOUT_16x9; font Calibri/Arial; aksen 0A6370; ≤30 kata per slide; PNG sama dengan laporan; addNotes berisi nama pembicara + naskah ≤2 kata × detik; nomor slide; tanpa slide hidden atau cadangan.
(3) docs/slides/QA.md berisi 20–25 pertanyaan beserta pemilik jawabannya.
(4) Storyboard (docs/demo/STORYBOARD.md):
  - 0:00 tiga sistem;
  - 0:10 daftar + consent → kanal → instruksi sandbox;
  - 1:00 bayar (lokal: tripaysim + caption 'callback disimulasikan (CLI bertanda tangan HMAC)'; di domain: simulator Tripay) → tiket terbit;
  - 1:30 scan VALID → scan ulang SUDAH DIPAKAI → penghitung naik;
  - 2:15 tutup event → sertifikat → /verify;
  - 2:50 view 360 + request_id;
  - 3:25 ledger/audit + verifikasi rantai + DLQ;
  - 3:55 URL;
  - segmen ketahanan sebagai cadangan.
(5) Rekaman:
  - record-demo.mjs (channel chrome, 1280×720, 25 fps) dijalankan setelah freeze;
  - kamera palsu dari file Y4M QR tiket (browser gate diluncurkan setelah QR diketahui);
  - caption memakai overlay DOM;
  - concat → libx264 crf 20 yuv420p +faststart;
  - ffprobe ≤270 dtk; MP4 disimpan terpisah dari PPTX.
(6) DoD slide: jumlah slide ≤15, tidak ada show='0', total durasi ≤840 dtk. Ekspor PDF lewat PowerPoint hanya gerbang lunak.

_Alasan:_ Dari AKD-04/05/18, RD13/14, UX-07, riset report-tooling. pptxgenjs tidak bisa menanam font, dan slide hidden tetap terhitung sebagai file slide.

## §10e (baru) Seed & data demo

(1) `cmd/seed --demo` (profil tools, wajib DEMO_MODE=true) berjalan lewat domain service dengan port tersuntik:
  - Clock relatif terhadap now;
  - PaymentGateway provider='seed' (merchant_ref SEED-…, tidak pernah menghubungi Tripay);
  - Mailer suppressed.
  Worker memproses outbox sampai outbox_pending=0. Kehadiran Event A masuk lewat API scan dengan device seed. Audit mencatat source_system=seed dengan ts jam nyata.
(2) Isi:
  - org BEM UNIPI dan HIMA TI;
  - Event A: Rp25.000, sedang berlangsung (ends = now + DEMO_EVENT_HOURS=8), kapasitas 150, ±120 registrasi (95 lunas, 87 hadir, 10 menunggu, 15 kedaluwarsa), ledger dengan 2 sponsor, 3 pengeluaran, 1 reversal;
  - Event B: gratis;
  - Event C: berbayar, sisa 2 kursi;
  - Event D: sudah lewat, sertifikat terbit;
  - 1 device;
  - 1 tiket belum tersinkron + 1 pesan di DLQ.
(3) Akun: admin dari ADMIN_EMAILS; panitia demo BEM dan panitia demo HIMA; peserta demo terverifikasi; semua alamat @example.com; kata sandi dari DEMO_PASSWORD (`make demo-accounts`).
(4) `make demo-reset` (wajib DEMO_MODE=true dan CONFIRM=1): stop service → purge semua queue eventbem.* → DROP DATABASE … WITH (FORCE) untuk kedua DB → recreate → migrate → seed → self-check.
(5) Email sintetis (domain RFC 2606) selalu disuppress.
(6) Di M3, uji customer_email @example.com ke sandbox; bila ditolak, pakai TRIPAY_SANDBOX_CUSTOMER_EMAIL.

_Alasan:_ Dari UX-07 (dua vote), UX-08, UX-10, SEC-14. Seed bertanggal tetap cepat basi, dan INSERT langsung membuat 360/ledger kosong.

## §10f (baru) Tooling dokumen

(1) docs/tools: `npm i -E docx@9.11.0 pptxgenjs@4.0.1`.
(2) build-laporan.mjs:
  - halaman 11906×16838 twip; margin kiri 2268, kanan/atas/bawah 1701;
  - run TNR size 24; paragraf line 360 auto, before/after 0;
  - override heading1–6 menjadi TNR 12 bold hitam dengan keepNext/keepLines; H1 rata tengah + pageBreakBefore;
  - nomor bab/caption ditulis literal; caption gambar di bawah dengan paragraf gambar keepNext; caption tabel di atas; baris tabel cantSplit;
  - body justify dengan indentasi 1,25 cm; isi sel tabel spasi 1,0;
  - TOC memakai estimatePageNumbersWith({guess:true}), tanpa updateFields;
  - gerbang cepat layoutDocument: tanpa stoppedAt dan pages ≤19.
(3) Render final lewat Word 16.114 (word2pdf.applescript, dipanggil execFile dengan timeout 180000):
  - lock lewat mkdir;
  - staging di container Word;
  - display alerts none hanya bila Word belum berjalan;
  - urutan: update field → update TOC dan page numbers → compute statistics → save → save as PDF → close.
  Gagal → matikan PID Word yang baru saja dibuka, set WORD_RENDER=unavailable. Tidak pernah dijalankan dari sesi launchd (EBH_NO_OFFICE=1).
(4) LibreOffice HANYA sebagai cadangan. Chrome headless dihapus dari §11 karena tidak bisa membaca DOCX.
(5) Pengecekan: pdfinfo (label A4), pdffonts (TimesNewRoman*), check-format pada DOCX final, TOC berakhir dengan angka, pdftoppm untuk QA visual.
(6) Diagram: `drawio -x -f png -s 2 -b 16 -e`, XML tidak dikompresi, divalidasi dengan xmllint terhadap mxfile.xsd.
(7) identitas.example.json (di-commit) + identitas.local.json (gitignored, diisi dari §2). `make laporan slides` menghasilkan Tugas_Kelompok3_<Nama>.pdf/.pptx; PDF ≤5 MB, PPTX ≤15 MB.

_Alasan:_ Dari AKD-03, AKD-16, AKD-17, riset report-tooling. Heading bawaan docx-js berwarna biru 16/13 pt, dan LibreOffice tidak mengisi nomor halaman TOC.

## §11 Protokol loop

(1) Bypass = PRASYARAT. Sesi diluncurkan dengan --dangerously-skip-permissions sehingga opsi Auto tidak muncul, dan 'manually approve' berarti Manual yang akan macet. Hapus allow-rule cadangan.
(2) Deny di settings.local.json:
  - AskUserQuestion, EnterPlanMode;
  - Read(//Users/dandi/dev/eventbemhim/.env), Read(~/.eventbemhim/**), Read(~/.ssh/**);
  - Bash(sudo *); Bash(git push --force*), Bash(git push -f*), Bash(git push * --force*), Bash(git push * -f*), Bash(git push *+*);
  - Bash(docker system prune*), Bash(docker volume prune*), Bash(docker volume rm*), Bash(docker image prune -a*);
  - Bash(docker compose config), Bash(printenv*);
  - Bash(tmutil deletelocalsnapshots*), Bash(tmutil disable*);
  - Bash(brew cleanup*), Bash(brew autoremove*), Bash(brew uninstall*), Bash(rm -rf ~/.npm*);
  - tool tulis MCP GitHub (push_files, create_or_update_file, delete_file, create_pull_request, merge_pull_request, delete_repository).
  Opsional: hook PreToolUse yang menolak perintah berisi nama proyek lain. Hapus deny AskUserQuestion/EnterPlanMode pagi hari.
(3) CLAUDE.local.md + preamble di setiap prompt agen:
  - dilarang bertanya, masuk plan mode, atau mengakhiri giliran dengan pertanyaan;
  - dilarang mencetak .env atau config;
  - agen tidak push;
  - finishing-a-development-branch tidak dipakai;
  - aksi berisiko hanya oleh orkestrator.
(4) /goal (salinan di docs/GOAL.txt): 'Selesai bila output TERBARU `make dod` setelah commit terakhir menunjukkan setiap butir DoD-MUST §13 PASS, atau BLOCKED-EXTERNAL yang sah (hanya Tripay sandbox, SMTP, GitHub push/Actions, Google Console; dengan pesan galat asli, ≥2 percobaan berbeda, dan pengganti lokal PASS), serta MORNING_REPORT.md mutakhir dan terdorong. Blocker eksternal bukan alasan vonis impossible. Tampilkan `date` setiap giliran. Juga selesai bila `date` ≥ H dan MORNING_REPORT terdorong; atau berhenti setelah 300 giliran.'
(5) Watchdog: jalankan CronList dulu, lalu CronCreate '7,27,47 * * * *' dengan prompt teks biasa 'Watchdog eventbemhim: ikuti docs/ops/watchdog.md; jangan coba menjalankan /goal'. Isi watchdog.md:
  - jangan luncurkan ulang run yang belum ada notifikasinya;
  - macet >40 mnt → hentikan, lalu resumeFromRunId;
  - luncurkan milestone berikutnya;
  - cek gate;
  - jalankan disk-guard check;
  - docker info dengan alarm 20 dtk via perl; gagal 2× → restart Docker Desktop; masih gagal → BLOCKED-DOCKER;
  - goal terhapus → catat GOAL-CLEARED;
  - DoD terpenuhi → MORNING_REPORT, docs/DONE, PushNotification, CronDelete.
(6) Workflow: schema ringkasan ≤2 KB; log lengkap di .agent/runs/<runId>/.
(7) Guardrail:
  - hapus `graphify update .` per perubahan dan `caffeinate`;
  - panggilan eksternal yang diizinkan ditambah: Tripay merchant/transactions, GET referensi/JDIH (≤40 per run), SMTP hanya lewat `api mailtest` (≤2 email);
  - semua perintah brew dengan env HOMEBREW_NO_* diexport.
(8) disk-guard.sh check|clean:
  - ukur FREE, IMPORTANT, dan SWAP;
  - WARN <12 GiB; LOW <9 GiB (jalankan clean + batasi paralel); STOP <6 GiB (lanjut lagi ≥8);
  - urutan clean: image prune berlabel → `buildx prune --max-used-space 3GB` → npm cache clean (jangan sentuh _npx) → go clean -cache;
  - jangan pernah prune volume, mengecilkan disk Docker, atau menyentuh proyek lain.
(9) Hook: bila overhead >5 dtk, nonaktifkan hindsight-memory dan ruflo-core lewat enabledPlugins. Jangan pakai disableAllHooks karena itu mematikan /goal. Pastikan .claude/ralph-loop.local.md tidak ada.

_Alasan:_ Dari DEVOPS-01/-02/-03/-05/-14/-15/-17/-18, SEC-06. Dokumen Claude Code dicek ulang 2026-10-17: deny berlaku di bypass, perintah bawaan tidak dieksekusi dari jadwal, dan menit :00 sebaiknya dihindari.

## §11a Ketahanan (koreksi fakta & dead-man switch)

(1) Koreksi fakta /goal:
  - vonis Impossible dan galat tertentu (autentikasi, kredit habis, overflow konteks yang tak teratasi kompaksi, model tidak tersedia) MENGHAPUS goal;
  - API rate limit, 3× retry gagal, atau hook yang mengakhiri giliran membuat goal paused sampai ada pesan berikutnya (tick watchdog memulai giliran baru);
  - hanya usage limit yang lanjut sendiri;
  - tugas cron dipulihkan saat --continue.
(2) Hapus CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS=16; sesi headless memakai 3.
(3) Dead-man switch:
  - plist dengan EnvironmentVariables PATH=/Users/dandi/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin;
  - panggil claude dengan path absolut; DISABLE_AUTOUPDATER=1; log ke .agent/logs; ProcessType Interactive;
  - liveness dari .agent/orchestrator.pid ($CLAUDE_PID + lstart), atau pgrep -x claude + cwd repo, dengan mengabaikan proses daemon, attach, bg-pty-host, bg-spare, chrome-native-host;
  - lockf; claude dijalankan foreground;
  - CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=3600000;
  - kedaluwarsa keras .agent/deadman.expires (default 12:00 WIB), maksimal 6 run, atau saat docs/DONE/STOP ada → hapus plist + bootout;
  - --settings .agent/headless-settings.json (deny + Edit LaunchAgents, launchctl, ssh, cloudflared; attribution kosong);
  - Office tidak pernah dijalankan dari headless.
(4) RESUME.md:
  - bootout dead-man switch dan hapus plist;
  - hentikan run headless (PID di lock);
  - lanjutkan dengan claude --resume <session-id> atau --continue (yang melewati sesi -p).
(5) scripts/agent/status.sh (read-only) untuk ringkasan pagi.
(6) MORNING_REPORT diperbarui setiap milestone, beserta checklist beres-beres pagi.

_Alasan:_ Dari DEVOPS-02/-04/-08/-16. launchctl getenv PATH kosong. Banyak proses claude non-interaktif yang akan membuat pgrep polos salah deteksi.

## §12 Skill → fase

(1) Dokumen: hapus humanizer/antislop-human. Masukkan humanizer (semua salinan), anthropic-skills:stop-slop, dan langkah anti-deteksi AI ke daftar 'sengaja tidak dipakai untuk karya yang dinilai'. Pemeriksaan bahasa memakai PEDOMAN_GAYA.md ditambah review manusia.
(2) UI: tambahkan antislop-human (skill aksesibilitas, bukan untuk prosa).
(3) Operasional: hapus finishing-a-development-branch. subagent-driven-development hanya boleh dipakai tanpa langkah commit/push. Hapus claude-seo:seo-schema (JSON-LD di luar cakupan).
(4) ui-ux-pro-max:design dan banner-design hanya dijalankan di agen workflow, karena kedua skill itu memanggil AskUserQuestion.

_Alasan:_ Dari RD01 (dua vote), AKD-10, DEVOPS-01, UX-19. Tujuan humanizer adalah 'make it not obviously AI generated', yang bertentangan dengan integritas akademik.

## §13 Definition of Done

Ganti dengan DoD-MUST yang dicek `make dod` (scripts/verify-dod.sh; tabel PASS/FAIL/BLOCKED-EXTERNAL):
(D1) Clone bersih → `compose up --build -d` → service long-running healthy, db-init/migrate Exited(0); port 3017 hanya terbuka di 127.0.0.1.
(D2) healthz 200; SPA, /absensi/, dan /gw-healthz terbuka.
(D3a) E2E lokal: daftar → create → tripaysim → tiket → pass tersinkron → scan → hadir → tutup → sertifikat → /verify; panel 360/audit/ledger tampil; email tercatat di email_log/Mailpit dengan 0 sesi SMTP nyata.
(D3b) Butir eksternal, boleh BLOCKED-EXTERNAL dengan bukti: ≥1 create sandbox nyata; mailtest ≤2 email.
(D4) make test & make e2e hijau dengan output JSON; CI hijau, ATAU terblokir kuota dengan bukti + `make ci` lokal hijau; metrics.json segar.
(D5) gitleaks seluruh riwayat 0; grep PII kosong; tes IDOR/org/BFLA/HMAC/replay/42501/audit-konkurensi lulus; tidak ada temuan critical/high.
(D6) check-report + check-claims + check-refs 0 ERROR; PPTX ≤15 slide tanpa hidden, total durasi ≤840 dtk; nama berkas benar; diagram ter-render; README, manual-steps, dan contoh nginx ada; RUBRIK lengkap. Video ≤270 dtk = SHOULD.
(D7) Gerbang atribusi: semua commit buatan agen atas nama user tanpa trailer (Co-Authored-By/Claude-Session/Generated); main terdorong; MORNING_REPORT berisi status, cara menjalankan, langkah manual, keputusan wajib user, placeholder tersisa, dan daftar BLOCKED.
Item yang butuh tindakan manusia (akses dosen, review anggota, konsultasi) DILARANG masuk §13; tempatnya di §14.

_Alasan:_ Dari DEVOPS-02/-07/-12/-18, RD04, RD03, AKD-02/04/06. Bila DoD memuat item yang bergantung pada manusia atau email nyata berulang, /goal dan dead-man switch tidak akan pernah berhenti.

## §14 Langkah manual user

(1) Cloudflare: SSL Full (strict); sertifikat origin (certbot dengan pengecualian acme-challenge, DNS-01, atau Origin CA); IP Access rule Allow untuk IP callback Tripay, atau matikan Bot Fight Mode; Rocket Loader, Email Obfuscation, dan RUM dimatikan untuk host ini; Cache Rule bypass /api/*; HSTS hanya di satu tempat, dinaikkan bertahap.
(2) nginx existing (contoh di docs/ops):
  - set_real_ip_from rentang Cloudflare + real_ip_header CF-Connecting-IP di server block ini;
  - proxy_http_version 1.1 eksplisit; header Host, X-Real-IP, X-Forwarded-*, X-Request-ID;
  - map $connection_upgrade (cek dulu belum ada);
  - upstream 127.0.0.1:3017 dengan keepalive;
  - location SSE: buffering off, timeout 1h;
  - client_max_body_size 10m; tanpa ssl_stapling; `certbot renew --dry-run`.
(3) Tripay: aktivasi kanal sudah dilakukan di gerbang pra-tidur. Callback URL di dashboard opsional (callback_url dikirim per transaksi). Demo pembayaran: Simulator → Ubah Status → Dibayar, Kirim Callback: Ya. Di produksi set TRIPAY_CALLBACK_VERIFY=detail.
(4) Google Cloud:
  - user type External; daftarkan Authorized domain dandi.biz.id DULU;
  - homepage dan /privasi;
  - redirect URI persis https://bemhim.dandi.biz.id/api/v1/auth/google/callback dan http://localhost:3017/api/v1/auth/google/callback;
  - unduh JSON secret sekarang (hanya tampil sekali);
  - Publish; tunggu 5 mnt sampai beberapa jam.
  (Mengoreksi asumsi bahwa mode Testing membatasi login.)
(5) DNS email: SPF `v=spf1 mx -all`, DKIM 2048-bit. Set MAIL_DELIVERY=smtp setelah review.
(6) Isi identitas.local.json, lalu jalankan `make laporan slides`. Gunakan istilah NPM.
(7) Sebelum pengumpulan Minggu ke-9:
  - akses repo untuk dosen; default tetap privat + undang akun GitHub dosen (kolaborator repo personal selalu mendapat akses tulis; read-only butuh organisasi; repo publik hanya dari snapshot bersih);
  - keputusan pernyataan AI;
  - konsultasi ke dosen: Tripay, kebijakan AI, cara hitung 20 halaman, 7 anggota;
  - tag v1.0-pengumpulan; PDF/PPTX/video diunggah sebagai aset Release + dikirim email (docs/ops/pengumpulan.md).
(8) Rotasi kredensial SEBELUM URL dibagikan ke peserta nyata.
(9) Tim: review lewat akun masing-masing; gladi ≤15:00; konfirmasi pembicara; opsional wawancara panitia; uji di 2 HP dari tautan WhatsApp.
(10) Pagi hari: bootout dead-man switch; hapus deny AskUserQuestion; aktifkan lagi Time Machine & auto-update; `sudo pmset -a disablesleep 0` bila laptop akan dibawa; jalankan lagi uji-zetset.

_Alasan:_ Dari riset nginx-gateway/tripay-docs/google-oauth, PDP-02, RD03/AKD-09 (dua vote), AKD-10/14/17, DEVOPS-15/16. Domain ternyata di-proxy Cloudflare dan origin belum dikonfigurasi.

## §15 Risiko & mitigasi

(1) Tegaskan bahwa §15 berisi risiko eksekusi internal, bukan isi Bab 4.3.
(2) Perbarui baris yang ada:
  - disk menjadi 11 GiB (98%) + snapshot TM → disk-guard + thinning;
  - Mac tidur → SleepDisabled sudah aktif; risiko nyata kini restart karena auto-update dan Docker hang;
  - loop liar → gate waktu + batas H/300 giliran;
  - agen bentrok → satu penulis per modul + heavy.sh;
  - format laporan → anggaran + check-report;
  - Google Testing diturunkan prioritasnya, diganti 'consent hanya menampilkan domain' dan 'Google diblokir di in-app browser'.
(3) Tambah baris:
  - Cloudflare di depan origin (BFM/realip/SSE/cache);
  - prompt izin atau dialog yang menahan loop;
  - kompaksi menghapus kredensial;
  - kuota mingguan;
  - Word TCC;
  - integritas akademik;
  - dosen menolak Tripay/AI/7 anggota;
  - repo privat tidak bisa dibuka dosen;
  - PP 33 belum resmi;
  - trailer atribusi terlanjur terdorong;
  - email massal ke alamat sintetis.

_Alasan:_ Banyak risiko terkonfirmasi yang belum tercatat di §15, dan angka disk di plan sudah usang.

## §16 Hasil verifikasi pra-eksekusi

(1) Isi §16: riset 11 topik + review adversarial 6 lensa (rubrik-dosen, arsitektur-integrasi, keamanan-pdp, devops-otonomi, ux-produk-demo, dokumen-akademik) selesai 2026-10-17.
(2) Temuan terkonfirmasi diterapkan di §0–§15. Fakta terverifikasi disalin ke tabel 'Fakta wajib' di docs/PLAN.md.
(3) Keputusan user yang tertunda dicatat beserta default-nya.
(4) Ubah status plan menjadi 'v2 final'.

_Alasan:_ Bagian ini masih kosong.

## §17 (baru) Di luar cakupan prototipe

(1) Dibuang: pusat notifikasi/bel in-app (diganti kartu status + toast + email), dark mode, waitlist, event multi-sesi atau online/hybrid, tier tiket dan diskon, editor teks kaya, wallet pass, pengingat H-1, survei, JSON-LD, validasi gerbang offline penuh, verifikasi identitas di gerbang, adapter Midtrans (kecuali dosen mewajibkan), host-mode absensi (kecuali disetujui).
(2) Refund otomatis tidak dibuat karena Tripay tidak punya API refund.
(3) Catat juga di DECISIONS.md dan Bab 1 sebagai batasan masalah.

_Alasan:_ Dari UX-19. Loop semalaman tanpa konfirmasi rawan membangun fitur yang tidak menambah nilai demo.

