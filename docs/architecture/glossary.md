# Glosarium

Istilah mengikuti materi kuliah (P1–P5, dosen Nana Supiana) agar laporan dan presentasi memakai bahasa yang sama dengan dosen. Kolom "Di Eventbemhim" menunjukkan wujud konkret istilah itu di proyek. Lihat juga [decomposition.md](decomposition.md) dan ADR di [`../adr/`](../adr/0001-monolith-first-dan-mitra-terpisah.md).

## Enterprise Architecture (P1, P2)

| Istilah | Arti | Di Eventbemhim |
|---|---|---|
| Enterprise Architecture (EA) | "A rigorous description of the structure of an enterprise, its components, their relationships, and the principles governing its design and evolution" (IEEE 1471, dikutip P1). | Kerangka Bab 3 laporan. |
| 4 domain EA | **Business Architecture** (proses, organisasi, kebijakan, stakeholder), **Data Architecture** (model, alur, standar data, governance), **Application Architecture** (aplikasi, hubungan, API, integrasi), **Technology Architecture** (infrastruktur, jaringan, platform, middleware). | Business: alur panitia dan peserta; Data: skema `eventbem`/`absensi`, audit, ledger; Application: core, absensi, Tripay, Google; Technology: Docker Compose, nginx, Postgres, RabbitMQ, Cloudflare. |
| TOGAF, Zachman, FEAF | Kerangka EA (P1, P2). TOGAF ADM fase C (Information Systems) dan D (Technology) memuat gap analysis per domain. | Rujukan analisis current state vs target di Bab 2–3. |
| Current state / pain points | Kondisi saat ini dan masalahnya. | Google Form + transfer manual + absensi grup WA; rekap dan sertifikat manual. |

## Integrasi sistem (P1, P5)

