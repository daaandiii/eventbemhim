# Panduan panitia

Panduan memakai panel EventBEMHIM untuk panitia BEM/HIMA, dari menyiapkan event sampai LPJ. Tidak perlu latar belakang teknis. Tindakan di gerbang ada di [sop-gerbang.md](sop-gerbang.md); linimasa hari-H dan rencana cadangan ada di [hari-h.md](hari-h.md).

Panel dibuka dari `https://bemhim.dandi.biz.id/panel`. Menu event: **Ringkasan**, **Peserta**, **Gerbang & perangkat**, **Kehadiran**. Menu organisasi: **Ringkasan**, **Event**, **Dana & sponsor**, **Pengembalian dana**, **Audit**. Nama tombol bisa sedikit berbeda setelah pembaruan tampilan.

## 1. Akun dan akses

- Setiap panitia memakai akunnya sendiri. Jangan berbagi akun atau sandi; semua aksi di panel tercatat di audit atas nama akun yang dipakai.
- Akun dibuat lewat pendaftaran biasa (email dan kode OTP, atau Google). Admin sistem lalu menambahkan akun itu sebagai anggota organisasi.
- Saat ini semua anggota organisasi punya hak yang sama: mengubah event, menutup event, mencatat kas, dan memutuskan pengembalian dana. Peran per anggota (ketua, bendahara, sekretaris, gerbang) menyusul. Karena itu, jadikan anggota hanya panitia inti. **Petugas gerbang tidak perlu akun panel**; HP mereka cukup dipasang sebagai perangkat pemindai.
- Bila masuk dengan Google, aktifkan verifikasi dua langkah di akun Google Anda.
- Untuk jalur cadangan hari-H ([hari-h.md](hari-h.md) bagian 8), minimal satu panitia inti punya sandi akun (bukan hanya Google). Sandi bisa dibuat lewat "Lupa kata sandi".

## 2. Ketersediaan fitur di panel (per 17-10-2026)

Server sudah mendukung semua fitur di bawah. Beberapa tombolnya baru muncul setelah pembaruan tampilan panel. Sebelum event pertama, cek ulang daftar ini bersama penanggung jawab teknis.

| Fitur | Di panel | Bila tombol belum ada |
|---|---|---|
| Buat, ubah, dan terbitkan event; pratinjau sertifikat | tersedia | |
| Gerbang & perangkat: tambah, pasang, cabut, sinkronkan ulang | tersedia | |
| Kehadiran: ringkasan dan check-in manual | tersedia (pilihan peserta terbatas 50 pendaftar terbaru) | penanggung jawab teknis memakai `scripts/ops/hari-h.sh` |
| Pencarian nama, email, dan kode tiket di check-in manual | menyusul | sama dengan baris di atas |
| Unduh dan cetak daftar hadir | menyusul | `scripts/ops/hari-h.sh ekspor` oleh penanggung jawab teknis |
| Tutup event dan sertifikat otomatis | tersedia; tutup sebelum jadwal selesai butuh dialog konfirmasi versi baru | tunggu jadwal selesai, atau biarkan tertutup otomatis 2 jam setelahnya |
| Pengembalian dana: "Tandai sudah dikembalikan" | tersedia | |
| Pengembalian dana: keputusan "Tidak dikembalikan" dengan alasan | menyusul | tunda keputusan sampai tombol ada; kasus tetap tercatat |
| Pendaftaran di tempat dan konfirmasi pembayaran tunai/transfer | menyusul | jangan membuka pendaftaran di tempat |
| Antrean pembayaran perlu ditinjau | menyusul | bendahara memakai dasbor Tripay; admin bisa membaca antrean lewat API |
| Kirim ulang email tiket | menyusul | peserta membuka tiket di menu Tiket aplikasi |
| Batalkan event yang sudah punya peserta lunas (dengan alasan) | menyusul | hubungi admin sistem |
| Koreksi nama sertifikat lalu terbit ulang | menyusul | hubungi admin sistem |
| Ringkasan LPJ, ekspor pembayaran, setoran ke bendahara | menyusul | ekspor buku kas (Dana & sponsor) tetap tersedia |
| Kontak narahubung event dan poster | menyusul | kontak panitia di email memakai kontak data pribadi |

