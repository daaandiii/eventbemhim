# ADR-0004: Audit trail lintas sistem berbentuk rantai HMAC (tamper-evident)

- **Status:** Diterima
- **Tanggal:** 2026-10-17
- **Terkait:** [ADR-0001](0001-monolith-first-dan-mitra-terpisah.md), [ADR-0003](0003-waktu-dan-zona.md), [PLAN.md §8.2](../PLAN.md#82-audit-trail-rantai-mac-tamper-evident)

## Konteks

- Wajib 2: "Audit trail transaksi/aksi lintas sistem (siapa, kapan, apa, dari sistem mana)". Kelompok 3 menambahkan "audit trail pendanaan". Kriteria "Aplikasi Output dan Demo" (25%) mensyaratkan "audit trail berfungsi".
- Peristiwa yang diaudit berasal dari beberapa sistem: core, Tripay (callback), absensi (webhook pemindaian), Google OIDC (login), SMTP (pengiriman email), panel admin, seed, dan worker.
- Tabel log biasa bisa diubah diam-diam oleh siapa pun yang punya akses tulis. Panitia dan dosen perlu bukti bahwa catatan pendanaan tidak disunting setelah terjadi.
- Prinsip *least privilege* DB ([PLAN.md §8.3](../PLAN.md#83-db-least-privilege--rahasia)): role aplikasi `eventbem_app` bukan superuser dan bukan pemilik tabel.

## Keputusan

1. **Satu tabel `audit_log` tanpa foreign key**, kolom utama:
   - *kapan:* `seq` (bigint tanpa celah), `ts` (UTC, mikrodetik);
   - *siapa:* `actor_type`, `actor_id` (diturunkan dari kredensial terautentikasi, tidak pernah dari body), `ip_trunc` (/24 IPv4, /48 IPv6);
   - *dari sistem mana:* `source_system` ∈ {core, tripay, absensi, google-oidc, smtp, panel, seed, worker:&lt;nama&gt;};
   - *apa:* `action`, `entity_type`, `entity_id`, `subject_user_id`, `org_id`, `event_id`, `details_text` (JSON kanonis, hanya ID dan nama field, tanpa PII);
   - *pelacakan:* `request_id`, `correlation_id` (= `registration_id` untuk alur pendaftaran);
   - *rantai:* `kid`, `prev_mac` (UNIQUE), `mac`.
2. **Rumus MAC** dihitung di Go: `mac = HMAC-SHA256(AUDIT_HMAC_KEY[kid], json.Marshal([seq, ts.UnixMicro(), actor_type, actor_id, source_system, action, entity_type, entity_id, subject_user_id, org_id, event_id, request_id, ip_trunc, details_text, hex(prev_mac)]))`. Satu fungsi `canonicalPayload` dipakai saat menulis maupun memverifikasi. Proses menolak start bila kunci kosong.
3. **Serialisasi** lewat baris tunggal `audit_head(id=1, seq, last_mac)`. Helper transaksi mem-flush buffer audit sebagai pernyataan terakhir sebelum COMMIT, sehingga audit ikut atomik dengan perubahan bisnis dan rollback tidak meninggalkan celah. Event keamanan yang gagal (login gagal, tanda tangan salah) ditulis di transaksi terpisah.
4. **Proteksi DB:** trigger `BEFORE UPDATE/DELETE` (per baris) dan `BEFORE TRUNCATE` melempar galat; role aplikasi hanya punya INSERT dan SELECT pada `audit_log` dan `ledger_entries`.
5. **Jangkar eksternal:** setiap append juga ditulis ke log stdout; `audit_checkpoints` dibuat tiap 1 menit atau 50 entri, sehingga pemotongan ekor rantai terdeteksi.
6. **Verifikasi:** endpoint admin `/admin/audit/verify` mengembalikan `valid_until_seq`, `first_broken_seq`, head, dan status checkpoint; metrik `audit_chain_valid` diekspor ke Prometheus.
7. **Istilah di laporan:** "tamper-evident" (perubahan terdeteksi), **bukan** "tamper-proof".

## Alternatif yang dipertimbangkan

| Alternatif | Alasan ditolak |
|---|---|
| Tabel log biasa tanpa rantai | Perubahan atau penghapusan baris tidak terdeteksi. |
| Hash berantai tanpa kunci (SHA-256 saja) | Penyerang dengan akses DB bisa menghitung ulang seluruh rantai. HMAC mensyaratkan kunci yang tidak disimpan di DB. |
| Rantai dihitung trigger Postgres (pgcrypto) | Kunci harus berada di DB, sehingga pemilik DB bisa memalsukan rantai; sulit diuji di Go. |
| Ledger eksternal (blockchain, immudb) | Komponen tambahan yang berat untuk prototipe; tidak sebanding. |
| Hanya log aplikasi (stdout) | Tidak bisa di-query untuk 360-degree view dan laporan pendanaan; rotasi log menghapus bukti. |

## Konsekuensi

**Positif**
- Memenuhi "siapa, kapan, apa, dari sistem mana" secara eksplisit per kolom, sekaligus menjadi sumber feed "Aktivitas" peserta dan pelacakan alur koreografi ([ADR-0001](0001-monolith-first-dan-mitra-terpisah.md)).
- Audit pendanaan (pemasukan tiket, fee, sponsor di `ledger_entries`) dapat dibuktikan utuh lewat verifikasi rantai saat demo.

**Negatif dan mitigasi**
- `audit_head` menyerialkan semua penulisan audit, sehingga throughput tulis terbatas. Untuk skala event BEM/HIM (ratusan sampai ribuan peserta) ini memadai; tes konkurensi 2 pool × 50 goroutine membuktikan tidak ada celah urutan.
- Superuser DB tetap bisa menonaktifkan trigger, tetapi perubahannya **terdeteksi** oleh verifikasi MAC dan checkpoint. Karena itu disebut tamper-evident.
- Kunci `AUDIT_HMAC_KEY` wajib dijaga dan dirotasi lewat `kid` baru; baris lama tetap diverifikasi dengan kunci lamanya ([runbook.md](../ops/runbook.md#rotasi-kredensial)).
