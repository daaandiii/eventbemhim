<!-- Draf D1. Anggaran: 6 halaman, sekitar 1.800 kata termasuk tabel, ditambah Gambar 3.1-3.4. Angka hanya dari {{m.*}}, {{c.*}}, [@id]. Bab ini memuat rancangan; status implementasi setiap klaim mengikuti klaim.yaml dan disajikan di 4.2. -->

# BAB III ARSITEKTUR INTEGRASI

## 3.1 High-Level Diagram

Arsitektur target disusun sebagai *blueprint* empat domain arsitektur *enterprise*, yaitu bisnis, data, aplikasi, dan teknologi [@p2]. Gambar 3.1 menempatkan komponen pada lapisan *presentation*, API *gateway*, *business logic*, *data access*, dan *data storage*, lalu menandai setiap titik integrasi dengan level L1–L4 [@p5]. Sistem inti (api dan *worker*) dibangun sebagai *modular monolith*, sistem mitra absensi memiliki kontainer dan basis data sendiri, sedangkan Tripay, Google OIDC, dan server SMTP merupakan sistem eksternal.

<!-- GAMBAR G3.1: docs/diagrams/png/G3.1.png -->
Gambar 3.1 *Blueprint* arsitektur integrasi: empat domain, lapisan, dan level integrasi (G3.1)

Domain bisnis memuat satu alur lintas sistem dari daftar sampai sertifikat. Domain aplikasi memisahkan SPA peserta dan panitia dari UI pemindai milik mitra; keduanya masuk melalui satu *gateway* nginx. Domain data memisahkan basis data `eventbem` dan `absensi`. Domain teknologi berupa Docker Compose dengan satu port publik {{c.gateway_port}} (Gambar 3.4).

## 3.2 Component Design

Komponen diturunkan dengan *functional decomposition* lima langkah [@p3]: identifikasi fungsi utama, pecah menjadi subfungsi, definisikan antarmuka, evaluasi kohesi dan *coupling*, lalu validasi terhadap kebutuhan Bab II. Subfungsi yang mengelola data yang sama dijadikan *bounded context* [@p4] berupa paket Go (Tabel 3.1).

Tabel 3.1 *Bounded context* dan *event* yang diterbitkan

| *Bounded context* | Paket | Tanggung jawab | *Event* diterbitkan |
|---|---|---|---|
| Identity and Access | `auth`, `org` | akun, JWT, OIDC, anggota organisasi | `user.erased` |
| Event Catalog | `events` | kuota, harga, jadwal | `event.closed` |
| Payment (+ ACL Tripay) | `payment`, `payment/tripay` | transaksi, *callback* | `ticket.requested` |
| Registration and Ticketing | `registration`, `ticket` | pendaftaran, kursi, tiket | `ticket.issued` |
| Attendance (+ ACL Absensi) | `attendance`, `absensiclient` | sinkron pass, *webhook* pindai | `attendance.recorded` |
| Certification | `certificate` | PDF, nomor seri, `/verify` | `certificate.requested` |
| Funding Ledger | `ledger` | sponsor, pengeluaran, pembalikan | - |
| Audit | `audit` | rantai HMAC lintas sistem | - |
| Notification | `mailer`, `notify` | surel dan notifikasi status | - |

Pada *context map* (Gambar 3.2), konteks di dalam inti saling memberi tahu lewat *event* domain melalui *outbox* dan RabbitMQ. Batas ke sistem luar dijaga *Anti-Corruption Layer* (ACL): `payment/tripay` menerjemahkan status Tripay menjadi status internal, sedangkan `absensiclient` menerjemahkan tiket menjadi pass mitra dan *webhook* pindai menjadi kehadiran. Sistem mitra berperan sebagai *Open Host Service* dengan *Published Language* berupa kontrak REST dan Standard Webhooks [@standard-webhooks]. ERD ringkas dimuat di Lampiran (Gambar L.1).

<!-- GAMBAR G3.2: docs/diagrams/png/G3.2.png -->
Gambar 3.2 *Context map* *bounded context* dan ACL (G3.2)

