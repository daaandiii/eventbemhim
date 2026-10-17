# Keputusan agen web-2a checkout-retail (2026-10-17)

Wilayah: `web/src/features/checkout/**`, `web/src/pages/app/Pendaftaran.tsx`, entri baru di `web/src/copy/id.ts`, tes terkait (`web/src/pages/app/app.test.tsx`, `web/src/features/checkout/*.test.ts`). Mock MSW tidak diubah (contoh ALFAMART sudah ada; kanal lain disuntik per tes lewat `server.use`).

## Pengelompokan dan urutan kanal

- `channelGroup()` tidak lagi mengembalikan null. Grup: `qris | va | ewallet | retail | other`.
- Gerai ritel = grup "Convenience Store" (teks grup berisi convenience, retail, atau store) atau kode ALFAMART, ALFAMIDI, INDOMARET walau nama grup Tripay berubah. Tampil sebagai "Gerai ritel" (`pay.group.retail`).
- Grup tak dikenal tampil di "Lainnya" (`pay.group.other`), tidak disembunyikan.
- Urutan `CHANNEL_GROUP_ORDER`: QRIS, Virtual Account, E-wallet, Gerai ritel, Lainnya. Urutan kanal di dalam grup mengikuti server.
- Alasan Lainnya sesudah Gerai ritel: tugas menyebut Gerai ritel "PALING AKHIR" lewat daftar empat grup bernama dan Lainnya "paling akhir"; keduanya hanya bisa benar bersamaan bila Gerai ritel terakhir di antara grup bernama dan Lainnya penampung paling akhir. Sama dengan backend live (`channelRank`: Convenience Store 3, sisanya 4) dan DECISIONS 17-10 ("QRIS, virtual account, e-wallet, gerai ritel").
- Catatan untuk orkestrator: backend prod-ready (BL-66, `groupRank`) menaruh other SEBELUM retail. Klien selalu mengelompokkan ulang sendiri, jadi tampilan tidak bergantung urutan server. Bila ingin mengikuti BL-66, tukar dua elemen terakhir `CHANNEL_GROUP_ORDER` dan ekspektasi di `channels.test.ts`.

## group_key dan payment_mode (backend baru, belum live)

- Tipe lokal `CheckoutChannel = PaymentChannel & { group_key?: string | null }`; `schema.d.ts` tidak diubah.
- `group_key` dipakai bila nilainya dikenal (huruf besar-kecil diabaikan). Kosong atau tak dikenal: turunan dari `group` dan kode, aturannya sama dengan `GroupKey()` backend (kode QRIS* selalu qris walau Tripay memasukkannya ke E-Wallet).
- `payment_mode` tidak dibaca di wilayah ini; field tambahan di respons tidak mengganggu openapi-fetch. Banner sandbox bukan wilayah checkout.

## Kartu pembayaran gerai ritel

- Label kode: VA tetap "Nomor Virtual Account" dan tombol "Salin nomor" (dipakai e2e BRIVA). Gerai ritel dan kanal non-VA lain: "Kode pembayaran" (`pay.detail.payCode`, kunci lama yang belum terpakai) dan "Salin kode".
- Grup metode dari `methodGroup()`: kanal yang sama di cache pemilih (`useChannels(amount, false)`, tanpa request), lalu kode Tripay (ALFAMART, ALFAMIDI, INDOMARET = retail; akhiran VA = va; QRIS* = qris; DANA, SHOPEEPAY, OVO, LINKAJA = ewallet).
- Kode bayar ditampilkan seperti VA: JetBrains Mono 19px (22px mulai 400px), tracking, dikelompokkan per 4 karakter (`groupVa`), bisa diseleksi, tombol salin outline.
- Langkah Tripay lewat `instructionView()`: HTML dibuang (tetap tidak pernah dirender sebagai HTML), placeholder `{{pay_code}}` diisi kode bayar, dan kunci React unik walau judul atau langkah berulang. Placeholder dipakai endpoint payment/instruction Tripay dan fake Tripay backend; respons transaction/create sudah terisi (dicek di dokumen developer Tripay, satu kali unduh). Kunci lama `key={step}` bisa bentrok karena langkah BRImo memuat "Klik Lanjut" beberapa kali.

## Biaya

- `channelFee()` sama untuk semua grup: fee_customer_idr dari server, "+Rp..." di kartu radio, Biaya layanan, dan Total bayar.
- Satu tambahan informasi: bila kanal ritel dipilih, di bawah catatan biaya tampil `pay.retail.cashierFee` "Gerai ritel dapat mengenakan biaya tambahan di kasir, di luar total bayar." Dasarnya `docs/spec/verified-facts.md` (retail +Rp3.000 dibayar pelanggan di kasir), alasan lama kanal ritel disembunyikan. Tanpa angka karena besarnya ditentukan gerai. Bila tidak diinginkan, hapus satu blok di `ChannelPicker` dan kuncinya.
- Isian Nomor HP sekarang mengikuti `channelGroup(selected) === "ewallet"` (bukan teks grup), sehingga QRIS yang dikelompokkan Tripay ke E-Wallet tidak memunculkan isian HP.

## Salinan baru (id.ts, hanya tambah)

- `pay.group.retail` "Gerai ritel", `pay.group.other` "Lainnya", `pay.retail.cashierFee`.
- Perlu diselaraskan orkestrator (di luar wilayah agen ini): MICROCOPY.md §11 (tiga kunci baru), MASTER.md §9.2 (urutan grup kartu radio kini empat grup ditambah Lainnya), PLAN §7 dan `docs/spec/plan-delta.md` (retail tidak lagi disembunyikan).

## Tes

- `features/checkout/channels.test.ts`: turunan grup tanpa group_key (ritel dari grup dan kode, QRIS di E-Wallet, grup tak dikenal), group_key menang dan fallback bila kosong atau tak dikenal, urutan grup dengan dan tanpa group_key, rentang nominal ritel, biaya ritel, `methodGroup`.
- `features/checkout/paymentExtras.test.ts`: placeholder `{{pay_code}}`, instruksi ritel polos, judul dan langkah berulang tetap lengkap dengan kunci unik, steps bukan array.
- `pages/app/app.test.tsx`: legend QRIS, Virtual Account, E-wallet, Gerai ritel (terakhir, berisi radio ALFAMART); alur pilih Alfamart (biaya +Rp3.000, Total bayar Rp28.000, catatan kasir hanya untuk ritel, tanpa isian HP, lalu kartu "Kode pembayaran" dan "Salin kode"); respons bentuk baru dengan group_key dan payment_mode (Gerai ritel lalu Lainnya); kartu pembayaran INDOMARET (kode mono per 4 karakter, langkah dengan kode terisi).
- Selector e2e tetap: `section[aria-labelledby="pilih-metode"]`, radio `value="BRIVA"`, "Total bayar", "Lanjutkan", "Nomor Virtual Account", "Cara membayar".
