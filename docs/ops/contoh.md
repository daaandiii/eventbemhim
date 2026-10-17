# Data contoh di produksi (`seed --contoh`)

Mode seed khusus agar halaman publik produksi tidak sepi. Berbeda dari seed demo (`make seed`,
hanya instans demo, butuh `DEMO_MODE=true`), mode ini aman dijalankan di instans berisi peserta
nyata: tidak ada pembayaran, ledger, refund, sponsor, perangkat gerbang, sertifikat, DLQ, maupun
akun yang bisa masuk, dan tidak pernah menghapus data.

## Isi

| Data | Rincian |
|---|---|
| Organisasi | `bem-unipi` (BEM UNIPI) dan `hima-ti` (HIMA Teknologi Informasi) dibuat bila belum ada. Org yang sudah ada tidak diubah, kecuali `contact_email` yang kosong diisi `PDP_CONTACT_EMAIL`. Tanpa anggota org. |
| 6 event gratis | Terbit, 4 sampai 38 hari ke depan (jam WIB wajar), di lingkungan UNIPI (Aula Utama, Lab Komputer Gedung B, Auditorium, dll.), kapasitas 40 sampai 200, pendaftaran terbuka (dibuka 7 hari sebelum seed, ditutup 2 jam sebelum mulai). Seminar, workshop, pelatihan, lomba, bakti sosial, webinar. |
| 1 event berbayar | `seminar-nasional-inovasi-kampus-bem`, Rp25.000, terbit, 34 hari ke depan, **pendaftaran sudah ditutup** (`registration_closes_at` = sehari sebelum seed). Halaman menampilkan harga dan tombol nonaktif "Pendaftaran ditutup"; `POST /events/{id}/registrations` ditolak `409 REGISTRATION_CLOSED`, jadi checkout Tripay mustahil. Tanpa pendaftar. |
| Penanda | Judul apa adanya; ringkasan dan deskripsi diawali "Event contoh untuk memperkenalkan EventBEMHIM.". Pembuat event = akun `tim.contoh@example.com` (`is_demo`, tanpa sandi), sehingga API memberi `is_demo: true` dan UI menampilkan chip "Data contoh". Kontak panitia event: alamat `@example.com`. |
| Pendaftar | 10 sampai 60 persen kapasitas tiap event gratis (total 215) dari 70 akun `peserta.contohNNN@example.com` (`is_demo`, tanpa sandi, nama Indonesia deterministik). Registrasi `confirmed` mengikuti aturan jalur event gratis (`seats.Lock` + `seats.Check`, consent privasi versi aktif, outbox `ticket.requested`), jadi tiket terbit lewat worker seperti biasa. Email ke `@example.com` selalu `suppressed` (`reserved_domain`). |
| Audit | `source_system = seed`, `actor_type = system`, `details.mode = contoh`. |

Akun contoh tidak bisa masuk: tanpa `password_hash`, OTP ke domain cadangan tidak pernah terkirim,
dan akun `is_demo` ditolak saat `DEMO_MODE=false`.

Event contoh tidak memicu freeze deploy H-1 s.d. H+1 (`OPS_SQL_FREEZE` di `scripts/ops/lib.sh`
melewati event buatan akun seed `is_demo`). Masa sibuk backup tetap menghitungnya.

## Menjalankan (server produksi)

Image seed = image api, jadi commit yang memuat mode ini harus sudah di-deploy lebih dulu.

```bash
cd /home/dandi/eventbemhim
scripts/ops/contoh.sh bemhim.dandi.biz.id
```

Setara manual (perlu `PDP_CONTACT_EMAIL` diteruskan sendiri bila ingin kontak org terisi):

```bash
docker compose --profile tools run --rm --no-deps -T -e CONTOH_CONFIRM=bemhim.dandi.biz.id seed --contoh
```

Pagar: `CONTOH_CONFIRM` wajib sama dengan host `PUBLIC_BASE_URL` (host lokal `localhost`,
`127.0.0.1`, `::1` dianggap setara). Tanpa itu seed menolak sebelum menyentuh DB. `DEMO_MODE` tidak
diperiksa. Seluruh penulisan berada dalam satu transaksi; gagal = tidak ada yang berubah.

Idempoten: jalankan ulang tidak menggandakan apa pun (slug dan email tetap; pendaftar hanya
ditambah sampai target). Event yang sudah ada tidak digeser jadwalnya. Bila sebuah slug contoh
sudah dipakai event lain (bukan buatan akun contoh), event itu dilewati tanpa diubah.

