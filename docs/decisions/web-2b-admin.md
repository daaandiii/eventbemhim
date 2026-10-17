# Keputusan web fase 2b: jalur admin

Tanggal: 2026-10-17. Wilayah: `web/src/pages/admin/**`, `web/src/mocks/admin.ts`, blok `2b:admin`
di `copy/id.ts` dan `api/errors.ts`. Kontrak: `eventbemhim-prod/backend/api/openapi.yaml`, handler
`internal/admin/dsr.go`, `internal/payment/{review,reconcile}.go`, `internal/ops/{ops,flows}.go`.

1. **Rute baru** (relatif `/admin`): `hak-subjek`, `hak-subjek/:dsrId`, `tinjauan-pembayaran`,
   `rekonsiliasi`. Urutan nav: Pengguna, Penyelenggara, Integrasi, Tinjauan pembayaran,
   Rekonsiliasi, Hak subjek data, Verifikasi audit. Ikon: ListChecks, Scales, IdentificationCard.
   Halaman DSR dan detailnya halaman terpisah (bukan dialog) agar URL detail bisa dibagikan antar
   admin dan tombol kembali browser bekerja; filter status disimpan di `?status=` (bawaan `open`).
2. **Lencana DSR di nav**: jumlah `summary.open`, berwarna rust bila `summary.overdue > 0`; teks
   pembaca layar menyebut keduanya. Memakai kunci kueri yang sama dengan halaman (status=open)
   sehingga satu permintaan, `staleTime` 60 detik karena backend mengaudit setiap akses daftar
   (`admin.dsr.listed`). Konsekuensi: membuka halaman admin mana pun menulis satu entri audit per
   menit paling banyak. Dianggap wajar untuk volume admin; bila mengganggu, backend bisa
   menambah endpoint ringkasan tanpa audit.
3. **Tenggat DSR**: hitung mundur memakai jam klien yang berdetak per menit; status lewat tenggat
   memakai `overdue` server ATAU `due_at < sekarang`. Lewat = lencana rust "Lewat X", kurang dari
   24 jam = kuning "Sisa X", selebihnya netral. DataTable tidak mendukung warna baris, jadi sorotan
   merah diwujudkan sebagai lencana (ikon + teks), bukan latar baris.
4. **Catat permintaan**: subjek lewat email ATAU user_id (radio), `received_at` dari input
   datetime-local ditafsirkan WIB lalu dikirim ISO UTC; validasi klien meniru `createDSR` (masa
   depan > 5 menit, > 90 hari, catatan > 1000). Setelah berhasil langsung pindah ke detail.
5. **Ubah status**: pilihan status dibatasi transisi backend (received -> in_progress|completed|
   rejected; in_progress -> completed|rejected). Ditolak wajib catatan (dicek klien, server tetap
   422 NOTE_REQUIRED). Catatan dikosongkan dikirim `note: null`. Hanya field yang berubah dikirim.
   409 DSR_CLOSED memicu muat ulang detail.
6. **Ekspor**: unduhan ber-Bearer dengan nama berkas dari `Content-Disposition` (filename* atau
   filename, hanya nama dasar), cadangan `data-pribadi-dsr-<8 karakter id>.json`. Tidak memakai
   `downloadWithAuth` karena helper itu menuntut nama berkas di muka. Tombol hanya untuk permintaan
   terbuka dengan akun subjek masih ada.
7. **Hapus akun subjek**: hanya jenis `erasure` + terbuka + akun ada; ConfirmDialog destruktif
   (fokus awal Batal), tombol aktif hanya bila input persis `HAPUS` (huruf besar, spasi dipangkas).
   Jenis lain menampilkan penjelasan, bukan tombol nonaktif.
8. **Peta galat**: kode khusus admin (DSR_CLOSED, DSR_KIND_MISMATCH, SUBJECT_UNAVAILABLE,
   SUBJECT_NOT_FOUND, RECONCILE_RUNNING) masuk `problemCodeCopy` blok 2b:admin. Kode yang dipakai
   jalur lain (PAYMENT_IN_PROGRESS, ALREADY_ERASED, NOTE_REQUIRED, INVALID_TRANSITION) dipetakan
   lokal di `dsr-model.ts` (`dsrErrorMessage`) agar tidak mengubah pesan jalur akun/panel.
