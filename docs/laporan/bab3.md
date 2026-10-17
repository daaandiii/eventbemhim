<!-- Bab III. Anggaran: 6 halaman dengan Gambar 3.1-3.3. Topologi deployment (G3.4) tidak disisipkan agar Bab III <= 6 halaman; berkasnya tercantum di Lampiran dan dipakai di slide. Gambar ditempatkan agar jatuh di awal halaman (meniru float). Angka hanya dari {{m.*}}, {{c.*}}, [@id]. Status implementasi mengikuti klaim.yaml (subbab 4.2). -->

# BAB III ARSITEKTUR INTEGRASI

## 3.1 High-Level Diagram

Arsitektur target disusun sebagai *blueprint* empat domain arsitektur *enterprise* [@p2] (Gambar 3.1). Komponen ditempatkan pada lapisan *presentation*, API *gateway*, *business logic*, *data access*, dan *data storage*, lalu setiap titik integrasi diberi level L1 sampai L4 [@p5].

<!-- GAMBAR G3.1: docs/diagrams/png/G3.1.png -->
Gambar 3.1 *Blueprint* empat domain, lapisan, dan level integrasi (G3.1)

Inti berupa *modular monolith*, mitra absensi berdiri sendiri, serta Tripay, Google OIDC, dan SMTP adalah sistem eksternal; akses luar hanya lewat *gateway* port {{c.gateway_port}}.

## 3.2 Component Design

Komponen diturunkan dengan *functional decomposition* [@p3] menjadi *bounded context* [@p4] berupa paket Go (Tabel 3.1) yang hubungannya digambarkan pada *context map* (Gambar 3.2).

<!-- GAMBAR G3.2: docs/diagrams/png/G3.2.png -->
Gambar 3.2 *Context map* *bounded context* dan ACL (G3.2)

Tabel 3.1 *Bounded context* dan *event* yang diterbitkan

| *Bounded context* | Paket | Tanggung jawab | *Event* |
|---|---|---|---|
| Identity and Access | `auth`, `org` | akun, JWT, OIDC, peran organisasi | `user.erased` |
| Event Catalog | `events` | kuota, harga, jadwal | `event.closed` |
| Payment (+ ACL Tripay) | `payment`, `payment/tripay` | transaksi, *callback*, rekonsiliasi | `ticket.requested` |
| Registration and Ticketing | `registration`, `ticketing` | pendaftaran, kursi, tiket | `ticket.issued` |
| Attendance (+ ACL Absensi) | `attendance`, `absensiclient` | sinkron pass, *webhook* pindai | `attendance.recorded` |
| Certification | `certificate` | PDF, nomor seri, `/verify` | `certificate.requested` |
| Funding Ledger dan Audit | `ledger`, `audit` | sponsor, pengeluaran, rantai HMAC | - |
| Notification | `mailer`, `notify` | surel, pengumuman | - |

Pada *context map*, konteks inti saling memberi tahu dengan *event* melalui *outbox* dan RabbitMQ; batas ke sistem luar dijaga *Anti-Corruption Layer* (ACL). Inti dan mitra hanya bertukar `ticket_ref`, kode pass, dan hasil pindai (*data coupling* [@p3]). Tata kelola memakai ADR, OpenAPI berversi, satu pemilik per tabel, dan peran basis data *least privilege*; ERD di Gambar L.1.

## 3.3 Technology Stack

Tabel 3.2 *Technology stack* dan alternatif

| Lapisan | Pilihan | Alternatif | Alasan |
|---|---|---|---|
| *Backend* | Go {{c.ver_go}} | Node.js, Python, PHP (anjuran dosen) | biner statis; *goroutine* untuk *worker* dan SSE |
| *Frontend* | React {{c.ver_react}}, TypeScript | HTMX (anjuran dosen) | panel interaktif dengan SSE |
| Basis data | PostgreSQL {{c.ver_postgres}} | SQLite (anjuran dosen) | transaksi dan `FOR UPDATE` untuk kursi |
| *Broker* | RabbitMQ {{c.ver_rabbitmq}} | Redis | *quorum queue* dan *dead letter* bawaan |
| *Gateway* | nginx {{c.ver_nginx}} | Kong, Traefik | *rate limit* dan header keamanan |
| Pembayaran | Tripay *sandbox* | Midtrans, Xendit (anjuran dosen) | merchant *sandbox* tersedia [@tripay-dev] |
| Autentikasi | JWT dan Google OIDC | API key saja | REST berautentikasi, akun Google |
| *Deployment* | Docker Compose | Kubernetes | cukup untuk satu *host* |

Tripay menggantikan Midtrans atau Xendit karena merchant *sandbox* tersedia (ADR-0002); polanya sama, yaitu REST dan *callback* bertanda tangan [@tripay-dev]. Adaptor lain dapat ditambahkan lewat `payment.Provider` (*Branch by Abstraction* [@p4]).

## 3.4 Integration Patterns

Prototipe berada di antara *modular monolith* dan *event-driven* pada evolusi arsitektur [@p4]; ESB tidak dipakai karena menjadi titik gagal tunggal. Tabel 3.3 diawali tiga pola kunci, dan Gambar 3.3 menunjukkan proses *to-be* (L4) dari *callback* sampai sertifikat.

Tabel 3.3 Pola integrasi