## 3. Menyiapkan event (H-14 sampai H-7)

1. Menu **Event**, buat draf. Isi:
   - **Judul**, **Alamat halaman** (huruf kecil, angka, tanda hubung). Alamat halaman terkunci setelah event pernah diterbitkan, jadi pastikan benar sejak awal.
   - **Mulai** dan **Selesai** dalam WIB, **Tempat**, **Kuota**.
   - **Harga (Rp)**: 0 untuk gratis. Harga berbayar minimal Rp1.000. Di bawah Rp10.000, kanal virtual account tidak tersedia; peserta membayar lewat QRIS atau e-wallet.
   - **Wajibkan NPM** bila sertifikat atau LPJ membutuhkan NPM. Mengubahnya setelah ada pendaftar tidak mengisi NPM pendaftar lama di daftar hadir.
   - **Izinkan peserta di bawah 18 tahun** hanya bila memang perlu.
   - **Judul sertifikat** dan **penandatangan** (maksimal dua).
2. Isi kontak narahubung (nama, WhatsApp, email) dan poster bila tombolnya sudah ada. Kontak ini tampil di tiket dan email peserta.
3. **Pratinjau sertifikat** untuk memeriksa tata letak dan nama penandatangan.
4. **Terbitkan event**. Event tampil di halaman publik dan pendaftaran dibuka.

Setelah terbit, setiap perubahan jadwal atau tempat otomatis dikabarkan ke peserta lewat email. Ubah seperlunya saja. Bila jadwal bergeser, panel bisa memperingatkan bahwa perangkat gerbang akan kedaluwarsa lebih awal; buat perangkat baru di hari-H.

## 4. Selama masa pendaftaran

- Menu **Peserta** menampilkan status setiap pendaftar: menunggu pembayaran, terkonfirmasi, kedaluwarsa, dibatalkan. Email disamarkan untuk melindungi data pribadi.
- Pendaftar yang tidak membayar sampai batas waktu otomatis kedaluwarsa dan kursinya dilepas.
- **Lihat 360** menampilkan perjalanan satu peserta (daftar, bayar, tiket, hadir, sertifikat). Setiap pembukaan halaman ini dicatat di audit; buka hanya untuk keperluan pelayanan.
- Pertanyaan peserta dijawab lewat kontak resmi panitia. Jangan pernah meminta PIN, kode OTP, atau kata sandi. Tiket ada di menu **Tiket** aplikasi dan di email "Tiket Anda untuk ... sudah siap".
- Kebijakan pengembalian dana dijelaskan dengan bahasa di bagian 7.3.

## 5. Hari-H

- Linimasa lengkap: [hari-h.md](hari-h.md) bagian 3. Tugas gerbang: [sop-gerbang.md](sop-gerbang.md).
- **Gerbang & perangkat**: buat satu perangkat per HP petugas ditambah satu cadangan, lalu pasang di HP mereka. Widget **Pemindaian terbaru** diperbarui tiap 10 detik.
- **Kehadiran**: Peserta lunas, Hadir, Belum hadir, Ditolak, Tiket belum tersinkron, dan Sertifikat terbit. **Tiket belum tersinkron** harus 0 sebelum gerbang dibuka; bila tidak, tekan **Sinkronkan ulang gerbang**.
- **Check-in manual** hanya untuk peserta yang tidak bisa dipindai. Alasan wajib dan masuk audit, jadi **jangan menulis nama, NPM, nomor HP, atau email di alasan**. Contoh: "Lupa HP, identitas dicek di meja".
- **Daftar hadir cadangan** diunduh 2 jam sebelum gerbang dibuka, dicetak dua salinan, dan diperlakukan sebagai dokumen rahasia (bagian 8).

## 6. Setelah acara: tutup event dan sertifikat

