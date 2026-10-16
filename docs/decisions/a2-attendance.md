# A2-attendance: kehadiran, gerbang, sertifikat, audit API, monitor

Ditulis oleh agen A2-attendance. Sumber: docs/PLAN.md §4d, §4e, §4f, §4h(9), §8.2 dan docs/spec/plan-delta.md.

## Wilayah dan berkas

- `internal/webhooks`: `standard.go` (verifikasi Standard Webhooks), `absensi.go` (POST /webhooks/absensi).
- `internal/attendance`: gerbang (proxy ke absensiclient), pemindaian terbaru, ringkasan kehadiran, check-in manual.
- `internal/certificate`: nomor seri, verify_code, PDF (gopdf + QR boombuler), consumer, penutupan event (manual + otomatis), rute sertifikat, /verify.
- `internal/certificate/assets`: font TTF statis Fontsource subset latin (Bricolage Grotesque 700/800, Atkinson Hyperlegible Next 400/700, Atkinson Hyperlegible Mono 400) + `fonts/OFL.txt`, logo `unipi.png` (salinan ~/Downloads/unipi.png).
- `internal/auditapi`: GET /orgs/{orgID}/audit, GET /admin/audit, GET /admin/audit/verify + gauge `audit_chain_valid`.
- `internal/monitor`: `Run` + gauge `registrations_stuck{stage}` + `Last()` untuk panel.

## Rute (semua di bawah /api/v1)

| Rute | Policy |
|---|---|
| POST /webhooks/absensi | HMACAbsensi (verifikasi di handler) |
| POST/GET /orgs/{orgID}/events/{eventId}/gates, DELETE .../gates/{deviceID} | OrgMember |
| GET /orgs/{orgID}/events/{eventId}/gates/scans?limit= | OrgMember |
| GET /orgs/{orgID}/events/{eventId}/attendance-summary | OrgMember |
| POST /orgs/{orgID}/events/{eventId}/attendances/manual {registration_id, reason} | OrgMember |
| GET /orgs/{orgID}/events/{eventId}/close (isi dialog), POST .../close (tutup) | OrgMember |
| POST /orgs/{orgID}/events/{eventId}/certificate/preview {recipient_name?, title?, signatories?} | OrgMember |
| POST /orgs/{orgID}/certificates/{certificateID}/reissue {reason_code} | OrgMember |
| GET /me/certificates | Participant |
| GET /certificates/{certificateID}/pdf | Participant (pemilik, anggota org penerbit, atau admin; admin diaudit) |
| GET /verify/{code} | Public, 30/mnt/IP, X-Robots-Tag noindex |
| GET /orgs/{orgID}/audit, GET /admin/audit, GET /admin/audit/verify | OrgMember / Admin |

Param event memakai `{eventId}` agar sama dengan paket events.

## Webhook absensi

- Secret: `ABSENSI_WEBHOOK_SECRET` (aktif) + `ABSENSI_WEBHOOK_SECRET_PREVIOUS` (opsional, masa rotasi), dibaca langsung dari env karena `platform.Config` belum memuatnya. Kunci HMAC = byte mentah string secret (sama dengan mitra, tanpa dekode `whsec_`). Secret kosong -> 503 `WEBHOOK_NOT_CONFIGURED`.
- Toleransi ±5 mnt, `hmac.Equal` atas byte hasil dekode base64, hanya versi `v1`. Gagal -> 401 + audit `webhook.signature_invalid` di tx terpisah.
- Dedupe `inbound_webhooks(source='absensi', webhook_id)` di tx yang sama dengan efek; galat DB -> 503 agar mitra retry (dedupe ikut rollback). Signature sah selalu 200 dengan `{status: recorded|duplicate|rejected|logged|ignored}`; body rusak/tipe asing -> `ignored` + audit.
- Invarian: tiket ada, event tiket = event_ref, tiket `issued`, registrasi `confirmed`, event `published` atau `closed` (webhook terlambat setelah close tetap diterima), `scanned_at` di [starts_at - 3 jam, ends_at + close_grace] (sama dengan jendela pass absensisync). Pelanggaran -> `attendance_rejections` + audit `attendance.rejected` (reason: INVALID_REF, TICKET_UNKNOWN, WRONG_EVENT, TICKET_VOID, TICKET_USED, ALREADY_ATTENDED, REGISTRATION_NOT_CONFIRMED, EVENT_NOT_ACTIVE, OUTSIDE_WINDOW).
- Scan sama lewat webhook-id lain (external_scan_id sama) = duplikat tanpa efek. `scan.rejected` hanya audit `scan.rejected` (timeline).
- Aktor audit mitra: actor_type `partner`, actor_id/source_system `absensi`.

## Gerbang dan check-in manual

- Jendela perangkat default = starts_at - 3 jam s.d. ends_at + close_grace; bisa ditimpa di body. Gerbang hanya untuk event `published`.
- Respons pembuatan gerbang memuat enroll_token, enroll_code, enroll_expires_at, dan `enroll_url` = PUBLIC_BASE_URL/absensi/pasang#t=<token> (no-store, tidak di-log). Audit `gate.created`/`gate.revoked` (tx terpisah, tanpa token).
- DELETE memastikan perangkat milik event itu lewat ListDevices sebelum mencabut.
- Check-in manual: alasan 5..200 karakter wajib; `source='panel'`, `entry_method='panel'`, `recorded_by`; audit `attendance.manual` MEMUAT teks alasan (kebutuhan "alasan wajib, diaudit"; panitia diminta tidak menulis data pribadi). Sinkron ke mitra `POST passes/{ref}/checkin` best effort setelah commit (timeout 5 dtk, galat hanya di-log).

