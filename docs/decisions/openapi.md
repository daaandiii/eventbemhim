# Keputusan agen openapi (M0): kontrak OpenAPI 3.1 v0

Berkas: `backend/api/openapi.yaml` (core) dan `absensi/api/openapi.yaml` (mitra absensi).
Validasi: `npx -y @redocly/cli@2.0.8 lint <berkas>` (konfigurasi bawaan `recommended`): **0 error, 0 warning** untuk kedua berkas (17 Okt 2026 04:33 WIB). Versi @redocly/cli 2.0.8 tersedia persis seperti yang diminta.

## Ringkasan jumlah operasi

Core: **73 operasi**, 98 schema komponen.

| Tag | Jumlah | x-authz |
|---|---|---|
| Auth | 12 | public (10), participant (logout-all, google/unlink) |
| Me | 11 | participant |
| Publik | 5 | public (termasuk `GET /api/healthz`) |
| Peserta | 6 | participant |
| Panitia | 22 | org-member |
| Admin | 13 | admin |
| Webhook | 2 | hmac-tripay, hmac-absensi |
| Stream | 2 | participant |

Absensi: **14 operasi** (13 path + 1 `webhooks.scanEvent`), 21 schema komponen.

| Tag | Jumlah | x-authz |
|---|---|---|
| Passes | 4 | core-api-key |
| Devices | 4 | core-api-key (3), public (`POST devices/enroll`) |
| Scans | 2 | device-key (`POST scans`), core-api-key (`GET scans/recent`) |
| Deliveries | 4 | core-api-key (3), hmac-absensi (webhook keluar) |

`x-report: true` ada di 12 operasi: loginUser, createRegistration, createPayment, handleTripayCallback, getMyRegistration, verifyCertificate, closeEvent, getParticipant360, adminIntegrationFlows, receiveAbsensiWebhook (core), serta upsertPass dan createScan (absensi).

## Default yang saya ambil (tanpa bertanya)

1. **Path ditulis lengkap** (`/api/v1/...`, `/absensi/api/v1/...`), dan `servers` berisi origin saja (`https://bemhim.dandi.biz.id`, `http://127.0.0.1:3017`, serta `http://absensi:8080` untuk absensi). Alasannya, gateway tidak men-strip prefix, sehingga pola chi sama persis dengan path di spec. Klien openapi-fetch cukup memakai `baseUrl: ""`.
2. `/healthz` dan `/readyz` (probe internal) **tidak** dimasukkan ke kontrak. `GET /api/healthz` dimasukkan dengan tag Publik.
3. **Skema keamanan.** Yang diminta: bearerAuth (JWT), coreApiKey (`X-Api-Key`), deviceKey (`X-Device-Key`), hmacTripay (`X-Callback-Signature`), dan hmacAbsensi (`webhook-signature`). Header `webhook-id`/`webhook-timestamp` dan `X-Callback-Event` didokumentasikan sebagai parameter header. Tambahan: **`sseTicket`** (apiKey di query `ticket`) khusus `GET /api/v1/stream`, dengan x-authz `participant`.
4. Operasi publik memakai `security: []`. `GET /api/v1/events/{slug}` memakai `security: [{}, {bearerAuth: []}]` (bearer opsional) sehingga field `viewer` bisa memuat journey untuk CTA.
5. Refresh/logout memakai cookie `__Host-ebh_rt` yang didokumentasikan sebagai parameter cookie, dengan x-authz `public`.
6. **Galat** memakai `application/problem+json` dengan schema `Problem` {type, title, status, detail, code, request_id, (instance, errors)}, ditambah header `X-Request-Id`; 429 juga menyertakan `Retry-After`. Setiap operasi punya `default` → InternalError.
   Pengecualian: callback Tripay membalas `{success}` (TripayAck) sesuai §4a, baik 200 maupun 401.
7. **Paginasi** memakai cursor: `{items, pagination{next_cursor, limit, total}}` dengan schema `<X>List`.
8. Journey: `{code, flags[delayed|ready_to_scan], reason, next_action{kind, deadline_at}}`. Nilai `kind`: pay, wait_ticket, show_ticket, wait_certificate, download_certificate, register_again, none.
9. **Ticket** tidak pernah berisi code/short_code. Kedua nilai itu hanya keluar dari `GET /api/v1/tickets/{ticketId}/qr` (JSON `TicketQr`, no-store), karena frontend merender QR dengan qrcode.react.
10. Purpose consent: `privacy_notice` dan `promotion`. Daftar consent ikut dikirim di `GET /me` (tidak ada endpoint GET consents terpisah).
11. **Endpoint tambahan** yang tidak tertulis eksplisit di §6, tetapi tersirat dari §4:
    - `DELETE /orgs/{orgId}/events/{eventId}/gates/{gateId}` (cabut perangkat);
    - `POST .../gates/resync` (tombol "Sinkronkan ulang gerbang", §4c);
    - `POST /orgs/{orgId}/refunds/{refundId}/complete` ("Tandai sudah dikembalikan", §4b);
    - `POST /admin/orgs` dan `POST`/`DELETE /admin/orgs/{orgId}/members[/{userId}]`;
    - `GET /absensi/api/v1/passes/{ticket_ref}` ("Cek sinkron mitra", §4g);
    - `webhooks.scanEvent` (webhook keluar absensi, OpenAPI 3.1).
12. Metode yang tidak disebut di PLAN: `POST auth/google/unlink`, `POST me/erase` (body `confirm: "HAPUS"`), dan `GET admin/audit/verify` (read-only). Penutupan event memakai `POST .../close` dengan body `{acknowledged}` dan membalas 202 `CloseEventResult`.
13. Nama parameter path dibuat semantik (`{slug}` untuk GET publik, `{eventId}` untuk POST registrations). chi menyimpan nama parameter per pola rute, jadi keduanya tidak bentrok. Tidak ada dua template yang identik.
14. Uang memakai `integer`/`int64` rupiah dengan sufiks `_idr`, kecuali field mentah Tripay. Waktu memakai `format: date-time` (RFC 3339).
15. Spec dibangkitkan oleh skrip Python sekali pakai di scratchpad (tanpa dependensi). **Berkas YAML di repo adalah sumber kebenaran**, dan perubahan berikutnya dilakukan langsung di YAML lewat orkestrator.
