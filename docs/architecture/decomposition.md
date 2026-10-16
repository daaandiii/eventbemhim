# Functional Decomposition: dari fungsi sistem ke bounded context dan paket Go

Dokumen ini menerapkan **5 langkah Functional Decomposition** (P3) pada kasus Kelompok 3, lalu memetakan hasilnya ke **bounded context** (DDD, P4) dan paket Go. Hasil akhirnya adalah tabel di [§3 PLAN](../PLAN.md#3-arsitektur) dan dasar [ADR-0001](../adr/0001-monolith-first-dan-mitra-terpisah.md). Istilah dijelaskan di [glossary.md](glossary.md).

> P3: "Functional Decomposition adalah proses memecah sistem atau proses yang kompleks menjadi komponen-komponen lebih kecil yang lebih mudah dipahami, dikelola, dan dikembangkan", dengan prinsip *Divide and Conquer*.

## Langkah 1: Identifikasi fungsi utama

**Fungsi utama (high-level):** mengelola siklus hidup peserta event BEM/HIM, dari pendaftaran sampai sertifikat, sehingga pembayaran, absensi, dan dana dapat direkap otomatis dan diaudit.

Alur yang diminta dosen untuk Kelompok 3: **bayar → tiket terbit → scan QR → tercatat hadir → sertifikat otomatis**, ditambah **360-degree view peserta** dan **audit trail pendanaan** ([KETENTUAN_DOSEN.md](../KETENTUAN_DOSEN.md)).

## Langkah 2: Pecah menjadi sub-fungsi

| Kode | Fungsi | Sub-fungsi |
|---|---|---|
| F1 | Identitas & akses | daftar/masuk email + sandi, OTP verifikasi email dan reset sandi, login Google (OIDC), sesi JWT + refresh, peran `participant`/`admin`, keanggotaan panitia per organisasi |
| F2 | Katalog event | buat/terbitkan event, kuota, harga, jendela daftar, zona waktu event |
| F3 | Pendaftaran & kursi | daftar event, tahan kursi (*hold*), batal, kedaluwarsa, cegah daftar ganda |
| F4 | Pembayaran | pilih kanal, buat transaksi di payment gateway, terima callback, cek status, rekonsiliasi, refund |
| F5 | Tiket | terbitkan kode tiket (QR + `short_code`), cabut tiket, kirim pass ke sistem absensi |
| F6 | Absensi (sistem mitra) | daftar perangkat pemindai, terima pass, pindai QR di gerbang, catat hadir, kirim webhook ke core |
| F7 | Sertifikat | tutup event, buat PDF untuk peserta hadir, terbitkan ulang, verifikasi publik lewat QR |
| F8 | Ledger pendanaan | catat pemasukan tiket, fee, dana sponsor, rekap per event |
| F9 | Audit | catat siapa/kapan/apa/dari sistem mana, verifikasi rantai |
| F10 | Notifikasi | email (OTP, tiket, sertifikat), status in-app, SSE |
| F11 | 360-degree view peserta | satu tampilan per peserta: pendaftaran, pembayaran, tiket, kehadiran, sertifikat, aktivitas |

## Langkah 3: Definisikan interface

Kontrak antarmodul ditulis sebagai API atau event, bukan akses tabel langsung.

| Dari → Ke | Bentuk | Kontrak |
|---|---|---|
| Web → core | REST + JWT | `/api/v1/...` (auth, events, registrations, payments, tickets, certificates, admin) |
| Core (F4) → Tripay | REST + tanda tangan HMAC | `transaction/create`, `transaction/detail`, `merchant/payment-channel` |
| Tripay → core (F4) | Webhook + HMAC body mentah | `POST /api/v1/payments/callback/tripay` (`X-Callback-Event: payment_status`) |
| F3/F4 → F5 | Event outbox → RabbitMQ | `ticket.requested` |
| F5 → absensi (F6) | REST + API key, idempoten per versi | `PUT /absensi/api/v1/passes/{ticket_ref}` (internal, diblokir dari publik) |
| Absensi (F6) → core | Webhook Standard Webhooks + HMAC | `POST /api/v1/webhooks/absensi` (internal, diblokir dari publik) |
| F6 → F7, F10 | Event outbox | `attendance.recorded`, `pass.registered` |
| F2 → F7 | Event outbox | `event.closed`, `certificate.requested` |
| F7 → F10 | Event outbox | `certificate.issued`, `certificate.reissued` |
| F5 → F6 (pencabutan) | Event outbox | `ticket.issued`, `ticket.revoked`, `registration.cancelled`, `user.erased` (antrean `absensi-sync`) |
| Semua → F9 | Pemanggilan dalam transaksi | buffer audit di-flush sebelum COMMIT ([ADR-0004](../adr/0004-audit-trail-rantai-hmac.md)) |
| Core → web | SSE | `/api/v1/stream` (perubahan status real-time) |

## Langkah 4: Evaluasi kohesi & coupling

Prinsip P3: setiap modul harus **kohesi tinggi** (satu tanggung jawab) dan **coupling rendah** (bergantung lewat interface, bukan detail internal).

| Keputusan pengelompokan | Alasan kohesi/coupling |
|---|---|
| F3 (pendaftaran) dan F5 (tiket) satu context *Registration & Ticketing*, tetapi dua paket | Bahasa dan aturan kursi yang sama (*ubiquitous language*), namun penerbitan tiket berjalan async lewat event sehingga dapat diuji terpisah. |
| F4 (pembayaran) dipisah, dengan paket adapter `payment/tripay` | Detail vendor (tanda tangan, tipe field yang tidak konsisten) dikurung dalam ACL; domain hanya melihat `payment.Provider` ([ADR-0002](../adr/0002-payment-gateway-tripay.md)). |
| F6 (absensi) menjadi **sistem terpisah** dengan DB sendiri | Wajib 1 menuntut mitra "bukan sekadar data seed di DB yang sama"; perangkat gerbang punya siklus hidup dan keamanan sendiri. Core hanya mengenalnya lewat `absensiclient` (ACL). |
| F8 (ledger) dipisah dari F4 | Satu pembayaran menghasilkan beberapa entri (pemasukan, fee); dana sponsor tidak melewati payment gateway. Ledger bersifat append-only. |
| F9 (audit) dipisah dan dipakai semua context | Kebutuhan lintas fungsi; disatukan agar rantai MAC tunggal. |
| F11 (360-degree view) **bukan** context sendiri | Ia *read model*: `VIEW v_registration_lifecycle` + agregasi lintas context. Tidak memiliki aturan bisnis, sehingga tidak layak menjadi context. |
| F10 (notifikasi) dipisah dari F7 | Kanal pengiriman (SMTP, in-app, SSE) berubah tanpa memengaruhi aturan sertifikat; kandidat pertama bila kelak di-*extract* dengan Strangler Fig (P4). |

## Langkah 5: Validasi & ulang

Validasi terhadap ketentuan dosen:

| Ketentuan | Dipenuhi oleh |
|---|---|
| Wajib 1: 1 layanan utama (API + DB) | core `api` + `worker` + DB `eventbem` |
| Wajib 1: 1–2 sistem mitra, bukan data seed di DB yang sama | sistem absensi (modul, kontainer, dan DB `absensi-db` sendiri); Tripay sebagai sistem eksternal |
| Wajib 1: dashboard web | SPA React (peserta, panitia, admin) + UI pemindai milik mitra |
| Wajib 2: REST API berautentikasi | JWT (web), API key (core ↔ absensi), HMAC (Tripay, webhook) |
| Wajib 2: event/webhook lewat queue | outbox → RabbitMQ (quorum queue, retry bertingkat, DLQ); webhook Tripay dan absensi |
| Wajib 2: audit trail lintas sistem | F9, kolom `source_system` |
| K3: bayar → tiket → scan → hadir → sertifikat | F4 → F5 → F6 → F7 lewat rantai event/webhook |
| K3: 360-degree view, audit pendanaan | F11, F8 + F9 |

**Varian dekomposisi yang diuji lalu diperbaiki** (langkah "ulangi jika perlu"):
1. Absensi sebagai modul di dalam core: tidak lolos validasi Wajib 1, sehingga absensi dijadikan sistem sendiri.
2. 360-degree view sebagai context: tidak punya aturan bisnis, sehingga dijadikan read model.
3. Ledger sebagai bagian dari pembayaran: dana sponsor tidak melewati payment gateway, sehingga ledger dipisah.

## Hasil: bounded context → paket Go

| Bounded context | Paket Go (`backend/internal/...`) | Fungsi | Domain EA (P1/P2) |
|---|---|---|---|
| Identity & Access | `auth`, `org` | F1 | Application + Technology (keamanan) |
| Event Catalog | `events` | F2 | Business |
| Registration & Ticketing | `registration`, `ticket` | F3, F5 | Business + Data |
| Payment (+ ACL Tripay) | `payment`, `payment/tripay` | F4 | Application (integrasi eksternal) |
| Attendance (+ ACL Absensi) | `attendance`, `absensiclient` | F6 (sisi core) | Application (integrasi mitra) |
| Certification | `certificate` | F7 | Business |
| Funding Ledger | `ledger` | F8 | Data |
| Audit | `audit` | F9 | Data + Technology |
| Notification | `mailer`, `notify` | F10 | Application |
| *(read model, bukan context)* | view `v_registration_lifecycle` + endpoint panel | F11 | Data |
| **Sistem mitra Absensi** | modul terpisah `absensi/` | F6 (sisi mitra) | Sistem sendiri |

## Level integrasi per titik (P5)

| Titik | Level | Mekanisme |
|---|---|---|
| core → Tripay | L2 | REST create/detail + callback webhook HMAC (async) |
| worker → absensi | L2 | REST `PUT /passes/{ticket_ref}`, idempoten per versi |
| absensi → core | L2 | Webhook Standard Webhooks, async + retry |
| api ↔ worker | L1 + L2 | Shared DB **hanya di dalam sistem inti** + outbox → RabbitMQ |
| core ↔ Google | L2 | OIDC authorization code + PKCE |
| Panel | L3 | Widget "Pemindaian terbaru (sumber: Absensi)" lewat proxy core |
| Alur bayar → sertifikat | L4 | Proses bisnis lintas sistem (BPMN to-be); koreografi + proyeksi status |