## Sertifikat

- Nomor seri `{seq:03}/SERT/{ORG}/{bulan_romawi}/{tahun}`; seq per (org, tahun) lewat `INSERT ... ON CONFLICT DO UPDATE ... RETURNING` di tx penerbitan. Bulan/tahun diambil dari `events.closed_at` dalam WIB (`idfmt.WIB`, zona tetap +7, tanpa tzdata). seq > 999 tidak dipotong.
- verify_code: 16 byte acak, Crockford base32 tanpa padding = 26 karakter; input dinormalkan (huruf besar, buang spasi/strip, O->0, I/L->1, tolak U).
- Syarat terbit: registrasi confirmed, ada attendance, event closed, user belum erase. Idempoten: registrasi dikunci `FOR UPDATE`, sertifikat yang sudah ada dikembalikan sebelum counter dinaikkan (replay tidak memakan nomor). Render PDF di dalam tx; gagal render = rollback (counter tidak terpakai).
- Nama: `certificate_name`, fallback `users.full_name`, spasi dirapikan. Validasi NFC/3..80 adalah tugas PATCH registrasi (tidak menambah dependensi golang.org/x/text). Auto-shrink: satu baris 40..26 pt, lalu dua baris 32..16 pt (kata terlalu panjang dipecah per karakter). Glyph tak ada -> '?'.
- QR digambar sebagai vektor dari matriks boombuler (level M) dengan latar putih dan quiet zone 4 modul; isi `PUBLIC_BASE_URL/verify/{kode}`.
- Watermark `SPESIMEN, PROTOTIPE TUGAS KULIAH AIS` selama env `CERT_OFFICIAL` bukan `true` (dibaca langsung dari env); pratinjau memakai `PRATINJAU`, seri contoh `000/...`, tanpa baris DB/counter, `Cache-Control: private, no-store`.
- Terbit ulang (SHOULD, sudah dibuat): reason_code `^[a-z][a-z_]{2,39}$` (mis. name_correction), seri dan kode tetap, versi baru di certificate_files, bytea versi lama di-NULL-kan, nama diambil ulang dari registrasi, audit tanpa nilai nama, outbox `certificate.reissued`.
- /verify mengembalikan tepat {status: valid|revoked|unavailable, name, event, date(YYYY-MM-DD WIB)}; erase -> `unavailable` dengan name null; kode tak dikenal -> 404.

## Penutupan event dan consumer

- Tutup manual hanya dari `published` (409 `EVENT_ALREADY_CLOSED` / `EVENT_NOT_PUBLISHED`); dialog GET menghitung hadir, tidak hadir, nama perlu dicek (kosong, huruf kecil semua, kapital semua, satu kata, <3 atau >80), tiket belum tersinkron, sertifikat terbit.
- `RunAutoClose`: tiap `CERT_AUTOCLOSE_INTERVAL` (default 30 dtk), `UPDATE ... WHERE id IN (SELECT ... status='published' AND ends_at+close_grace <= now() ... FOR UPDATE SKIP LOCKED LIMIT 50) RETURNING` + audit + outbox `event.closed` di tx yang sama (aman untuk banyak worker).
- Consumer `certificates` (prefetch 1): event.closed -> fan-out certificate.requested (processed_messages di tx yang sama) lalu cabut perangkat gerbang event itu best effort; certificate.requested -> Issue (MarkProcessed di tx yang sama); attendance.recorded -> Issue bila event sudah closed. Payload rusak -> `mq.Permanent`.

## Audit API dan monitor

- Audit org: difilter `org_id` dari URL, tanpa `ip_trunc`; admin: semua filter + `ip_trunc`. Paging `before_seq` + `limit` (maks 200), respons `next_before_seq`.
- /admin/audit/verify memanggil `audit.Verify` dan memperbarui gauge `audit_chain_valid`.
- Monitor tiap `MONITOR_INTERVAL` (default 30 dtk): stage confirmed_no_ticket (>2 mnt), ticket_unsynced (>5 mnt), payment_creating (>5 mnt), unpaid_overdue (expires_at + 5 mnt), certificate_missing (>10 mnt setelah close), outbox_pending (>1 mnt), dlq (QueueDeclarePassive `mq.DLQName` untuk `mq.MainQueues`), webhook_failed (absensiclient.Status). Nilai -1 = tidak bisa diperiksa.

## Tes

- Unit: nomor seri + bulan Romawi zona Jakarta (1 Nov 00.30 WIB = XI, tahun baru), verify_code, PDF terbentuk, nama 80 karakter muat (termasuk satu kata 80 huruf W), layout QR, Standard Webhooks (sah, rotasi, body/id/secret salah, toleransi, replay timestamp lama), invarian kehadiran, query audit, monitor.
- Integrasi (`-tags integration`, lewat heavy.sh): alur webhook -> attendance (replay = 1 efek, event lain ditolak, signature salah 401) -> tutup -> fan-out -> terbit (replay tidak memakan nomor) -> webhook 10 mnt setelah close tetap terbit -> dua event org sama dapat nomor berbeda -> terbit ulang -> /verify -> rantai audit utuh; auto-close.