| No | Pola | Penerapan | Kebutuhan |
|---|---|---|---|
| 1 | *Event/webhook chain* (kunci) | *callback*, *outbox*, tiket, pass, *webhook* pindai | FR-02 sampai FR-04 |
| 2 | *360-degree view* peserta (kunci) | `v_registration_lifecycle` dan SSE | FR-06 |
| 3 | Otomatisasi sertifikat (kunci) | `event.closed`, `certificate.requested`, PDF | FR-05 |
| 4 | *Transactional outbox* | status dan *event* dalam satu transaksi | NFR-03 |
| 5 | Standard Webhooks [@standard-webhooks] | HMAC, `webhook-id`, toleransi {{c.webhook_tolerance_min}} menit | NFR-02 |
| 6 | *Quorum queue* dan *dead letter* | lewat {{c.rabbit_delivery_limit}} kali pengiriman masuk DLQ | NFR-03 |
| 7 | ACL dan *Branch by Abstraction* [@p4] | `payment/tripay`, `absensiclient` | NFR-02 |
| 8 | API *gateway* [@p4] | satu pintu masuk, *rate limit* | NFR-01, NFR-06 |

Rekonsiliasi harian menutup *callback* yang hilang, email melebihi kuota ditunda, dan pemindai luring mengantrekan pindai sampai jaringan pulih (*store-and-forward*). Level integrasi dipilih menurut konsistensi data, isolasi, dan latensi [@p5] (Tabel 3.4); Tabel 3.5 membandingkan orkestrasi dan koreografi.

Tabel 3.4 Matriks level integrasi

| Titik integrasi | Level | Mekanisme | Kriteria |
|---|---|---|---|
| api dan *worker* | L1, L2 | DB bersama, *outbox* ke RabbitMQ | konsistensi transaksi |
| *worker* ke absensi | L2 | `PUT /passes/{ticket_ref}` berversi | isolasi data mitra |
| absensi ke api | L2 | *webhook* dan *retry* | latensi, volume pindai |
| Panel panitia | L3 | widget pemindaian terbaru dari absensi | satu portal |
| Daftar sampai sertifikat | L4 | koreografi dan proyeksi status | proses lintas sistem |

Tabel 3.5 Orkestrasi dan koreografi

| Aspek | Orkestrasi | Koreografi | Keputusan prototipe |
|---|---|---|---|
| Kendali alur | terpusat | tersebar lewat *event* | koreografi internal; mitra dikoordinasi lewat ACL |
| *Coupling* | terikat orkestrator | longgar | konsumen hanya mengenal skema *event* |
| Keterlacakan | mudah | sulit | `correlation_id`, *view* status, deteksi alur macet |
| Kegagalan | titik gagal tunggal | tersebar | *broker* mati hanya menunda proses |

<!-- GAMBAR G3.3: docs/diagrams/png/G3.3.png -->
Gambar 3.3 *Sequence* alur bayar sampai sertifikat lintas sistem (G3.3)

## 3.5 Security Framework

Kerangka keamanan memakai enam fungsi NIST CSF 2.0 [@nist-csf2] (Tabel 3.6), dengan risiko API mengacu pada OWASP API1 dan API5 [@owasp-api-2023].

Tabel 3.6 Fungsi NIST CSF 2.0 dan kontrol prototipe

| Fungsi | Kontrol |
|---|---|
| GOVERN | ADR; peran peserta, admin, dan panitia per organisasi |
| IDENTIFY | inventaris aset dan data pribadi per sistem; penilaian risiko 4.3 |
| PROTECT | *access token* {{c.access_token_ttl_min}} menit, rotasi *refresh token*, OIDC dan PKCE, otorisasi per objek dan peran, HMAC, CSP, Turnstile opsional, segmentasi jaringan |
| DETECT | *log* ber-`request_id`; metrik `webhook_failures`, `audit_chain_valid`; *alert* monitor |
| RESPOND | panel Integrasi (intip dan kirim ulang DLQ); templat insiden data pribadi |
| RECOVER | *outbox*, *retry* idempoten, rekonsiliasi, *backup* terenkripsi |

*Audit trail* berupa rantai HMAC: setiap entri memuat pelaku, waktu, aksi, sistem asal, dan MAC entri sebelumnya, sehingga perubahan terdeteksi saat verifikasi. Hanya *gateway* yang membuka port (berkas G3.4, Lampiran). Tabel 3.7 memetakan pasal UU PDP [@uu-pdp] ke fitur.

Tabel 3.7 Pasal UU PDP dan fitur prototipe

| Pasal | Kewajiban | Fitur |
|---|---|---|
| 20, 21, 22 | persetujuan terekam dan informasi pemrosesan | persetujuan privasi dan syarat tidak tercentang; `consents` *append-only*; `/privasi` |
| 7, 8, 9 | akses, hapus, tarik persetujuan | `me/export`, `me/erase`, tarik persetujuan |
| 25 | data anak | `allow_minors` bawaan *false* |
| 31, 34 | perekaman pemrosesan, penilaian dampak | *audit trail*; DPIA *360-degree view* |
| 46 | pemberitahuan kegagalan {{c.pdp_breach_notice}} | templat insiden |

## 3.6 Monitoring and Observability

Observabilitas disusun per tiga pilar: *log* JSON ber-`request_id` dan `correlation_id` dengan data pribadi dimasking; metrik Prometheus seperti `outbox_pending` dan `webhook_failures`; serta *tracing-lite* yang meneruskan `request_id` dari *gateway* sampai *webhook* mitra. Panel Integrasi menampilkan kesehatan sistem, alur macet, dan DLQ; `/api/readyz` melaporkan kesiapan, dan monitor *worker* mengirim *alert* lewat *webhook* atau email.