| Istilah | Arti | Di Eventbemhim |
|---|---|---|
| Integrasi sistem | Menghubungkan sistem, aplikasi, dan data agar berkomunikasi dan bekerja sama secara *seamless* (P1). | Core ↔ Tripay ↔ absensi ↔ Google ↔ SMTP. |
| Single source of truth | Satu sumber data yang dianggap benar, mengurangi redundansi dan konflik (P1, P3, P5). | DB `eventbem` untuk status pendaftaran, pembayaran, tiket, dan sertifikat; absensi menjadi sumber kebenaran data pemindaian. |
| 360-degree view | Pandangan terpadu satu entitas dari semua kanal (P1: "Layanan 360-degree memerlukan data terpadu dari semua channel"). | Halaman peserta untuk panitia: pendaftaran, pembayaran, tiket, kehadiran, sertifikat, aktivitas (`v_registration_lifecycle`). |
| Level integrasi L1–L4 | **L1 Data** (shared DB, replikasi, ETL/ELT), **L2 Aplikasi** (API, message queue, event-driven), **L3 Presentasi** (gabungan tampilan dalam satu UI), **L4 Proses Bisnis** (alur lintas organisasi, BPMN, workflow). L1 menjadi fondasi L2–L4 (P5). | Matriks di [decomposition.md](decomposition.md#level-integrasi-per-titik-p5). |
| Point-to-point → ESB → API → event-driven → serverless | Evolusi pola integrasi (P1). | Proyek memakai API + event-driven. |
| Middleware | Penghubung: ESB, API Gateway, Message Broker (P5). | nginx gateway + RabbitMQ. |
| API Gateway | Pintu masuk tunggal yang merutekan permintaan ke layanan. | Kontainer `gateway` (nginx) di port 3017: `/`, `/api/`, `/absensi/`. |
| Message Broker / queue | Perantara pesan asinkron. | RabbitMQ vhost `eventbem`, quorum queue `ticketing`, `absensi-sync`, `certificates`, `notifications`. |
| Event-driven | Layanan bereaksi terhadap event, bukan dipanggil langsung. | Event `ticket.requested`, `attendance.recorded`, `event.closed`, dll. |
| Webhook | Panggilan HTTP balik dari sistem lain saat sesuatu terjadi. | Callback Tripay; webhook absensi → core. |
| Standard Webhooks | Spesifikasi webhook terbuka: header `webhook-id`, `webhook-timestamp`, `webhook-signature` (`v1,<base64>`). | Format webhook absensi → core. |
| Orkestrasi vs koreografi | **Orkestrasi:** satu controller mengatur alur (mudah dilacak, tetapi SPOF dan bottleneck). **Koreografi:** setiap layanan merespons event secara mandiri (loose coupling, tanpa SPOF, tetapi "sulit dilacak") (P5). | Event internal dikoreografikan; terhadap Tripay dan absensi core menjadi koordinator lewat ACL. Kelemahan pelacakan ditutup dengan `correlation_id`, view lifecycle, dan audit berantai. |
| BPMN | Notasi pemodelan proses bisnis (P5). | Diagram to-be alur bayar → sertifikat (L4). |
| Saga | Rangkaian transaksi lokal yang dikoordinasikan lewat event, dengan kompensasi bila gagal (contoh koreografi di P5). | Kedaluwarsa pembayaran melepas kursi; pencabutan tiket menyinkronkan pass ke absensi. |

## Arsitektur aplikasi dan migrasi (P3, P4)

| Istilah | Arti | Di Eventbemhim |
|---|---|---|
| Functional Decomposition | Memecah sistem kompleks menjadi modul; 5 langkah: identifikasi fungsi utama, pecah sub-fungsi, definisikan interface, evaluasi kohesi & coupling, validasi & ulang (P3). | [decomposition.md](decomposition.md). |
| Kohesi & coupling | Kohesi tinggi = modul fokus satu fungsi; coupling rendah = sedikit ketergantungan antarmodul (P3). | Paket Go per bounded context, komunikasi lewat interface/event. |
| Monolith / SOA / Microservices | Tiga gaya arsitektur (P4): satu codebase; layanan via ESB; layanan kecil independen dengan DB sendiri. | Monolith modular untuk inti, mitra terpisah ([ADR-0001](../adr/0001-monolith-first-dan-mitra-terpisah.md)). |
| ESB (Enterprise Service Bus) | Middleware pusat untuk routing, transformasi, orkestrasi (P4); kelemahan: SPOF, governance kompleks, lisensi mahal. | Tidak dipakai. |
| Bounded context | Batas konteks bisnis yang jelas; tiap context punya model sendiri (DDD, P4). | 9 context, lihat tabel di [decomposition.md](decomposition.md#hasil-bounded-context--paket-go). |
| Ubiquitous language | Bahasa yang sama antara tim bisnis dan teknis di dalam satu context (P4). | Istilah "pendaftaran", "tiket", "pass", "pemindaian", "sertifikat" dipakai konsisten di kode dan UI. |
| Strangler Fig Pattern | Mengganti fungsi monolith secara bertahap dengan layanan baru sampai monolith "mati" (P1, P4). | Jalur evolusi: extract Notification atau Certification lebih dulu. |
| Branch by Abstraction | Membuat lapisan abstraksi, lalu mengganti implementasi di baliknya (P4). | `payment.Provider`: jalur ganti Tripay ke Midtrans/Xendit ([ADR-0002](../adr/0002-payment-gateway-tripay.md)). |
| Parallel Run | Menjalankan implementasi lama dan baru bersamaan lalu membandingkan output (P4). | Langkah uji saat menambah adapter payment kedua. |
| Database per service | Setiap layanan punya DB sendiri (P4). | `eventbem` untuk core, `absensi` untuk mitra. |
| ACL (Anti-Corruption Layer) | Istilah DDD: lapisan penerjemah agar model sistem luar tidak "mencemari" model domain sendiri. | `payment/tripay` dan `absensiclient`. |
| CQRS, MDM, SSO | Pola yang disebut di kriteria penilaian: pemisahan model baca/tulis; manajemen data induk; satu login untuk banyak sistem. | Read model 360 view mendekati CQRS ringan; identitas peserta tunggal di core; login Google (OIDC) sebagai SSO. |

## Keandalan pesan

| Istilah | Arti | Di Eventbemhim |
|---|---|---|
| Transactional outbox | Event ditulis ke tabel `outbox` dalam transaksi yang sama dengan perubahan bisnis, lalu relay mempublikasikannya ke broker. Mencegah "DB sudah berubah tetapi event hilang". | Relay di `worker` (leader tunggal lewat advisory lock, publish dengan confirm). |
| Idempotensi | Memproses pesan yang sama berkali-kali menghasilkan efek yang sama dengan sekali. | `processed_messages(consumer, message_id)`, UNIQUE(reference, status) untuk callback Tripay, `webhook-id` untuk webhook absensi, `PUT /passes` per versi. |
| At-least-once delivery | Pesan dijamin terkirim minimal sekali, sehingga duplikat mungkin terjadi; ditangani dengan idempotensi. | Semua consumer RabbitMQ dan webhook. |
| Retry bertingkat | Pengulangan dengan jeda bertambah. | Exchange `eventbem.retry` tier 10 dtk, 1 mnt, 10 mnt. |
| DLQ (Dead Letter Queue) | Antrean untuk pesan yang gagal permanen agar tidak hilang dan bisa diperiksa. | `eventbem.<queue>.dlq`, panel DLQ admin ([runbook.md](../ops/runbook.md#dlq-dead-letter-queue)). |
| Quorum queue | Jenis antrean RabbitMQ yang direplikasi dan tahan crash. | Semua antrean kerja. |
| Circuit breaker | Menghentikan sementara panggilan ke dependensi yang sedang gagal. | Worker: 5 gagal beruntun → consumer terkait dihentikan, probe tiap 30 dtk. |
| `correlation_id` | ID yang sama untuk semua pesan dalam satu alur. | `= registration_id`. |

## Keamanan dan kepatuhan

| Istilah | Arti | Di Eventbemhim |
|---|---|---|
| JWT | Token bertanda tangan berisi klaim identitas. | Akses REST web (HS256 dengan `kid`). |
| OAuth2 / OIDC + PKCE | Delegasi login ke penyedia identitas; PKCE melindungi authorization code. | Login Google. |
| API key | Kunci rahasia antar-layanan. | core ↔ absensi. |
| HMAC | Kode autentikasi pesan berbasis kunci rahasia. | Tanda tangan Tripay, webhook absensi, rantai audit. |
| Audit trail | Catatan siapa, kapan, apa, dan dari sistem mana (Wajib 2). | `audit_log` ([ADR-0004](../adr/0004-audit-trail-rantai-hmac.md)). |
| Tamper-evident | Perubahan data terdeteksi (berbeda dengan tamper-proof yang berarti tidak bisa diubah). | Rantai HMAC + checkpoint. |
| Least privilege | Hak akses seminimal mungkin. | Role `eventbem_app` hanya DML; tidak boleh superuser. |
| UU PDP (UU 27/2022) | Undang-undang Pelindungan Data Pribadi Indonesia. | Minimisasi data, persetujuan, hak hapus (`user.erased`), halaman `/privasi`. |
