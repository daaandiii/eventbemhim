# Keputusan jalur web 2b: panel-keuangan

Konteks: halaman keuangan panel panitia (kasus refund, tinjauan pembayaran, tab Keuangan event, dana org, kuitansi) untuk backend fase 1 di worktree `prod-ready`. Kontrak dibaca dari `backend/api/openapi.yaml` dan handler Go (`internal/ledger/{refunds,handlers,reconcile,report}.go`, `internal/payment/{review,receipt}.go`).

## Struktur
- Modul baru `web/src/features/panel/finance/` (types, api, format, components). Tidak mengubah `features/panel/api.ts` (bukan wilayah jalur ini); memakai ulang `panelRequest`, `pk`, `downloadWithAuth`.
- Tipe diturunkan dari `schema.d.ts`; enum yang bisa bertambah (status refund, status pembayaran, allowed_actions, source kuitansi) dilonggarkan ke `string` dan status tak dikenal dirender netral dengan label server.
- Kunci kueri kasus refund memakai awalan `pk.refundsAll` dan rekonsiliasi memakai awalan `pk.ledgerAll`, jadi invalidasi lama (Dana, Dasbor) tetap berlaku. Setiap mutasi uang menginvalidasi refund, ledger, dasbor, tinjauan, dan finance-summary.

## Galat
- `problemCodeCopy` global memetakan INVALID_METHOD, INVALID_AMOUNT, CHECK_THROTTLED, PROVIDER_UNAVAILABLE ke salinan checkout peserta. Menambah kunci yang sama di blok 2b akan bentrok (duplikat properti), jadi jalur ini memakai `financeError()` lokal: detail server didahulukan untuk kode keuangan (ALREADY_COMPLETED, ALREADY_DECIDED, NOTE_REQUIRED, INVALID_METHOD, REVIEW_NOT_OPEN, REVIEW_ALREADY_PAID, PROVIDER_NOT_PAID, PROVIDER_PAID, REVIEW_NO_PROVIDER, CHECK_THROTTLED, NOT_REVERSIBLE, ALREADY_REVERSED, RECEIPT_NOT_AVAILABLE, EXPORT_TOO_LARGE, dll.). Blok `2b:panel-keuangan` di `api/errors.ts` sengaja dibiarkan kosong.
- Untuk 409 yang berarti data usang, pesan ditambah "Daftar sudah dimuat ulang." karena mutasi selalu menginvalidasi daftar (onSettled).

## Kasus refund
- Label nav lewat kunci baru `nav.panel.refundCases` ("Kasus refund") di blok `2b:panel-keuangan-nav` (copy/id.ts); pemakaiannya di `PanelLayout.tsx` diganti (satu baris, diizinkan prompt). Kunci lama `nav.refunds` tidak dihapus.
- Kasus menunggu: tombol "Putuskan" membuka dialog dengan pilihan dikembalikan / tidak dikembalikan -> `POST .../refunds/{id}/decide`. Metode wajib bila dikembalikan (sesuai prompt, walau server punya bawaan manual_transfer), maksimal 50. Catatan/alasan wajib, maksimal 500, dengan peringatan bahwa teks dikirim ke peserta lewat email dan tidak boleh berisi data pribadi.
- Kasus "tidak dikembalikan" yang kemudian ternyata dikembalikan: tombol "Tandai sudah dikembalikan" memakai `POST .../mark-completed` (server mengizinkan declined -> completed). Metode juga wajib di UI.
- Lencana jumlah hanya untuk tab Menunggu (kueri `limit=1`, membaca `pagination.total`); tab aktif menampilkan teks "{n} kasus pada daftar ini". Paging cursor 50.
- Tes lama `panel.test.tsx` "refund: catatan wajib" diubah sengaja: baris menunggu kini memakai "Putuskan", jadi tes memakai baris `declined` untuk alur mark-completed dan mengirim metode.

## Tinjauan pembayaran
- Tombol mengikuti `allowed_actions`. Cek ulang tanpa catatan (toast menampilkan provider_status). Terima / catat refund / tandai selesai lewat dialog dengan catatan wajib (500). Setelah aksi refund ada banner berisi tautan ke Kasus refund.
- Lencana jumlah tab Terbuka hanya saat tab itu aktif (dari pagination.total).

