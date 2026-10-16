# A2-payment: Tripay, ledger, refund, tripaysim (keputusan default)

Ditulis oleh agen A2-payment. Sumber: docs/PLAN.md §4a, §4b, §16 dan docs/spec/plan-delta.md §4a/§4b.

## Struktur

- `internal/payment/tripay`: Sign (vektor resmi di unit test), VerifyCallbackSignature (trim, lowercase, hex-decode, `hmac.Equal`), klien REST (kanal cache 5 mnt, create, detail, `merchant/transactions?merchant_ref=`), decoder toleran tipe (`Int64`, `Float`, `String`, `Time`). Galat 4xx/`success:false` = permanen (CREATE_FAILED); timeout/5xx/parse = transien (tetap CREATING).
- `internal/payment/tripay/tripaytest`: Fake Tripay (quirk tipe, 400 JSON, mode down 503, create lambat). Reference unik per instans karena `provider_ref` UNIQUE.
- `internal/payment`: interface netral `Provider` (Name, Channels, Create, Status, Lookup, ParseCallback) + adapter `TripayProvider`. `Lookup` ditambahkan untuk rekonsiliasi create yang timeout.
- `internal/ledger`: `Insert` (ON CONFLICT DO NOTHING, idempoten), `Find`, `RecordRefund` (entri `refund` keluar dengan `reverses_entry_id` = pemasukan tiket), handler panitia.
- `cmd/tripaysim`: biner terpisah (`go run ./cmd/tripaysim`), tidak masuk Dockerfile.

## Rute