1. Sebelum menutup, pastikan semua HP pemindai sudah mengirim antreannya dan catatan meja bantuan sudah dicatat hadir ([hari-h.md](hari-h.md) bagian 6). Saat event ditutup, perangkat gerbang dicabut otomatis.
2. **Tutup event**. Dialog menampilkan jumlah peserta hadir yang akan menerima sertifikat, yang tidak hadir, nama yang perlu dicek, dan tiket yang belum tersinkron. Bila tidak ditutup manual, event tertutup otomatis 2 jam setelah jadwal selesai.
3. Sertifikat terbit otomatis untuk peserta yang terkonfirmasi dan tercatat hadir, lalu dikirim lewat email. Kehadiran yang dicatat setelah event ditutup tetap mendapat sertifikat.
4. Nama yang perlu dicek (kosong, satu kata, huruf kecil semua, kapital semua, atau terlalu pendek/panjang) diperbaiki lewat terbit ulang dengan nama baru. Nomor seri dan kode verifikasi tetap; peserta mendapat email sertifikat diterbitkan ulang.
5. Setiap sertifikat bisa diverifikasi publik di `/verify/<kode>`.
6. Peserta yang hadir tetapi tidak tercatat boleh mengajukan klaim sampai H+3 ([hari-h.md](hari-h.md) bagian 6).

## 7. Uang: pembayaran, pengecualian pengembalian dana, dan LPJ

### 7.1 Kebijakan (keputusan 17-10-2026)

- Peserta **tidak bisa** membatalkan pendaftaran yang sudah lunas atau meminta pengembalian dana lewat aplikasi, dan aplikasi tidak meminta data rekening peserta.
- Sistem tetap mencatat tiga **pengecualian** untuk ditangani panitia, karena bukan kesalahan peserta:
  1. pembayaran ganda untuk satu pendaftaran;
  2. pembayaran yang masuk setelah batas waktu saat kuota sudah penuh;
  3. event yang dibatalkan penyelenggara.
- Panitia memutuskan setiap pengecualian: **dikembalikan** (transfer manual di luar sistem, lalu dicatat) atau **tidak dikembalikan** (alasan wajib). Semua keputusan tercatat di audit, dan peserta menerima email berisi catatan atau alasan panitia apa adanya.
- Tripay tidak punya fitur pengembalian dana lewat sistem. Sumber dana transfer dan siapa yang mentransfer mengikuti SOP keuangan organisasi ([manual-steps.md](manual-steps.md) langkah 7).
- Keputusan "tidak dikembalikan" masih bisa diubah menjadi "dikembalikan" bila peserta mengajukan keberatan yang diterima. Keputusan "dikembalikan" bersifat final.

### 7.2 Memproses pengecualian

1. Menu **Pengembalian dana**. Setiap kasus menunjukkan peserta (email disamarkan), event, nominal, alasan, dan status.
2. Peserta sudah menerima email bahwa pembayarannya dicatat sebagai pengecualian dan akan dihubungi panitia. Hubungi atau tunggu peserta lewat kontak resmi panitia. Data rekening yang diterima lewat jalur itu dipakai hanya untuk transfer tersebut, lalu dihapus dari chat atau catatan Anda. Jangan menulis nomor rekening di sistem.
3. Dikembalikan: transfer lebih dulu, lalu **Tandai sudah dikembalikan**. Isi metode (misalnya transfer bank) dan catatan wajib, misalnya "Transfer bank 20 Okt 2026". Buku kas otomatis mendapat entri pembalik.
4. Tidak dikembalikan (setelah tombolnya tersedia): isi alasan yang jelas dan sopan. Alasan ini dikirim ke peserta.
5. Usahakan setiap pengecualian diputuskan paling lambat 7 hari setelah acara, atau sesuai tenggat yang ditetapkan di syarat dan ketentuan.

### 7.3 Bahasa kepada peserta

