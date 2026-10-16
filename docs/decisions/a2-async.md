# A2-async: outbox relay, RabbitMQ, consumer, mailer, SSE, ops (keputusan default)

Ditulis oleh agen A2-async. Sumber: PLAN.md §4c, §4g, §4h, §8.6 dan plan-delta.md.

## Signature yang berubah

- `outbox.RunRelay(ctx, pool, pub outbox.Publisher, log)`. `pub == nil` berarti relay nonaktif (AMQP_URL kosong) dan hanya menunggu ctx. `outbox.Publisher{PublishOutbox(ctx, Record) error; Blocked() bool}`; adaptornya `mq.OutboxPublisher{P: *mq.Publisher}`.
- `workerapp.Start` membuka `mq.Broker` (2 koneksi: publish dan consume) lewat variabel `workerapp.OpenBroker`. `workerapp.RunConsumers(ctx, *mq.Broker, []mq.Consumer)` sekarang menerima broker, bukan deps.
- `mailer.RunMailtest(ctx, platform.Getenv, *slog.Logger) error` dipanggil subcommand `api mailtest` (wiring di cmd milik A1b, lihat followup).
- `absensisync.Service.SyncTicket(ctx, ticketID)` dan `ResyncEvent(ctx, eventID)` (paksa PUT ulang semua pass event) untuk tombol panel dan re-PUT saat gerbang dibuat.

## RabbitMQ

- Topologi dideklarasikan worker setiap kali tersambung (kedua koneksi). Exchange, quorum queue, DLQ `eventbem.<q>.dlq`, dan tier retry sesuai §4h. Tier retry juga quorum (`x-message-ttl`, DLX `eventbem.requeue` tanpa routing key, `at-least-once` + `reject-publish`). Antrean utama memakai argumen `x-consumer-timeout` (300000, certificates 600000).
- TTL tier bisa diubah lewat `MQ_RETRY_TTLS="10s,1m,10m"` (tepat tiga durasi). Mengubah TTL pada broker yang sudah punya antrean akan gagal PRECONDITION; hapus antrean tier dulu.
- `notifications` juga di-bind ke `user.erased` (email "data dihapus"). Binding `auth.*` mencakup semua event email auth.
- Header aplikasi: `eb-attempt`, `eb-origin-queue`, `eb-last-error` (email dan angka 6 digit disamarkan, maks 200 karakter), `eb-request-id`. Properti AMQP: `message_id` = id outbox, `correlation_id` = correlation_id outbox, `type` = nama event. Header `x-*` dibuang saat salinan dipublish ulang.
- eb-attempt 0, 1, 2 masuk tier 10s, 1m, 10m. Gagal ke-4 (eb-attempt 3) atau galat permanen dipublish ke DLX dengan confirm, lalu Ack. Bila publish salinan gagal, sesi channel ditutup tanpa Ack sehingga pesan kembali dan delivery-count naik (tidak ada Nack requeue kecuali saat shutdown).
- Consumer berbasis state: ticketing memakai `MarkProcessed` di tx bisnis; absensi-sync dan notifications idempoten lewat versi pass dan `email_log.dedupe_key`.
- Relay: leader lewat `pg_try_advisory_lock(0x45424852454C4159)` di koneksi khusus yang di-ping tiap tick. Batch 100 `FOR UPDATE SKIP LOCKED`, berhenti di kegagalan pertama (urutan terjaga, `attempts`/`last_error` dicatat). Tidak publish saat `connection.blocked`. Baris terkirim lebih dari 7 hari dihapus tiap jam.
- Circuit breaker dibuat per consumer (bukan per dependensi; tiap consumer worker hanya bergantung pada satu dependensi luar). Setelah 5 galat transien beruntun, consumer di-cancel dan pesan prefetch dikembalikan dengan Nack(requeue) supaya delivery-count tidak naik (pengecualian yang sama dengan shutdown). Setelah 30 dtk satu pesan menjadi probe: bila gagal, breaker langsung terbuka lagi. Ambang dan jeda bisa diatur lewat `Broker.BreakerThreshold` dan `Broker.BreakerCooldown`.

## Tiket dan pass

- Kode QR: 20 byte crypto/rand jadi 32 karakter Crockford, short_code: 5 byte jadi 8 karakter. Bila terjadi bentrok, `ON CONFLICT DO NOTHING` lalu dicoba lagi (maks 5 kali).
- Status pass diturunkan: erased bila user sudah dihapus atau code NULL. revoked bila tiket void, pendaftaran tidak confirmed, atau event dibatalkan. Selain itu active. Jendela pass: `valid_from = starts_at - 3 jam`, `valid_until = ends_at + close_grace`.
- `pass.registered` diemit sekali lewat `UPDATE tickets SET pass_registered_at = now() WHERE pass_registered_at IS NULL`, hanya bila pass active. Sweeper berjalan tiap 45 dtk (advisory lock `0x4542484142535357`) dan melewati tiket yang dicoba dalam 30 dtk terakhir.