| Rute | Policy |
|---|---|
| GET /payments/channels?amount= | Public |
| POST /registrations/{id}/payments (Idempotency-Key wajib) | Participant (pemilik; lain 404) |
| GET /payments/{id} | Participant (pemilik) |
| POST /payments/{id}/check (throttle 30 dtk via `last_checked_at`, 429 + Retry-After) | Participant |
| POST /payments/callback/tripay | HMACTripay |
| GET /orgs/{orgID}/ledger?event_id=&limit=&before= | OrgMember |
| POST /orgs/{orgID}/ledger/sponsor, /ledger/expense | OrgMember |
| POST /orgs/{orgID}/ledger/{entryID}/reverse (hanya sponsor/pengeluaran, catatan wajib) | OrgMember |
| GET /orgs/{orgID}/ledger/export?event_id= (CSV, formula dinetralkan dengan awalan ') | OrgMember |
| GET /orgs/{orgID}/refunds?status= | OrgMember |
| POST /orgs/{orgID}/refunds/{refundID}/mark-completed (catatan wajib) | OrgMember |

Param org memakai `{orgID}` (nama yang dibaca guard RequireOrgMember A1b).

## Keputusan

- Env tambahan (opsional): `PAYMENT_EXPIRY_MINUTES` (default 120) dan `PAYMENT_EXPIRY_SHORT_MINUTES` (default 45, untuk QRIS/QRIS_SHOPEEPAY/DANA/SHOPEEPAY); hasilnya dijepit ke rentang resmi per kanal (§16). Allowlist default: QRIS, BRIVA, BNIVA, MANDIRIVA, BCAVA, DANA, SHOPEEPAY.
- Fee: merchant T38300 membebankan fee ke pelanggan, jadi `amount` respons = harga + fee_customer. Ledger `ticket_income` = harga tiket (`payments.amount`), `fee` hanya bila fee_merchant > 0. Nominal create yang tidak cocok ditandai `needs_review=create_amount_mismatch` (tidak memblokir).
- Cek nominal PAID (`total_amount − fee_customer == amount` dan `amount_received == total_amount − total_fee`) ada di ApplyProviderStatus, jadi berlaku untuk callback, sweeper, dan cek manual. Gagal: tidak dikonfirmasi, `needs_review=amount_mismatch`, audit `payment.amount_mismatch`, outcome `rejected`, balasan 200 (retry Tripay tidak akan memperbaiki).
- Callback: event selain `payment_status` dan body rusak dibalas 400 `success:false`; signature salah 401 + audit standalone `payment.callback_rejected`; galat DB/detail 503. Semua callback disimpan di `payment_callbacks`; payload callback yang signature-nya salah TIDAK disimpan (hanya sha256), karena isinya tidak tepercaya.
- Skema A1a tidak punya UNIQUE(reference,status) dan kolom raw body/header/IP di `payment_callbacks`. Idempotensi dijamin mesin status (status sama = duplicate) dan UNIQUE ledger; body valid disimpan sebagai jsonb `payload`.
- `TRIPAY_CALLBACK_IP_ALLOWLIST`: selalu log-only (IP di reqctx sudah dipotong /24 atau /48 dan bisa di balik proxy); hanya warning bila di luar allowlist.
- `TRIPAY_CALLBACK_VERIFY=detail`: status callback dikonfirmasi lewat transaction/detail (di luar tx) sebelum diterapkan.
- PAID terlambat memakai `seats.Acquire(..., seats.IgnoreWindow())` milik events: jendela daftar diabaikan (pembayaran dimulai saat jendela terbuka), status published dan kapasitas tetap dicek. Bila user punya baris aktif lain untuk event yang sama: refund `duplicate_payment`. PAID untuk registrasi `refunded` juga `duplicate_payment`.
- Urutan lock event: PAID mengunci event `FOR SHARE` (jalur pending) atau `FOR UPDATE` lewat seats (jalur terlambat), selalu setelah registrasi dan payment.
- Setelah confirmed, attempt aktif lain diberi `superseded_at` (bila tetap dibayar: refund duplicate_payment).
- REFUND dari provider: payment REFUND, refunds `provider_refund` completed (atau refund pending yang ada ditutup), reversal ledger. "Sudah hadir" = tiket `used` ATAU ada baris `attendances`; bila hadir, registrasi tetap confirmed dan payment `needs_review=refund_after_attendance`. Belum hadir: registrasi refunded, tiket issued -> void (version+1) + outbox `ticket.revoked`.
- Nominal refund = `payments.amount` (yang diterima org); fee pelanggan tidak ikut dikembalikan otomatis.
- "Ganti metode" (SHOULD) dibuat: POST payments dengan metode lain saat attempt UNPAID aktif -> attempt lama superseded, respons membawa `warning`. Attempt CREATING aktif -> 409. Metode sama -> attempt aktif dikembalikan (double-click).
- Sweeper (`RunSweeper`, advisory lock `0x4542485000000001`, tick 1 mnt, putaran pertama 10 dtk setelah start): klaim `SKIP LOCKED LIMIT 50` di tx pendek, I/O di luar tx. CREATING: Lookup; tidak ada dan umur > 10 mnt -> CREATE_FAILED. UNPAID belum kedaluwarsa: cek lagi paling lambat 10 mnt; sudah kedaluwarsa: cek lagi 5 mnt; lewat expires_at + 60 mnt -> EXPIRED + needs_review (`unpaid_after_hard_limit` atau `provider_unreachable` bila Tripay down). Registrasi `pending_payment` dengan hold habis dan tanpa attempt CREATING/UNPAID -> expired (+ audit). Provider `seed` dan `simulated` dilewati.
- Event outbox: `ticket.requested{registration_id}`, `ticket.revoked{ticket_id}`, `payment.expired{payment_id}` (hanya untuk EXPIRED, tidak untuk FAILED).
- SKU order item = `EV-` + 8 hex awal event id (tabel events tidak punya slug).
- Audit aksi: payment.create_started/created/create_failed/superseded/paid/expired/failed/refunded/amount_mismatch/refund_unexpected/callback_rejected, payment.late_accepted, registration.confirmed/refunded/expired, refund.created/completed, ledger.sponsor_recorded/expense_recorded/entry_reversed/exported.
- Helper untuk agen lain: `payment.LatestForRegistration(ctx, q, regID)` dan `payment.GetView` (untuk halaman /app/pendaftaran/{id}).
- `customer_phone` tidak dikirim: kanal di allowlist default tidak mewajibkannya (OVO dan sejenisnya tidak diaktifkan). Ke Tripay hanya nama dan email (§8.4).
- Cek amount_received hanya dilakukan bila amount_received dan total_fee ada di respons (daftar merchant/transactions bisa tidak lengkap); total_amount − fee_customer selalu dicek bila keduanya ada.