Antarsistem, *coupling* dijaga pada tingkat *data coupling* [@p3]: inti dan mitra hanya bertukar `ticket_ref`, kode pass, dan hasil pindai tanpa berbagi tabel. Di dalam inti, basis data dipakai bersama api dan *worker* (L1), tetapi setiap tabel dimiliki satu konteks; konteks lain membaca lewat *event* atau *view* `v_registration_lifecycle`. Setiap paket memiliki *functional cohesion*. Aturan tata kelola diringkas pada Tabel 3.2.

Tabel 3.2 Tata kelola arsitektur

| Aspek | Aturan |
|---|---|
| Keputusan struktural | dicatat sebagai ADR |
| Kontrak API | OpenAPI di repositori; perubahan yang memecah kontrak diberi versi baru |
| Skema *event* | nama tetap; konsumen idempoten |
| Kepemilikan data | satu tabel milik satu konteks; mitra tanpa akses DB inti |
| Rahasia | hanya di variabel lingkungan, tidak ditulis ke *log* |
| Akses basis data | peran *least privilege* per layanan |
| Mutu | CI menjalankan uji, uji keamanan, dan *lint* |

## 3.3 Technology Stack

Tabel 3.3 membandingkan pilihan teknologi dengan alternatifnya, termasuk anjuran dokumen tugas.

Tabel 3.3 *Technology stack* dan alternatif

| Lapisan | Pilihan | Alternatif | Alasan |
|---|---|---|---|
| *Backend* | Go {{c.ver_go}} | Node.js/Express, Python/FastAPI, PHP (anjuran dosen) | biner statis kecil; *goroutine* untuk *worker* dan SSE |
| *Frontend* | React {{c.ver_react}} + Vite + TypeScript | HTMX (anjuran dosen) | panel interaktif dengan SSE; tipe statis |
| Basis data | PostgreSQL {{c.ver_postgres}} | SQLite (anjuran dosen) | transaksi dan `FOR UPDATE` untuk kursi; penulisan bersamaan |
| *Broker* | RabbitMQ {{c.ver_rabbitmq}} | Redis | *quorum queue* dan *dead letter* bawaan [@rabbitmq-quorum] |
| *Gateway* | nginx {{c.ver_nginx}} | Kong, Traefik | ringan; *rate limit* dan header keamanan |
| Pembayaran | Tripay *sandbox* | Midtrans, Xendit (anjuran dosen) | merchant *sandbox* tersedia; *callback* HMAC [@tripay-dev] |
| Autentikasi | JWT + Google OIDC | API key saja | REST berautentikasi; masuk dengan akun Google |
| *Deployment* | Docker Compose | Kubernetes | cukup untuk satu *host* |

Dokumen tugas menganjurkan Midtrans atau Xendit untuk Kelompok 1 dan 3. Prototipe memakai Tripay *sandbox* atas keputusan pengguna karena merchant *sandbox* sudah tersedia (ADR-0002). Pola integrasinya sama: transaksi dibuat lewat REST, lalu status dikirim balik secara asinkron ke URL *callback* [@tripay-dev]. Ketergantungan vendor ditekan dengan antarmuka netral `payment.Provider`, sehingga Midtrans atau Xendit cukup ditambahkan sebagai adaptor baru (*Branch by Abstraction* [@p4]). Klaim pembayaran berlabel "transaksi sandbox nyata + callback ditandatangani tripaysim".

## 3.4 Integration Patterns

Pada evolusi arsitektur *monolith*, SOA, *microservices*, dan *event-driven* [@p4], prototipe berada di antara *modular monolith* dan *event-driven*: satu basis kode inti dengan *bounded context* tegas, sistem mitra terpisah, dan alur lintas konteks digerakkan *event*. Pilihan ini mengikuti prinsip *monolith-first* untuk tim kecil [@p4]. ESB ditolak karena menjadi titik gagal tunggal dan menambah beban tata kelola [@p4]. Tabel 3.4 diawali tiga pola kunci Kelompok 3.

Tabel 3.4 Pola integrasi