Keluaran berakhir dengan ringkasan, misalnya:

```
Ringkasan seed contoh:
  organisasi dibuat      : 0 (kontak dilengkapi: 2)
  event dibuat / sudah ada: 7 / 0 (gratis 6, berbayar pendaftaran ditutup 1)
  akun peserta contoh    : 70 (dilewati 0)
  pendaftar baru / total : 215 / 215 (tiket terbit lewat worker)
```

Periksa: `curl -s https://bemhim.dandi.biz.id/api/v1/events?when=upcoming | jq '.items[] | {slug, price_idr, is_demo, seats_taken}'`.

Catatan: event gratis contoh tetap terbuka untuk didaftari orang sungguhan (pendaftaran gratis
biasa, tiket terbit). Hapus atau sembunyikan sebelum pendaftaran nyata menumpuk bila tidak diinginkan.

## Membatalkan (jangan dijalankan tanpa keputusan)

Keduanya SQL langsung sebagai superuser, jadi **tidak** tercatat di audit trail; catat di
log operasional siapa dan kapan. Ambil backup dulu (`scripts/ops/backup.sh`).

Pilihan A, sembunyikan (bisa dibalik dengan `status = 'published'`): event menjadi draf, hilang
dari halaman publik, data pendaftar tetap ada.

```bash
docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U postgres -d eventbem <<'SQL'
UPDATE events e SET status = 'draft', updated_at = now(), version = e.version + 1
FROM users u
WHERE u.id = e.created_by AND u.email = 'tim.contoh@example.com' AND u.is_demo AND u.created_via = 'seed'
  AND e.status = 'published';
SQL
```

Pilihan B, hapus permanen event contoh beserta pendaftar dan akun contoh. Berhenti dengan galat
(tanpa perubahan) bila ada pendaftar bukan akun contoh, kehadiran, sertifikat, atau pembayaran di
event contoh; pada kondisi itu pakai pilihan A. Pass tiket yang sudah tersinkron ke Absensi
tertinggal sebagai baris yatim di DB Absensi (tidak berdampak; tiket inti sudah terhapus).
Organisasi tidak dihapus.

```bash
docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U postgres -d eventbem <<'SQL'
BEGIN;
CREATE TEMP TABLE contoh_ev ON COMMIT DROP AS
  SELECT e.id FROM events e JOIN users u ON u.id = e.created_by
  WHERE u.email = 'tim.contoh@example.com' AND u.is_demo AND u.created_via = 'seed';
CREATE TEMP TABLE contoh_user ON COMMIT DROP AS
  SELECT id FROM users
  WHERE (email LIKE 'peserta.contoh%@example.com' OR email = 'tim.contoh@example.com')
    AND is_demo AND created_via = 'seed';
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM registrations r WHERE r.event_id IN (SELECT id FROM contoh_ev)
               AND r.user_id NOT IN (SELECT id FROM contoh_user))
     OR EXISTS (SELECT 1 FROM attendances WHERE event_id IN (SELECT id FROM contoh_ev))
     OR EXISTS (SELECT 1 FROM certificates WHERE event_id IN (SELECT id FROM contoh_ev))
     OR EXISTS (SELECT 1 FROM payments WHERE event_id IN (SELECT id FROM contoh_ev))
     OR EXISTS (SELECT 1 FROM ledger_entries WHERE event_id IN (SELECT id FROM contoh_ev)) THEN
    RAISE EXCEPTION 'event contoh sudah berisi data nyata; pakai pilihan A (sembunyikan)';
  END IF;
END $$;
DELETE FROM tickets WHERE event_id IN (SELECT id FROM contoh_ev);
DELETE FROM registrations WHERE event_id IN (SELECT id FROM contoh_ev);
DELETE FROM consents WHERE event_id IN (SELECT id FROM contoh_ev);
DELETE FROM announcements WHERE event_id IN (SELECT id FROM contoh_ev);
DELETE FROM events WHERE id IN (SELECT id FROM contoh_ev);
DELETE FROM users WHERE id IN (SELECT id FROM contoh_user)
  AND NOT EXISTS (SELECT 1 FROM registrations r WHERE r.user_id = users.id)
  AND NOT EXISTS (SELECT 1 FROM tickets t WHERE t.user_id = users.id)
  AND NOT EXISTS (SELECT 1 FROM certificates c WHERE c.user_id = users.id);
COMMIT;
SQL
```

Menjalankan `scripts/ops/contoh.sh` lagi setelah pilihan B membuat data contoh baru dengan jadwal
segar relatif terhadap waktu jalan.
