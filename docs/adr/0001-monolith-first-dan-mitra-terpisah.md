# ADR-0001: Monolith-first modular untuk sistem inti, mitra absensi sebagai sistem terpisah

- **Status:** Diterima
- **Tanggal:** 2026-10-17
- **Terkait:** [ADR-0002](0002-payment-gateway-tripay.md), [ADR-0004](0004-audit-trail-rantai-hmac.md), [decomposition.md](../architecture/decomposition.md), [glossary.md](../architecture/glossary.md), [PLAN.md §2–§3](../PLAN.md#3-arsitektur)

## Konteks

- Kasus Kelompok 3: pendaftaran, pembayaran, absensi, dan sertifikat "jalan sendiri-sendiri" ([KETENTUAN_DOSEN.md](../KETENTUAN_DOSEN.md)).
- Wajib 1 meminta 1 layanan utama (API + database) dan 1–2 sistem mitra mock yang "**bukan sekadar data seed di DB yang sama**". Wajib 2 meminta event/webhook antarlayanan lewat queue.
- P4 membandingkan **Monolith, SOA (ESB), dan Microservices**: monolith mudah dikembangkan oleh satu tim dan cukup di-deploy ke satu server/container; ESB menjadi *single point of failure* dengan governance dan biaya lisensi tinggi; microservices *very loosely coupled* tetapi kompleks secara operasional. Monolith cocok bila domain bisnis sederhana dan tim kecil.
- Tim 7 orang, waktu pengerjaan singkat, target deploy satu server dengan **satu port (3017)** di belakang nginx existing.
- P3 (Functional Decomposition) dan P4 (DDD) menurunkan 9 *bounded context* untuk sistem inti ([decomposition.md](../architecture/decomposition.md)).

## Keputusan

1. **Sistem inti = monolith modular** (modul Go `github.com/daaandiii/eventbemhim/backend`):
   - dua biner dari satu kode: `api` (HTTP `:8080`) dan `worker` (consumer RabbitMQ, relay outbox, sweeper);
   - satu database `eventbem` (Postgres) yang dipakai **hanya** oleh `api` dan `worker`;
   - setiap bounded context adalah paket Go (`auth`, `org`, `events`, `registration`, `ticket`, `payment`, `attendance`, `certificate`, `ledger`, `audit`, `mailer`, `notify`) dengan interface eksplisit; satu context tidak menyentuh tabel context lain secara langsung.
2. **Mitra absensi = sistem terpisah sungguhan**: modul Go sendiri (`github.com/daaandiii/eventbemhim/absensi`), kontainer `absensi` sendiri, database `absensi-db` sendiri, migrasi goose sendiri, UI pemindai sendiri di `/absensi/`.
3. **Tripay = sistem eksternal** yang diakses lewat adapter (Anti-Corruption Layer) di paket `payment/tripay` ([ADR-0002](0002-payment-gateway-tripay.md)).
4. **Antarsistem tidak pernah berbagi database.** Integrasi memakai level L2 (P5):
   - worker → absensi: REST `PUT /absensi/api/v1/passes/{ticket_ref}` dengan API key, idempoten per versi;
   - absensi → core: webhook (format Standard Webhooks, bertanda tangan HMAC) ke `/api/v1/webhooks/absensi`, async + retry;
   - core → Tripay: REST create/detail + callback HMAC.
5. **Di dalam sistem inti** `api` ↔ `worker` memakai shared DB (L1) + **transactional outbox** → RabbitMQ. Event internal dikoreografikan; terhadap mitra dan Tripay, core bertindak sebagai koordinator lewat ACL.
6. Tidak memakai ESB maupun engine orkestrasi (Temporal/Camunda).

## Alternatif yang dipertimbangkan

| Alternatif | Alasan ditolak |
|---|---|
| Microservices penuh (satu service + DB per bounded context) | 9+ service dan DB untuk prototipe tim kecil: beban operasional, transaksi terdistribusi, dan debugging lintas jaringan tidak sebanding dengan manfaatnya (P4: monolith cocok untuk domain sederhana dan satu tim). |
| SOA dengan ESB | P4: ESB menjadi *single point of failure*, governance kompleks, lisensi mahal. RabbitMQ di sini hanya merutekan pesan, tanpa logika bisnis. |
| Absensi sebagai paket di monolith yang sama, memakai DB `eventbem` | Melanggar Wajib 1 ("bukan sekadar data seed di DB yang sama") dan tidak menunjukkan integrasi lintas sistem yang nyata. |
| Absensi memakai DB yang sama dengan skema berbeda | Tetap *shared database* antarsistem (L1 lintas batas sistem); coupling skema dan tidak kredibel sebagai sistem mitra. |
| Engine orkestrasi (Temporal/Camunda) untuk alur bayar → sertifikat | Berat, menambah SPOF baru, dan berlebihan untuk satu alur linear. |

## Konsekuensi

**Positif**
- Deploy sederhana: satu `docker compose up -d`, satu port publik 3017, satu DB inti.
- Konsistensi kuat di dalam sistem inti (transaksi ACID + outbox), sementara batas antarsistem tetap tegas (DB terpisah, kontrak REST/webhook).
- Jalur evolusi jelas: bila suatu context perlu dipisah, gunakan **Strangler Fig** (P4) mulai dari context yang paling terisolasi (mis. Notification atau Certification), karena ia sudah berkomunikasi lewat event outbox.

**Negatif dan mitigasi**
- Sistem inti diskalakan sebagai satu unit. Mitigasi: `api` dan `worker` sudah dipisah prosesnya, sehingga beban HTTP dan beban pemrosesan bisa diskalakan terpisah.
- Disiplin batas paket harus dijaga manual. Mitigasi: review kode, interface per context, dan tes yang memanggil context lewat API publiknya.
- Koreografi "sulit dilacak" (P5). Mitigasi: `correlation_id = registration_id`, `VIEW v_registration_lifecycle`, monitor alur macet per transisi, dan audit berantai ([ADR-0004](0004-audit-trail-rantai-hmac.md)).