| No | Pola | Penerapan | Kebutuhan |
|---|---|---|---|
| 1 | *Event/webhook chain* (kunci K3) | *callback* → *outbox* → RabbitMQ → tiket → pass mitra → *webhook* pindai → hadir | FR-02, FR-03, FR-04 |
| 2 | *360-degree view* peserta (kunci K3) | `v_registration_lifecycle` + SSE | FR-06 |
| 3 | Otomatisasi sertifikat (kunci K3) | `event.closed` → `certificate.requested` → PDF + kode verifikasi | FR-05 |
| 4 | *Transactional outbox* [@outbox] | status dan *event* dalam satu transaksi | NFR-03 |
| 5 | Standard Webhooks [@standard-webhooks] | HMAC, `webhook-id`, toleransi {{c.webhook_tolerance_min}} menit | NFR-02 |
| 6 | *Quorum queue* + *dead letter* [@rabbitmq-quorum] [@rabbitmq-dlx] | lewat {{c.rabbit_delivery_limit}} kali pengiriman → DLQ | NFR-03 |
| 7 | ACL + *Branch by Abstraction* [@p4] | `payment/tripay`, `absensiclient` | NFR-02 |
| 8 | API *gateway* [@p4] | satu pintu masuk, *rate limit* | NFR-01, NFR-06 |

Level integrasi dipilih dengan kriteria P5: konsistensi data, isolasi, pengalaman pengguna, proses lintas sistem, volume, dan latensi [@p5]. Basis data bersama hanya dipakai di dalam inti (Tabel 3.5).

Tabel 3.5 Matriks level integrasi

| Titik integrasi | Level | Mekanisme | Kriteria |
|---|---|---|---|
| api ↔ *worker* | L1 + L2 | DB bersama + *outbox* → RabbitMQ | konsistensi transaksi |
| api → Tripay | L2 | REST + *callback* HMAC | asinkron, sistem eksternal |
| *worker* → absensi | L2 | `PUT /passes/{ticket_ref}` idempoten per versi | isolasi data mitra |
| absensi → api | L2 | *webhook* + *retry* | latensi, volume pindai |
| api ↔ Google | L2 | OIDC + PKCE | identitas pihak ketiga |
| Panel panitia | L3 | widget "Pemindaian terbaru (sumber: Absensi)" | satu portal |
| Daftar sampai sertifikat | L4 | koreografi + proyeksi status | proses lintas sistem |

UI pemindai milik mitra tidak diklaim sebagai L3. Tabel 3.6 membandingkan orkestrasi dan koreografi menurut aspek P5 [@p5].

Tabel 3.6 Orkestrasi dan koreografi

| Aspek | Orkestrasi | Koreografi | Keputusan |
|---|---|---|---|
| Kendali alur | terpusat | tersebar lewat *event* | koreografi internal; inti mengoordinasi Tripay dan absensi lewat ACL |
| *Coupling* | terikat orkestrator | longgar | konsumen hanya mengenal skema *event* |
| Keterlacakan | mudah | sulit | `correlation_id`, `v_registration_lifecycle`, deteksi alur macet, audit berantai |
| Kegagalan | titik gagal tunggal | tanpa titik gagal tunggal | *broker* mati hanya menunda proses berkat *outbox* dan *quorum queue* |
| Skala | *bottleneck* | per layanan | *worker* ditambah per antrean |
| Paling cocok | *audit trail* penting | *event real-time* | *audit trail* dipenuhi rantai HMAC |

Temporal atau Camunda tidak dipakai karena berat untuk satu *host* dan menjadi titik gagal tunggal baru. Gambar 3.3 menggambarkan proses *to-be* (L4). Pada langkah 5 sampai 8, *callback* diverifikasi, status lunas dan `ticket.requested` ditulis dalam satu transaksi, lalu *worker* menerbitkan tiket dan mengirim pass ke mitra. Pada langkah 10 dan 11, hasil pindai kembali sebagai *webhook*; duplikat diabaikan berdasarkan `webhook-id`.

<!-- GAMBAR G3.3: docs/diagrams/png/G3.3.png -->
Gambar 3.3 *Sequence* alur bayar, tiket, pindai, hadir, dan sertifikat lintas sistem (G3.3)

## 3.5 Security Framework

Kerangka keamanan memakai enam fungsi NIST CSF 2.0 [@nist-csf2] (Tabel 3.7). Risiko API mengacu pada OWASP API1 *Broken Object Level Authorization* dan API5 *Broken Function Level Authorization* [@owasp-api-2023]; hasil ujinya disajikan di 4.2.

