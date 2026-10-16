# ADR-0003: Waktu disimpan UTC, ditampilkan per zona event (default WIB)

- **Status:** Diterima
- **Tanggal:** 2026-10-17
- **Terkait:** [ADR-0004](0004-audit-trail-rantai-hmac.md), [glossary.md](../architecture/glossary.md), [PLAN.md §2–§3.4](../PLAN.md#34-platform-go-internalplatform)

## Konteks

- Data waktu mengalir lintas **tiga sistem**: core (Postgres `eventbem`), mitra absensi (Postgres `absensi`), dan Tripay (eksternal, `expired_time` dan `paid_at` dalam detik Unix). Webhook mitra memakai header `webhook-timestamp` (detik Unix) yang dicek toleransinya.
- P1 menempatkan **standar data** sebagai bagian Data Architecture, dan P5 menyebut konsistensi data sebagai tantangan utama integrasi Level 1. Waktu yang ambigu (tanpa zona) merusak urutan pembayaran, jendela pendaftaran, kehadiran, dan audit.
- Pengguna berada di Indonesia; tampilan harus berbahasa Indonesia dengan format seperti "Sabtu, 24 Oktober 2026, 09.00 WIB". Event bisa saja diadakan di zona lain (WITA/WIT).
- Rantai audit ([ADR-0004](0004-audit-trail-rantai-hmac.md)) menghitung MAC dari stempel waktu, sehingga representasinya harus deterministik.

## Keputusan

1. **Penyimpanan:** semua kolom waktu bertipe `timestamptz` dan diperlakukan sebagai UTC. Semua kontainer berjalan dengan `TZ=UTC`; pgx men-scan nilai dalam UTC.
2. **Zona event:** kolom `events.timezone` (nama IANA), default `Asia/Jakarta`. Batas "hari" event, jendela pendaftaran, dan penutupan otomatis dihitung dalam zona event.
3. **Tampilan:** konversi hanya di tepi (presentasi). Paket `idfmt` di backend dan formatter di web menampilkan tanggal berbahasa Indonesia beserta singkatan zona (WIB/WITA/WIT), mis. "Sabtu, 24 Oktober 2026, 09.00 WIB".
4. **Pertukaran antarsistem:** waktu dikirim sebagai RFC 3339 dengan offset (`Z`) di JSON, atau detik Unix bila kontrak pihak luar memintanya (Tripay `expired_time`, Standard Webhooks `webhook-timestamp`). Tidak pernah dikirim sebagai string lokal tanpa offset.
5. **Jam disuntikkan:** antarmuka `Clock` dipakai oleh sweeper, penutupan otomatis, dan seed, sehingga tes bisa memakai waktu tetap.
6. **Audit:** `ts` dipotong ke mikrodetik dan dimasukkan ke MAC sebagai `UnixMicro()`, sehingga hasil verifikasi tidak bergantung pada zona proses.
7. **Uji regresi:** tes round-trip dijalankan juga dengan `TZ=Asia/Jakarta` untuk membuktikan tidak ada ketergantungan pada zona host.

## Alternatif yang dipertimbangkan

| Alternatif | Alasan ditolak |
|---|---|
| Menyimpan waktu lokal WIB (`timestamp without time zone`) | Ambigu bila event di zona lain atau data dari Tripay/mitra; perbandingan lintas sistem rawan selisih 7 jam. |
| Kontainer ber-`TZ=Asia/Jakarta` | Ketergantungan tersembunyi pada konfigurasi host; bug baru muncul saat dipindah server. |
| Menyimpan detik Unix (bigint) | Kehilangan fungsi tanggal Postgres dan keterbacaan saat audit manual. |

## Konsekuensi

**Positif**
- Urutan kejadian konsisten di core, mitra, dan Tripay; alur macet dan kedaluwarsa dihitung tanpa selisih zona.
- MAC audit deterministik dan dapat diverifikasi ulang di mesin mana pun.

**Negatif dan mitigasi**
- Setiap tampilan wajib melewati formatter. Mitigasi: helper tunggal (`idfmt` dan formatter web) dan larangan memformat tanggal secara manual.
- Peserta di luar WIB melihat waktu event dalam zona event, bukan zona perangkat. Mitigasi: singkatan zona selalu ditampilkan.