## Keuangan event, dana, kuitansi
- Tab Keuangan memakai h2 (h1 adalah judul event). Ekspor CSV dan JSON lewat `downloadWithAuth`.
- Dana: tombol "Setor ke bendahara" (payout, funds_source merchant bawaan atau manual), kolom aksi "Balik" untuk entri sponsor, pengeluaran, dan payout yang belum dibalik (alasan wajib -> `/ledger/{id}/reverse`). Label ringkasan diganti "Pengeluaran dan setoran" dan "Saldo kas (belum disetor)" lewat kunci baru. Kartu rekonsiliasi di bawah buku kas.
- Kuitansi: cetak dengan `window.print()`. CSS cetak inline di halaman (visibility) menyembunyikan kerangka panel tanpa mengubah PanelLayout. `valid_as_proof=false` diberi tanda air "BUKAN BUKTI PEMBAYARAN SAH" + banner. Kueri kuitansi tidak diulang otomatis (`staleTime: Infinity`) karena tiap tampilan diaudit server. 409 RECEIPT_NOT_AVAILABLE ditampilkan sebagai keadaan kosong dengan pesan server. Tautan kuitansi ada di baris kasus refund dan di baris tinjauan (hanya untuk status PAID/REFUND).

## Mock
- `web/src/mocks/2b/panel-keuangan.ts`: state di memori dengan `resetPanelKeuanganDb()` (dipanggil tes jalur ini; `resetMockDb` dasar bukan wilayah jalur ini). Data berlabel "(contoh)". Mock juga melayani `GET /orgs/:orgId/ledger` agar halaman Dana bisa dicoba di dev.

## Belum / di luar wilayah
- Cek visual di peramban tidak dilakukan. Panel di dev perlu masuk akun, dan jalur ini tidak mengisi kata sandi lewat peramban. Tata letak 320px hanya dicek lewat kode (DataTable kartu di bawah md, min-width rincian nominal hanya md+).
- Dasbor masih memakai "{n} pengembalian dana menunggu" (`panel.attention.refunds`, di luar blok jalur ini).

## Perbaikan temuan review (putaran 2)

- `useOrgReceipt` kini `retry: false` (menimpa retry global 1): tiap GET kuitansi menulis audit `payment_receipt.viewed`, jadi galat tidak dikirim ulang. Diuji dengan QueryClient ber-retry 1.
- `SegmentTabs` tidak lagi memakai pola tablist/tab setengah jadi; mengikuti konvensi repo (EventCertificates): `role="group"` + tombol `aria-pressed`. Nama komponen dipertahankan agar pemakai tidak berubah.
- Salinan konfirmasi "Terima sebagai lunas" disesuaikan dengan aturan PAID: konfirmasi bila kursi ada, kasus refund bila kuota penuh.
- Dana org: batas klien nominal Rp1.000.000.000 (kunci baru `fin.funds.amountMax`), panjang keterangan dihitung per karakter (`countChars`), dan semua jenis entri memakai `financeError` (detail server untuk INVALID_AMOUNT, bukan salinan checkout).
- Toast cek ulang memakai `paymentStatusLabel` (kode tak dikenal tetap tampil mentah).
- Kuitansi: tombol Kembali memakai riwayat hanya bila `location.key !== "default"`; bila dibuka langsung, tombol berlabel "Kembali ke Kasus refund" menuju `/panel/:org/refund`.
- Tidak dikerjakan (di luar wilayah): `features/panel/event/cancel.tsx` masih memakai `pt("nav.refunds")` = "Pengembalian dana", dan `id.ts` "panel.attention.refunds" masih "pengembalian dana menunggu". Usulan untuk orkestrator: ubah `copy/panel.ts` "nav.refunds" menjadi "Kasus refund" (atau cancel.tsx memakai `t("nav.panel.refundCases")`) dan "panel.attention.refunds" menjadi "{n} kasus refund menunggu".