Tabel 3.7 Fungsi NIST CSF 2.0 dan kontrol prototipe

| Fungsi | Kontrol |
|---|---|
| GOVERN | ADR; peran `participant` dan `admin`; panitia = anggota organisasi; admin dari `ADMIN_EMAILS` terverifikasi |
| IDENTIFY | inventaris aset dan data pribadi per sistem; penilaian risiko di 4.3 [@nist-800-30r1] |
| PROTECT | *access token* {{c.access_token_ttl_min}} menit + rotasi *refresh token*; OIDC + PKCE; otorisasi per objek dan organisasi; HMAC; API key mitra; DB *least privilege*; segmentasi jaringan |
| DETECT | *log* dengan `request_id`; metrik `webhook_failures`, `registrations_stuck`, `audit_chain_valid` |
| RESPOND | panel Integrasi (intip dan kirim ulang DLQ); templat insiden data pribadi |
| RECOVER | *outbox* dan *retry* idempoten; rekonsiliasi pembayaran; deteksi *drift* pass mitra |

*Audit trail* dicatat sebagai rantai HMAC: setiap entri memuat pelaku, waktu, aksi, sistem asal, dan MAC entri sebelumnya, sehingga perubahan satu entri terdeteksi saat verifikasi (*tamper-evident*). Pada Gambar 3.4, hanya *gateway* yang membuka port {{c.gateway_port}} pada antarmuka lokal; PostgreSQL, RabbitMQ, dan basis data mitra berada di jaringan internal, dan akses keluar (`egress`) hanya dimiliki api dan *worker*.

<!-- GAMBAR G3.4: docs/diagrams/png/G3.4.png -->
Gambar 3.4 Topologi *deployment* Docker Compose dan segmentasi jaringan (G3.4)

Pelindungan data pribadi merujuk pasal UU 27/2022 [@uu-pdp] karena peraturan pelaksananya belum tersedia di JDIH resmi (Tabel 3.8).

Tabel 3.8 Pasal UU PDP dan fitur prototipe

| Pasal [@uu-pdp] | Kewajiban | Fitur |
|---|---|---|
| 20 dan 22 | persetujuan tertulis atau terekam | kotak persetujuan terpisah, tidak tercentang; `consents` *append-only* |
| 21 | informasi tujuan, data, retensi, hak | halaman `/privasi` |
| 7 dan 13 | akses dan salinan | `me/export` JSON |
| 8, 43, dan 45 | penghapusan + pemberitahuan | `me/erase`: hapus di mitra, anonimisasi, surel |
| 9 | tarik persetujuan | tarik persetujuan dari profil |
| 25 | data anak | `allow_minors` bawaan *false* |
| 31 | perekaman pemrosesan | *audit trail* |
| 34 | penilaian dampak | DPIA *360-degree view* |
| 46 | pemberitahuan kegagalan 3 × 24 jam | templat insiden |
| 56 | transfer ke luar negeri | Cloudflare tercantum sebagai prosesor |

## 3.6 Monitoring and Observability

Observabilitas disusun per tiga pilar (Tabel 3.9). Jejak terdistribusi penuh tidak dipasang; korelasi memakai pengenal yang diteruskan pada setiap hop (*tracing-lite*).

Tabel 3.9 Tiga pilar *observability*

| Pilar | Implementasi |
|---|---|
| *Log* | slog JSON dengan `request_id` dan `correlation_id`; data pribadi dimasking; *gateway* tidak mencatat *query string* |
| Metrik | Prometheus di port internal: `outbox_pending`, `outbox_lag_seconds`, kedalaman antrean, `webhook_failures`, pembayaran per status, `registrations_stuck{stage}`, `audit_chain_valid` |
| Jejak | `request_id` diteruskan *gateway* → api → *outbox* → header AMQP → *worker* → *webhook* mitra; `correlation_id = registration_id` |

Panel Integrasi menampilkan kesehatan per sistem (*broker*, absensi, SMTP, Tripay, dan Google ditandai *degraded* tanpa menjatuhkan `readyz`), status *webhook* mitra, alur macet, serta DLQ yang dapat dikirim ulang. Dengan begitu kelemahan keterlacakan koreografi pada Tabel 3.6 ditutup dari sisi operasional.
