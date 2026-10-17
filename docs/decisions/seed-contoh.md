# Keputusan: mode seed contoh produksi (`seed --contoh`)

- Nama flag `--contoh` (flag Go, juga `-contoh`); argumen lain ditolak (exit 2).
- Pagar: `CONTOH_CONFIRM` wajib sama dengan host `PUBLIC_BASE_URL` (case-insensitive); host lokal localhost/127.0.0.1/::1 setara satu sama lain. `DEMO_MODE` tidak diperiksa. Pagar jalan sebelum koneksi DB.
- Penanda "Data contoh": tabel events tidak punya kolom is_demo; API menurunkan `is_demo` dari `users.is_demo` pembuat. Maka `created_by` = akun sintetis `tim.contoh@example.com` (is_demo, tanpa sandi, bukan anggota org). Slug tidak diberi awalan `demo-`.
- Penanda teks juga di `summary` (kartu), bukan hanya `description`: keduanya diawali "Event contoh untuk memperkenalkan EventBEMHIM.".
- Event berbayar (tambahan user): 1 event Rp25.000, published, masa depan, `registration_opens_at` = now - 14 hari, `registration_closes_at` = now - 1 hari; tanpa pendaftar. Ditolak `REGISTRATION_CLOSED` oleh seats.Check.
- Registrasi tidak lewat HTTP (handler terikat principal), tetapi mereplikasi langkah handler jalur gratis: kunci user, seats.Lock + seats.Check (status/jendela/kuota), consent privacy_notice versi aktif, insert confirmed (amount 0, certificate_name ternormalisasi), outbox ticket.requested. Audit memakai aksi yang sama dengan source_system=seed, actor system.
- `created_at` registrasi disebar dalam 6 hari terakhir (setelah jendela dibuka) agar dasbor terlihat wajar; tiket tetap diterbitkan worker saat seed.
- Idempoten: event `ON CONFLICT (slug) DO NOTHING`, jadwal tidak digeser; event bertabrakan slug yang bukan buatan akun contoh dilewati. Pendaftar ditambah sampai target.
- Org yang ada: hanya `contact_email` NULL diisi PDP_CONTACT_EMAIL. Seed service compose tidak meneruskan PDP_CONTACT_EMAIL, jadi `scripts/ops/contoh.sh` meneruskannya dengan `-e` (dibaca dari .env, tidak dicetak). Saran untuk orkestrator: tambahkan `PDP_CONTACT_EMAIL: ${PDP_CONTACT_EMAIL:-}` ke environment service seed.
- Freeze deploy: `OPS_SQL_FREEZE` (scripts/ops/lib.sh) kini melewati event buatan akun seed is_demo, agar 7 event contoh tidak memblokir deploy di hari-H palsu. Masa sibuk backup tidak diubah.
- Pembatalan: SQL di docs/ops/contoh.md (A sembunyikan = draft; B hapus permanen dengan pengaman), divalidasi di DB lokal dalam transaksi yang di-ROLLBACK.