## Mailer

- Dedupe: `INSERT ... ON CONFLICT (dedupe_key)`. Status `sent` atau `suppressed` berarti duplikat dan dilewati. `queued` atau `failed` boleh dikirim ulang.
- Mode log menulis status `suppressed` dengan alasan `delivery_log` (kode OTP tidak pernah di-log). Mode sink memakai MAIL_SINK_ADDR tanpa TLS dan auth. Mode smtp: alamat harus ada di allowlist (alamat persis, `@domain`, atau `domain`). Allowlist kosong berarti tidak ada yang dikirim.
- MAIL_SMTP_MAX_SENDS dihitung dari SEMUA baris `email_log.status='sent'` (konservatif). Slot dipesan atomik dengan `pg_advisory_xact_lock` (status jadi `sent` sebelum kirim, dikembalikan ke `failed` bila gagal).
- Throttle 3 per penerima per 24 jam berlaku untuk templat yang bisa dipicu pihak lain (verify, reset, account_exists, google_linked, mailtest), dihitung bersama. Email transaksional ber-dedupe (tiket, pembayaran, sertifikat, hapus data) tidak di-throttle supaya email sertifikat tidak hilang. Kuota global 200 per jam berlaku untuk semua templat, dan email di atas kuota di-suppress dengan alasan `global_quota`.
- Domain RFC 2606/6761 (example.com/net/org, .example, .test, .invalid, .localhost) selalu suppressed, termasuk di mode sink.
- SMTP_MODE auto: 465 SSL lalu 587 STARTTLS (TLSMandatory). Fallback hanya bila gagal tersambung agar email tidak terkirim dua kali. SMTP_PORT opsional memaksa satu port.
- `email_log.error` disimpan tanpa alamat email. Isi dan token tidak pernah disimpan.
- `user.erased.email_enc` = base64url(AES-256-GCM, kunci `DeriveKey(AUTH_CODE_KEY, "eventbemhim/erased-email")`, AAD = user_id). Produsen memakai `notify.SealErasedEmail`.
- URL di email: `/app/pendaftaran/{registration_id}` (tiket dan sertifikat), `/events/{event_id}`, `/verify/{verify_code}`, `/login`, `/lupa-password`.

## SSE

- `POST /api/v1/stream/ticket` (Participant) menerbitkan tiket kunci `user:<id>`. `POST /api/v1/orgs/{orgID}/stream/ticket` (OrgMember) menerbitkan tiket kunci `org:<id>`. `GET /api/v1/stream?ticket=` (Public, autentikasi lewat tiket). Tiket disimpan di memori proses api (satu instance), TTL 60 dtk, sekali pakai.
- Event: `event: invalidate` dengan `data: {"type","id","v"}`. `id` = ID entitas payload (registration_id, ticket_id, payment_id, attendance_id, certificate_id, event_id), `v` = timestamp pesan dalam ms. Whitelist: ticket.requested/issued/revoked, pass.registered, registration.cancelled, payment.expired, attendance.recorded, certificate.issued/reissued, event.closed.
- Pengumpan AMQP dimulai di `stream.Register` (goroutine latar, context.Background) bila AMQP_URL terisi. Write deadline dimatikan per stream (`ResponseController`).

## Ops (Admin)

- `GET /admin/system/health` di-cache 15 dtk. Isinya status per dependensi (database, rabbitmq lewat aliveness-test management atau TCP, absensi, smtp lewat TCP, tripay, google) dan flag config (MAIL_DELIVERY, TRIPAY_CALLBACK_VERIFY, least-privilege DB dari pg_roles dan hak audit_log).
- `GET /admin/queues` memakai management API dengan user `eventbem_monitor` (RABBITMQ_MGMT_URL, RABBITMQ_MONITOR_PASSWORD). Queue `amq.*` disembunyikan.
- DLQ peek memakai koneksi AMQP singkat: `basic.get` tanpa ack, lalu `Nack(multiple, requeue)`. Payload dimasking: hanya `*_id` bernilai UUID yang ditampilkan. Requeue: salinan ke `eventbem.requeue` rk `manual.<q>` (confirm, eb-attempt direset ke 0), lalu Ack, lalu audit `ops.dlq.requeued` (source_system panel).
- `GET /admin/integrations/flows` menghitung invarian §4h (nilai -1 bila gagal dihitung), status email 24 jam, DLQ, dan webhook gagal mitra.

## Metrik

- `outbox.Collectors()` (outbox_pending, outbox_lag_seconds) dan `mailer.Collectors()` (email_throttled_total) perlu didaftarkan di registry worker (cmd milik A1b).