9. **Tinjauan pembayaran semua org**: baca saja sesuai tugas; tindakan (cek ulang, terima, refund,
   tandai selesai) tetap di panel org lewat tautan `/panel/<org_id>/tinjauan-pembayaran`. Filter
   org (dari daftar org admin), keadaan open/resolved, ID event (UUID divalidasi klien). Status
   tinjauan sebagai lencana; status Tripay mentah ditampilkan mono sebagai data teknis.
10. **Rekonsiliasi**: daftar `limit=14`; tombol jalankan dengan input hari 1 sampai 14 (bawaan 7,
    sesuai saran backend). 202 menampilkan pesan + toast lalu memuat ulang daftar setelah 5 detik;
    409 memakai salinan RECONCILE_RUNNING; 503 memakai salinan "pembayaran online belum
    dikonfigurasi". Status memakai `status_label` server bila ada, tone dari `status`; nilai tak
    dikenal netral. Rincian item di dalam Disclosure.
11. **Integrasi**: label cek kesehatan baru (privacy_notice, payment_mode, email, payment_review);
    kartu payment_review yang tidak ok menautkan ke tinjauan pembayaran admin. Kartu
    `email_warnings` (warning = kuning, info = netral) di atas kartu email; `email_breakdown_24h`
    sebagai tabel di dalam kartu email dengan saran (hint) tertulis di bawah label (bukan tooltip,
    agar terbaca di sentuh/pembaca layar). Status email `deferred` dan `sending` diberi label.
    Alur `email_blocked_24h` > 0 disorot rust ("N tertahan konfigurasi"), `email_deferred_1h`
    memakai kuning seperti alur lain. Antrean dikenal diberi label di bawah nama mentah, termasuk
    `notifications-auth` = "Notifikasi akun (OTP)"; judul dialog DLQ tetap nama mentah (tes lama).
12. **admin_requires_google**: bila `is_admin` false dan `Me.admin_requires_google` true,
    AdminLayout menampilkan halaman "Akses admin memerlukan masuk dengan Google" dengan tombol
    Google dan tombol "Keluar dari sesi ini" (header sudah punya "Keluar"). `return_to` Google
    hanya menerima /app, /panel, /events, jadi setelah masuk pengguna mendarat di /app. Pemberitahuan
    serupa di Profil/panel adalah wilayah jalur akun.
13. **Tipe**: tipe 2b diturunkan dari `schema.d.ts` dengan enum dilonggarkan ke string (kind,
    status, severity, action, level) supaya nilai baru setelah review backend tidak memecah
    render. Tipe lama di `api.ts` tidak diubah.
14. **Mock** (`mocks/admin.ts`): tiga DSR contoh (satu erasure lewat tenggat, satu access diproses,
    satu selesai dengan akun terhapus), dua item tinjauan (open dan resolved), dua laporan
    rekonsiliasi (ada selisih, cocok), cek kesehatan baru, peringatan/rincian email, antrean
    notifications-auth. Saklar `adminDb.reconRunning` dan `adminDb.paymentMode = "off"` untuk 409/503.
    Semua data memakai nama "Contoh"/example.com.
15. Tidak ada stub `// STUB-2B` di wilayah admin (scaffold tidak membuat stub admin).

## Perbaikan review jalur admin

- Rekonsiliasi "Sebagian": di bawah grid ringkasan ada Alert peringatan berisi satu baris per angka > 0 dari `unverified`, `verify_errors`, `undecodable`, `other_mode` (helper `partialNotes`). `other_mode` belum ada di openapi, jadi tipe `Reconciliation.summary` dibuat Partial plus `other_mode?` agar toleran. Mock admin menambah laporan partial dengan `truncated=false`, `unverified=2`, `other_mode=1`.
- Form "jalankan sekarang": kolom hari kosong secara bawaan; bila kosong `days` tidak dikirim (server memakai PAYMENT_RECONCILE_DAYS) dan pesan sukses memakai `res.days`. Teks bantuan baru `admin.recon.daysHint`; pesan galat tetap `admin.recon.daysHelp`. Satu asersi tes lama disesuaikan karena teks bantuan sengaja berubah.
- Tinjauan pembayaran: kolom "Status Tripay" berupa StatusBadge (ikon + label lewat `paymentStatusLabel`); kode tak dikenal netral dengan ikon tanda tanya dan kode mentah sebagai label.
- Integrasi: kartu `payment_review` yang tidak ok menampilkan dua tautan, "Lihat tinjauan pembayaran" dan "Lihat rekonsiliasi", karena status degraded bisa berasal dari rekonsiliasi yang gagal, basi, atau belum pernah jalan.