| Sebaiknya | Hindari |
|---|---|
| "Pendaftaran yang sudah lunas tidak dapat dibatalkan lewat aplikasi." | "Uang tidak bisa kembali dalam kondisi apa pun." |
| "Pembayaran ganda, pembayaran terlambat saat kuota penuh, dan event yang dibatalkan penyelenggara dicatat sistem dan ditinjau panitia." | "Dana Anda pasti dikembalikan." (di luar keputusan panitia) |
| "Panitia akan menghubungi Anda lewat kontak resmi." | meminta PIN, OTP, kata sandi, atau foto kartu ATM |
| "Untuk kasus lain, silakan hubungi kontak panitia." | menjanjikan tenggat yang tidak tertulis di syarat dan ketentuan |

Kalimat yang menyatakan uang yang sudah dibayar sama sekali tidak bisa dikembalikan berisiko menjadi klausula baku yang dilarang Pasal 18 ayat (1) huruf c UU 8/1999 tentang Perlindungan Konsumen (pelaku usaha berhak menolak penyerahan kembali uang yang dibayarkan konsumen). Karena itu tiga pengecualian di atas selalu disebut. Teks resmi kebijakan ada di halaman syarat dan ketentuan serta kebijakan pengembalian dana situs.

### 7.4 Pembayaran yang perlu ditinjau

Pembayaran masuk antrean tinjau bila nominal dari Tripay tidak cocok, status akhirnya di Tripay belum pasti, ada pengembalian dari Tripay yang tidak terduga, atau rekonsiliasi harian menemukan selisih. Bendahara memilih: cek ulang ke Tripay, terima sebagai lunas (hanya bila Tripay melaporkan lunas), catat sebagai pengecualian pengembalian dana, atau tutup tanpa efek uang. Catatan wajib dan tidak masuk audit.

### 7.5 Pembayaran tunai atau transfer langsung

Hanya untuk uang yang benar-benar diterima panitia secara tunai atau transfer ke rekening organisasi (misalnya pendaftaran di tempat). Bukti berupa nomor kuitansi atau referensi transfer wajib diisi. **Jangan** dipakai untuk peserta yang membayar lewat Tripay; itu menimbulkan pembayaran ganda.

### 7.6 Buku kas dan LPJ

- **Dana & sponsor** mencatat sponsor dan pengeluaran. Entri tidak bisa diubah atau dihapus; koreksi dicatat sebagai entri pembalik. **Ekspor CSV** untuk lampiran LPJ.
- Pemasukan tiket dari Tripay dan biaya kanal tercatat otomatis. Pembayaran dari masa uji (sandbox) dan data simulasi diberi label dan bukan uang sungguhan.
- Setelah tombolnya tersedia: catat setoran ke bendahara (sumber dana: saldo Tripay atau uang tunai panitia), unduh ringkasan LPJ per event, ekspor pembayaran, dan ekspor daftar peserta untuk LPJ.

## 8. Pelindungan data pribadi

- Data peserta dipakai hanya untuk keperluan event. Jangan menyalinnya ke grup chat, Drive publik, atau spreadsheet bersama yang terbuka.
- Setiap ekspor daftar peserta tercatat di audit. Simpan berkas ekspor di satu perangkat panitia dan hapus setelah LPJ diserahkan.
- Daftar hadir cetak hanya dipegang kepala gerbang dan meja bantuan, dikumpulkan setelah acara, dan dihancurkan paling lambat H+7. Catat pemusnahannya (tanggal, jumlah salinan, siapa).
- Alasan check-in manual, catatan pengembalian dana, dan catatan tinjau pembayaran tidak boleh memuat nama, NPM, nomor HP, nomor rekening, atau email.
- Peserta yang ingin mengunduh atau menghapus datanya diarahkan ke menu **Profil** di aplikasi, atau ke kontak data pribadi di halaman `/privasi`.
- Daftar cetak hilang, HP panitia yang sedang membuka panel hilang, atau data terkirim ke orang yang salah: laporkan segera ke pengendali data ([pdp-incident.md](pdp-incident.md)). Tenggat pemberitahuan 3 x 24 jam dihitung sejak kejadian diketahui.

## 9. Bantuan

Gangguan saat acara mengikuti tangga eskalasi di [hari-h.md](hari-h.md) bagian 2. Pertanyaan tentang panel di luar hari-H diajukan ke penanggung jawab teknis.
